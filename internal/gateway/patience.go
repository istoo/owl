package gateway

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/istoo/owl/internal/lazyre"
	"github.com/istoo/owl/internal/provider"
)

// didNotStream is in the error for an upstream that answered a stream
// request with a whole reply: no ask of it will read as a stream, however
// often it goes out, so it is no failure a moment may mend — the same-one
// retries (passing) and a group's patience (busy) both leave it alone.
const didNotStream = "did not stream"

// A group's patience (#1418): when every member has failed in a way that
// passes — overloaded, busy, rate limited for a moment — and nothing of a
// reply has gone to the agent, the request isn't ended on the last one's
// error. After a pause, longer each round and never shorter than a
// member's Retry-After, those members are asked again in turn, for as long
// as the group's Patience (provider.Group.Waits) lasts, counted from the
// first time every member had failed, when the agent would have had the
// error. The members take turns: the last one isn't first asked again
// alone, as the last one left of a plain provider is (passing), while
// another member is busy too. A streaming agent is kept alive with SSE
// comments through the pause, as through a held stream. A plain provider,
// which the agent picked as itself, is kept the same way once the retries
// passing gives the last one left are spent, its accounts its members,
// for its own Patience, unset singlePatience.

// singlePatience is how long a request to one provider, not a group, is
// kept once it has failed in a way that passes and the same-one retries
// (passing) are spent: as long as a group that sets no Patience waits
// (zoecats on Discord), unless the provider sets its own Patience (owl
// provider set <id> patience=), which wins. A group's, set or not, is the
// group's.
var singlePatience = provider.PatienceDefault * time.Second

// replanRounds is how many times the members are asked again, at most:
// a backstop that never comes before the patience does. The pauses alone
// (2s, 4s, 8s, 16s, then 30s each) add up to PatienceLongest in 11 rounds,
// so a group set to wait 240s waits 240s; with 6 it gave up at 90s of
// pauses, whatever it was set to (real-jacket on #1418: patience=240,
// replan=6, ~103s in all).
const replanRounds = 12

// replanLongest is the longest pause between rounds: 30 times retryPause,
// 30s.
func replanLongest() time.Duration { return 30 * retryPause }

// busyTry is a member that failed in a way that passes, and when it may
// be asked again: now, or when its Retry-After says.
type busyTry struct {
	c     candidate
	ready time.Time
}

// sameAskKind is how a failure that passes (busyStatus) may be asked
// again: as busy, by the same-one retries alone, once more in place, or
// never. passing and busy read this one list, so the two can't drift
// apart again: busy had protectionRefused and queued and passing did not,
// and passing asked an empty reply once more while busy took it for a
// moment's trouble and ran its patience rounds over it.
type sameAskKind int

const (
	// askBusy: a moment may mend it — the same-one retries, then a
	// provider's patience or a group's rounds.
	askBusy sameAskKind = iota
	// askRetries: the same-one retries only, no patience round. The last
	// one left keeps them for the Qoder plugin's queue answer (queued,
	// #4049), and the plugin waits the queue itself rather than the body
	// being sent to every member a round at a time (#5346: 217 accounts,
	// 656 tries, 20 GB of re-uploaded bodies a day).
	askRetries
	// askOnceMore: one more try in place, no patience round.
	askOnceMore
	// askNever: neither. The same candidate fails the same however often
	// it is asked.
	askNever
)

// sameAskKindOf is the one list of failures that asking again does not
// mend, as passing and busy read it. A status busyStatus doesn't cover is
// passing's 429 branch or another reader's own business, and reads as
// askBusy here.
func sameAskKindOf(status int, body []byte) sameAskKind {
	if !busyStatus(status) {
		return askBusy
	}
	switch {
	case bodyHas(body, didNotStream):
		// an upstream that answered a stream request with a whole reply
		// (didNotStream): no ask of it reads as a stream, however often
		// it goes out
		return askNever
	case bodyHas(body, cutVoidWords):
		// a reply cut at its length with the whole output budget spent
		// on reasoning (#2972): asked again it spends the budget twice
		// over and still says nothing. A group's next member still is
		// asked
		return askNever
	case restrictedSaid(status, body):
		// an account its vendor restricted is out till the vendor lifts
		// it: GitHub's refusal of a Copilot account under its terms comes
		// as the sign-in's 502, and was asked again as a busy one, 15
		// trades a request from an account GitHub had just turned away
		// for its use (yidasanqian on X)
		return askNever
	case protectionRefused(status, body):
		// the ChatGPT backend's "response protection is unavailable" for
		// a history (vs on Discord): the same history is refused on every
		// account and model, so none is asked it again, nor this one
		// after a moment, and nobody rests
		return askNever
	case queued(body):
		// the Qoder plugin's queue answer: the last one left keeps its
		// same-one retries, and no patience round sends the body to every
		// member again (#5346)
		return askRetries
	case bodyHas(body, emptyReply):
		// a model that answered nothing (#1221): another ask may answer,
		// but it is the same request it said nothing to, and asking it as
		// often as an outage multiplied the two — fwxkogaia on X, nine
		// asks of a minute each, 170 to 230s before the 502. Once more
		// for a try that was not, and no patience round.
		return askOnceMore
	case finishFailedSaid.Match(body), frameFailed(status, body):
		// the turn ended with finish_reason "error" (#2471): owl's own
		// words on a stream, or the frame a relay shipped in its 5xx
		// (frameFailed). The prompt and its reasoning were spent on the
		// failed turn, so one more try may answer, but not as often as an
		// outage.
		return askOnceMore
	}
	return askBusy
}

