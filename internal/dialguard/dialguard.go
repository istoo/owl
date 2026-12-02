// Package dialguard lets a test process refuse an outbound network dial
// before it is made, wherever owl builds the dialer itself.
//
// testenv.Offline can only reach http.DefaultTransport and the transports
// cloned from it, while owl builds transports of its own: the gateway's
// upstream clients (vendorTransport, uploadTransport), a provider's
// sign-in, the gateway's downloader, a Library probe. Those dialled the
// real host in tests (#57: chatgpt.com answered a made-up account's
// request with 404 on CI, #56).
//
// A transport is made to ask Check before every tcp or udp dial by
// passing its DialContext through Wrap. testenv.Offline installs the guard
// with Set; with none installed the wrapper is the dial it wraps, so
// production behaviour is untouched. A unix socket is this computer's own
// and never asked.
package dialguard

import (
	"context"
	"net"
	"strings"
	"sync/atomic"
	"time"
)

// DialFunc is net.Dialer.DialContext's shape, and http.Transport's
// DialContext.
type DialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// guard holds the refusal function Set installed, nil when none is.
var guard atomic.Pointer[func(addr string) error]

// Set installs f as the guard every wrapped dial asks before it connects,
// and returns a function that puts back the guard it replaced (nil
// restores none). Tests call it from TestMain through testenv.Offline.
func Set(f func(addr string) error) (restore func()) {
	if f == nil {
		old := guard.Swap(nil)
		return func() { guard.Store(old) }
	}
	old := guard.Swap(&f)
	return func() { guard.Store(old) }
}

// Check asks the installed guard about addr: nil when none is installed or
// the guard allows it, the guard's error when it refuses.
func Check(addr string) error {
	if f := guard.Load(); f != nil {
		return (*f)(addr)
	}
	return nil
}

// On reports whether a guard is installed. netproxy reads it to leave the
// machine's system proxy unread in a test process (testenv.Offline), so a
// request cannot go out through a proxy owl did not choose.
func On() bool { return guard.Load() != nil }

// Wrap returns next with the guard in front of every tcp and udp dial: an
// address the guard refuses is not connected. A nil next is net.Dialer's
// own dial, as netproxy's other wrappers take it.
func Wrap(next DialFunc) DialFunc {
	if next == nil {
		next = (&net.Dialer{}).DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if strings.HasPrefix(network, "tcp") || strings.HasPrefix(network, "udp") {
			if err := Check(addr); err != nil {
				return nil, err
			}
		}
		return next(ctx, network, addr)
	}
}

// Default is the dial net/http's http.Transport makes when its DialContext
// is nil — a 30-second connect timeout and a 30-second keepalive — with the
// guard in front. A transport that named no dialer before is given this one
// and behaves as it did.
func Default() DialFunc {
	return Wrap((&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext)
}
