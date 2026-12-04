package gateway

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/istoo/owl/internal/provider"
)

// tooQuiet is the agent's own idle bound: Codex on Responses and Claude
// Code on Messages each count an event, not owl's ": keepalive" comment,
// toward it. Another client speaking Messages, or a request that asked
// for no stream, keeps the retries it had.
func TestTooQuietCoversClaudeCodeMessages(t *testing.T) {
	old := time.Now().Add(-agentQuietMost - time.Second)
	for _, c := range []struct {
		name string
		a    *keptAlive
		want bool
	}{
		{"Codex on Responses, unchanged", &keptAlive{proto: provider.Responses, streams: true, told: old}, true},
		{"Claude Code on Messages", &keptAlive{proto: provider.Anthropic, streams: true, told: old, claudeCode: true}, true},
		{"another client on Messages", &keptAlive{proto: provider.Anthropic, streams: true, told: old}, false},
		{"Claude Code, asked for no stream", &keptAlive{proto: provider.Anthropic, told: old, claudeCode: true}, false},
		{"Claude Code on Chat", &keptAlive{proto: provider.Chat, streams: true, told: old, claudeCode: true}, false},
		{"Claude Code, an event just went", &keptAlive{proto: provider.Anthropic, streams: true, told: time.Now(), claudeCode: true}, false},
	} {
		if got := c.a.tooQuiet(0); got != c.want {
			t.Errorf("%s: tooQuiet = %v, want %v", c.name, got, c.want)
		}
	}
}

// slowFailing is an Anthropic upstream that answers every request with a
// 502 after wait, counting what it was asked.
type slowFailing struct {
	wait time.Duration
	mu   sync.Mutex
	n    int
}

func (s *slowFailing) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	io.ReadAll(r.Body)
	s.mu.Lock()
	s.n++
	s.mu.Unlock()
	select {
	case <-time.After(s.wait):
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"upstream is down"}}`)
}

func (s *slowFailing) asked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

// quietFor shortens the same-one retries' pauses and what decides when
// an agent is too quiet to be held any longer, keeping their order: one
// pause under the quiet bound, the next over it.
func quietFor(t *testing.T, quiet time.Duration) {
	t.Helper()
	k, w, q, p := keepHeldAfter, watchEvery, agentQuietMost, retryPause
	keepHeldAfter, watchEvery, agentQuietMost, retryPause = 10*time.Millisecond, 2*time.Millisecond, quiet, 200*time.Millisecond
	t.Cleanup(func() { keepHeldAfter, watchEvery, agentQuietMost, retryPause = k, w, q, p })
}

// Claude Code counts only events toward its 300s stream idle timeout, and
// owl's ": keepalive" comment is no event to it: a held try that keeps
// failing slowly past agentQuietMost had Claude Code hang up on
// "stream_idle_timeout" with the upstream's error never shown. Now a
// pause that would cross the bound isn't waited, and the try in hand goes
// to Claude Code as the stream's error before then. Another client of
// Messages, whose own timeout owl can't know, keeps every retry.
//
// Room on both sides: the quiet bound is at 400ms and a pause at 200ms,
// so the first retry begins well inside the bound (40ms plus 200ms) and
// the second can't. Claude Code's error event is read before its own
// watchdog's share of the bound, a fifth past it as its 300s is a fifth
// past owl's 240s (500ms here), where the other client's three tries and
// two pauses run past 700ms.
//
// The clock is stopped at the error event, not when the body ends: owl
// writes the event, then records the call and lets the handler return,
// and that teardown can outlast the watchdog on a loaded runner though the
// agent had the error long before (the CI red at c56739f42: the try ended
// at 286ms, the body closed at 648ms). Claude Code acts on the event as it
// arrives, so the event's arrival is what its watchdog bounds.
func TestClaudeCodeHeardWithinItsIdleTimeout(t *testing.T) {
	const quiet = 400 * time.Millisecond
	for _, c := range []struct {
		name  string
		ua    string
		tries int
		bound bool // the error reaches it before the client's own watchdog
	}{
		{"Claude Code", "claude-cli/2.1.332 (external, cli)", 2, true},
		{"another client", "some-sdk/1.0", 3, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			fresh(t)
			quietFor(t, quiet)
			up := &slowFailing{wait: 40 * time.Millisecond}
			srv := httptest.NewServer(up)
			t.Cleanup(srv.Close)
			if err := provider.Save(provider.Provider{ID: "a", Name: "A", Key: "k", Models: []string{"m"}, Anthropic: srv.URL, Patience: provider.PatienceOff}); err != nil {
				t.Fatal(err)
			}
			gw := httptest.NewServer(New().Handler())
			t.Cleanup(gw.Close)
			const ask = `{"model":"a/m","max_tokens":10,"stream":true,"messages":[{"role":"user","content":"hi"}]}`
			req, err := http.NewRequest("POST", gw.URL+"/v1/messages", strings.NewReader(ask))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("anthropic-version", "2023-06-01")
			req.Header.Set("User-Agent", c.ua)
			start := time.Now()
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var out strings.Builder
			var heard time.Duration // when the error's event reached the client
			rd := bufio.NewReader(res.Body)
			for {
				ln, rerr := rd.ReadString('\n')
				out.WriteString(ln)
				if heard == 0 && strings.Contains(out.String(), "event: error") && strings.Contains(out.String(), "upstream is down") {
					heard = time.Since(start)
				}
				if rerr != nil {
					break
				}
			}
			if !strings.Contains(out.String(), ": keepalive") {
				t.Fatalf("the stream's 200 never went out ahead of the try:\n%s", out.String())
			}
			if heard == 0 {
				t.Fatalf("the upstream's error never reached the client:\n%s", out.String())
			}
			if got := up.asked(); got != c.tries {
				t.Fatalf("the upstream was asked %d times, want %d:\n%s", got, c.tries, out.String())
			}
			if c.bound && heard >= quiet*5/4 {
				t.Fatalf("the error was read %s after the ask, past the client's own watchdog (%s)", heard, quiet*5/4)
			}
		})
	}
}
