package gateway

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/istoo/owl/internal/access"
)

// A gateway key's MaxConcurrency (young02036 on Discord: providers have
// one, keys should too) is how many of its requests may be in flight at
// once. One more waits in the key's queue, in the order it came, with no
// bound, as over a provider's MaxConcurrency (concurrency.go): it reads as
// waiting for a slot ("slot") in Active, and what it waited is its try's
// Queued. Its agent gone while it waits, it leaves the queue and nothing
// is sent. A slot is held until the handler returns: a stream's to its
// end. A key issued under another (issue.go) waits for a slot of its own,
// then one of its issuer's, so the keys it issues hold no more at once
// than it does. With no cap nothing is counted or waited.
//
// Every route that asks a model is held, whichever way the request came
// (the LAN, a Remote owl, a socket's turn): keySlots sits in Handler
// beside keyLimited, which each of them passes. Each route says at its
// registration (routeAccess) how it is held, so a new one is judged
// where it is added; TestKeySlotEveryRoute checks the declaration, and
// TestKeySlotRoutesReachVendor checks it against what reaches a vendor.
// count_tokens isn't held, as a provider's MaxConcurrency doesn't count
// it, nor MCP, nor a GET (a poll, a list).
//
// A route whose requests go through serve's tries (lazy) waits there, in
// the try (keySlot), so a streaming agent is kept alive as it is while it
// waits for a provider's slot (keepQueued); the others (eager) wait before
// their handler begins. A way of a lazy route that asks upstream outside a
// try (forward, codexUpstreamOn) waits there, so nothing reaches a vendor
// unheld.

// keySlotKind is how a route waits for its key's slot.
type keySlotKind int

const (
	// keySlotUnset is the zero value: an access that says nothing. It is
	// refused at registration and never reaches a request.
	keySlotUnset keySlotKind = iota
	// keySlotNone: a key's MaxConcurrency doesn't hold the route.
	keySlotNone
	// keySlotEager: the request waits for its slot before its handler
	// begins.
	keySlotEager
	// keySlotLazy: it waits in serve's try, so a stream is kept alive
	// while it waits.
	keySlotLazy
)

// keyCapped says whether who's key, or the one it was issued under, has a
// MaxConcurrency.
func keyCapped(who access.Identity) bool {
	return who.MaxConcurrency > 0 || who.Issuer != nil && who.Issuer.MaxConcurrency > 0
}

// slotExempt says a request is let through before its route's slot is
// looked at, whatever the route declares: a GET (a poll, a list) that
// isn't a realtime upgrade, a HEAD or OPTIONS, and a count_tokens, which a
// provider's MaxConcurrency doesn't count either. It is the one rule
// TestKeySlotRoutesReachVendor reads to tell a route that reaches a vendor
// from one a key's cap never holds, so it is not written twice.
//
// A count is matched by the route as well as the path: Gemini's
// models/{model}:countTokens and Anthropic's /v1/messages/count_tokens,
// never a path that merely ends that way under a subtree route (native's
// /v1/owl/native/<provider>/<path>, the Codex backend's), which would
// otherwise reach its vendor without taking the slot.
func slotExempt(mux *routeMux, r *http.Request) bool {
	if r.Method == http.MethodGet && !realtimeUpgrade(r) ||
		r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	_, pattern := mux.Handler(r)
	switch pattern {
	case "POST /v1beta/models/{call...}":
		return strings.HasSuffix(r.URL.Path, ":countTokens")
	case "POST /v1/messages/count_tokens":
		return true
	}
	return false
}

// keySlots holds each request of a key with a MaxConcurrency to it, on
// the routes that declare a slot at their registration.
func (s *Server) keySlots(mux *routeMux, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := access.Caller(r.Context())
		if !keyCapped(who) || slotExempt(mux, r) {
			next.ServeHTTP(w, r)
			return
		}
		kind := mux.accessOf(r).slot
		if kind != keySlotEager && kind != keySlotLazy {
			next.ServeHTTP(w, r)
			return
		}
		h := &keyHold{s: s, who: who, turn: make(chan struct{}, 1)}
		defer h.release()
		if kind == keySlotEager {
			if _, err := h.take(r.Context()); err != nil {
				return // its agent went away while it waited: nothing was sent
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyHoldKey{}, h)))
	})
}

type keyHoldKey struct{}

// keyHold is one request's slot in its key's lane, and its issuer's.
type keyHold struct {
	s   *Server
	who access.Identity
	// turn is held by the one taking the slot, so two parts of a request
	// asking at once take one slot between them; it waits on no lock
	// release needs
	turn chan struct{}

	mu     sync.Mutex
	held   bool
	closed bool // the request is done: what is taken after goes back at once
	rels   []func()
}

// take waits for the request's slot, once: taken already, or the request
// done, it returns at once. waited is how long it stood in the queues; err
// is ctx's when it ended first, with nothing taken, and a later take
// waits again.
func (h *keyHold) take(ctx context.Context) (waited time.Duration, err error) {
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	defer func() { <-h.turn }()
	h.mu.Lock()
	done := h.held || h.closed
	h.mu.Unlock()
	if done {
		return 0, nil
	}
	var rels []func()
	for _, k := range []*access.Identity{&h.who, h.who.Issuer} {
		if k == nil || k.MaxConcurrency <= 0 {
			continue
		}
		rel, w, err := h.s.keyLanes.take(ctx, keyLane(k.KeyID), k.MaxConcurrency, 0, 0, nil)
		waited += w
		if err != nil {
			for _, f := range rels {
				f()
			}
			return waited, err
		}
		rels = append(rels, rel)
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		for _, f := range rels {
			f()
		}
		return waited, nil
	}
	h.held, h.rels = true, rels
	h.mu.Unlock()
	return waited, nil
}

// release gives the slots back, once the request is done.
func (h *keyHold) release() {
	h.mu.Lock()
	h.closed = true
	rels := h.rels
	h.rels = nil
	h.mu.Unlock()
	for _, f := range rels {
		f()
	}
}

// keyLane is a gateway key's lane in keyLanes, apart from every
// provider's.
func keyLane(id string) string { return "key:" + id }

// keySlot waits for the slot of the key ctx's request came with, when
// its route holds it (keySlots) and it isn't taken yet; 0 and nil when
// there is none to wait for.
func keySlot(ctx context.Context) (time.Duration, error) {
	h, _ := ctx.Value(keyHoldKey{}).(*keyHold)
	if h == nil {
		return 0, nil
	}
	return h.take(ctx)
}

// KeyLanes is how each gateway key with a MaxConcurrency stands, by its
// id: its requests in flight and those waiting their turn.
func (s *Server) KeyLanes() map[string]Lane {
	s.keyLanes.mu.Lock()
	defer s.keyLanes.mu.Unlock()
	out := map[string]Lane{}
	for who, ln := range s.keyLanes.m {
		out[strings.TrimPrefix(who, "key:")] = Lane{Busy: ln.busy, Waiting: len(ln.queue), Limit: ln.limit}
	}
	return out
}