// finishFailedSaid matches owl's finishFailed (#2471) in a body, raw or
// with the JSON escaping an error's message carries around its quotes
// ("finish_reason \"error\"").
var finishFailedSaid = lazyre.New(`the reply ended with finish_reason \\?"error\\?"`)

// sameEveryAsk says a failure is one the same candidate fails the same
// way however often asked: it isn't asked again in place, and no
// patience round asks it either.
func sameEveryAsk(status int, body []byte) bool {
	return sameAskKindOf(status, body) == askNever
}

// onceMore says a failure the same candidate may be asked once more in
// place, and not in a patience round: a reply that said nothing (#1221),
// or a turn that ended with finish_reason "error" (#2471).
func onceMore(status int, body []byte) bool {
	return sameAskKindOf(status, body) == askOnceMore
}

// patienceMayAsk says a failure is one a patience round may ask again: a
// busy one alone. The Qoder queue answer's, a reply that said nothing's,
// and one asking again cannot mend are not.
func patienceMayAsk(status int, body []byte) bool {
	return sameAskKindOf(status, body) == askBusy
}

// rateMayPass says a 429 is one a moment may clear: a limit per minute,
// not a plan used up, no money left, nor an account's token wall
// (walled). passing asks it again rateRetries times, busy takes it for a
// moment's trouble a patience round may ask; both read this one rule.
func rateMayPass(status int, body []byte) bool {
	return status == http.StatusTooManyRequests && failure(status, body) == failRate &&
		!creditWords.Match(wordsOf(body)) && !walled(body)
}

// busy says whether a failure is one a member may be over in a moment:
// overloaded, unavailable, timed out, or a rate limit that isn't the
// plan's or the money's, nor an account's token wall (walled). What
// asking again cannot mend — response protection's 502, a void cut at its
// length (#2972), a whole reply to a stream request (didNotStream), the
// Qoder plugin's queue (queued, #5346), a reply that said nothing
// (#1221), a turn ended with finish_reason "error" (#2471) — is in
// sameAskKindOf, which this and passing both read.
func busy(status int, body []byte) bool {
	switch {
	case busyStatus(status):
		return failure(status, body) == failOther && patienceMayAsk(status, body)
	case status == 429:
		return rateMayPass(status, body)
	}
	return false
}

// queuedWords matches the 503 the Qoder plugin answers when Qoder put a
// request in the model's queue (its code 10605) and owl has another
// candidate to ask (#4049: "Qoder queued the request for efficient (this
// plan's queue: p3, 3 ahead); try again in 30s", or "Qoder is busy for
// efficient (this plan's queue: p3); …" when the model's service is out).
// Asked again as a group's patience asks, the members only meet the same
// queue again, every body sent again on every account, a whole round at
// a time (#5346: 217 accounts, one request tried 656 times, 20 GB of
// re-uploaded bodies a day). The last one left is asked untold, and the
// plugin waits the queue out as Qoder's own client does, asking its
// queue status rather than sending the request again. Only the plugin's
// own words are matched: a relay's 503 that names its own queue ("queue
// full", 排队中) is a moment's overload, waited out as before.
var queuedWords = lazyre.New(`(?i)\bqueued the request\b|\bthis plan's queue:`)

// queued says whether a failure's body is the Qoder plugin's queue answer.
func queued(body []byte) bool {
	return queuedWords.Match(wordsOf(body))
}

// busyStatus says whether an error status is one a vendor or the relay in
// front of it gives for a moment's trouble: a timeout, an internal error,
// a gateway or the service unavailable, Anthropic's 529 overloaded, and
// Cloudflare's 520 to 524 (the origin gave an unknown error, is down,
// timed out, unreachable, or slow to answer), which a relay behind
// Cloudflare answers with now and then (vdaoren on Discord: an API-key
// provider's 4xx/5xx went straight to the agent). The same-one retries
// (passing) and the patience's rounds (busy) both read it.
func busyStatus(status int) bool {
	switch status {
	case 408, 500, 502, 503, 504, 529, 520, 521, 522, 523, 524:
		return true
	}
	return false
}

// noteBusy adds c to the members to ask again, once, with when its vendor
// said it may be asked.
func noteBusy(list []busyTry, c candidate, header http.Header) []busyTry {
	if slices.ContainsFunc(list, func(b busyTry) bool { return b.c.restKey() == c.restKey() && b.c.effort == c.effort }) {
		return list
	}
	now := time.Now()
	return append(list, busyTry{c: c, ready: now.Add(retryAfter(header, now))})
}

// waitsOf is how long a member may be kept for replan: its own Patience
// seconds when set (including PatienceOff → 0), else the asked group's
// Waits (fallback).
func waitsOf(patience int, fallback time.Duration) time.Duration {
	switch {
	case patience < 0:
		return 0
	case patience == 0:
		return fallback
	}
	return time.Duration(min(patience, provider.PatienceLongest)) * time.Second
}

// maxWaits is the longest waitsOf among cands, for holding the last
// failure while any member's budget may still cover a replan (#2410).
func maxWaits(cands []candidate, fallback time.Duration) time.Duration {
	var m time.Duration
	for _, c := range cands {
		if w := waitsOf(c.patience, fallback); w > m {
			m = w
		}
	}
	return m
}

// replan is, of the members that failed so in this round, those to ask
// again and the pause before: retryPause doubled each round up to
// replanLongest, and as long as the soonest Retry-After. Each member's
// own Patience budget (#2410) is counted from waitFrom; a member whose
// budget is spent, or Off, is left out. ok is false when the rounds are
// spent, or no member still has budget covering the pause.
func replan(list []busyTry, round int, waitFrom time.Time, fallback time.Duration) ([]candidate, time.Duration, bool) {
	if len(list) == 0 || round >= replanRounds {
		return nil, 0, false
	}
	now := time.Now()
	wait := min(retryPause<<(round+1), replanLongest())
	// a vendor's time is read in whole seconds: one back within a second
	// past a member's budget is asked as the budget ends, not given up on
	// (zoecats on Discord: "will reset in 1 minutes" against the minute a
	// lone provider waits by default, which the moment between the
	// failure and its note put a hair past)
	list = slices.Clone(list)
	for i, b := range list {
		if budget := waitsOf(b.c.patience, fallback); budget > 0 {
			end := waitFrom.Add(budget)
			if b.ready.After(end) && !b.ready.After(end.Add(time.Second)) {
				list[i].ready = end
			}
		}
	}
	soonest := list[0].ready
	for _, b := range list[1:] {
		soonest = minTime(soonest, b.ready)
	}
	wait = max(wait, soonest.Sub(now))
	at := now.Add(wait)
	var alive []busyTry
	for _, b := range list {
		budget := waitsOf(b.c.patience, fallback)
		if budget <= 0 {
			continue
		}
		if at.After(waitFrom.Add(budget)) {
			continue // this member's budget is spent
		}
		alive = append(alive, b)
	}
	if len(alive) == 0 {
		return nil, 0, false
	}
	var next, later []candidate
	for _, b := range alive {
		if b.ready.After(at) {
			later = append(later, b.c) // still asking for time: after those back
			continue
		}
		next = append(next, b.c)
	}
	return append(next, later...), wait, true
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// pauseAlive waits d, keeping a streaming agent alive as a held stream
// does once the request has gone keepHeldAfter without a word. false: the
// agent went away first. A pause ends early once moved (when given) says
// a provider about to be asked again was saved at another address
// (readdressedOf).
func pauseAlive(ctx context.Context, w http.ResponseWriter, kept *keptAlive, streams bool, start time.Time, d time.Duration, moved func() bool) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	edits := editsOf(moved)
	if moved != nil && moved() {
		return true // saved elsewhere while it was asked
	}
	var hw *holdWriter
	if streams && kept != nil && kept.proto != provider.Gemini {
		hw = newHoldWriter(w, true)
		hw.alive, hw.streams = kept, true
	}
	tick := time.NewTicker(min(watchEvery, max(d, time.Millisecond)))
	defer tick.Stop()
	for {
		if hw != nil && time.Since(start) >= keepHeldAfter {
			hw.keepAlive()
		}
		select {
		case <-t.C:
			return true
		case <-ctx.Done():
			return false
		case <-tick.C:
		case <-edits:
			if moved() {
				return true
			}
			edits = provider.Edited()
		}
	}
}

// pauseUntilReaddressed waits d, or until moved (when given) says a
// provider about to be asked again was saved at another address. false:
// ctx ended first.
func pauseUntilReaddressed(ctx context.Context, d time.Duration, moved func() bool) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	edits := editsOf(moved)
	if moved != nil && moved() {
		return true // saved elsewhere while it was asked
	}
	for {
		select {
		case <-t.C:
			return true
		case <-ctx.Done():
			return false
		case <-edits:
			if moved() {
				return true
			}
			edits = provider.Edited()
		}
	}
}

// editsOf is provider.Edited when there is a moved to ask, else a channel
// that never fires.
func editsOf(moved func() bool) <-chan struct{} {
	if moved == nil {
		return nil
	}
	return provider.Edited()
}

// readdressedOf says whether any of cs is a Remote owl saved at another
// address since the request read it: the user typed its new address in
// while the request paused before asking it again (le13ure on X). nil
// when none of cs is a Remote owl, for a pause that never wakes early.
func readdressedOf(cs []candidate) func() bool {
	if !slices.ContainsFunc(cs, func(c candidate) bool { return c.p.IsRemoteOwl() }) {
		return nil
	}
	return func() bool {
		return slices.ContainsFunc(cs, func(c candidate) bool {
			_, ok := provider.Readdressed(c.p)
			return ok
		})
	}
}
