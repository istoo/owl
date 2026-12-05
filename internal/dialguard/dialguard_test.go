package dialguard_test

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/istoo/owl/internal/dialguard"
)

// Wrap asks the guard before next, and never calls next for a tcp address
// the guard refuses: the connection is not made under any name.
func TestWrapRefusesBeforeNext(t *testing.T) {
	refused := errors.New("not this computer")
	restore := dialguard.Set(func(addr string) error {
		if addr == "vendor.example:443" {
			return refused
		}
		return nil
	})
	defer restore()
	called := false
	next := func(context.Context, string, string) (net.Conn, error) {
		called = true
		return nil, nil
	}
	if _, err := dialguard.Wrap(next)(context.Background(), "tcp", "vendor.example:443"); !errors.Is(err, refused) {
		t.Fatalf("tcp: %v, want the refusal", err)
	}
	if called {
		t.Fatal("next was called for a refused address")
	}
	if _, err := dialguard.Wrap(next)(context.Background(), "tcp", "localhost:80"); err != nil {
		t.Fatalf("loopback: %v", err)
	}
	if !called {
		t.Fatal("next was not called for an allowed address")
	}
}

// A unix socket is this computer's own and is never asked.
func TestWrapLeavesUnixAlone(t *testing.T) {
	restore := dialguard.Set(func(string) error { return errors.New("refused") })
	defer restore()
	called := false
	next := func(context.Context, string, string) (net.Conn, error) {
		called = true
		return nil, nil
	}
	if _, err := dialguard.Wrap(next)(context.Background(), "unix", "/tmp/sock"); err != nil {
		t.Fatalf("unix: %v", err)
	}
	if !called {
		t.Fatal("a unix socket was refused")
	}
}

// With no guard installed, Wrap is the dial it wraps.
func TestNoGuardIsTheDial(t *testing.T) {
	restore := dialguard.Set(nil)
	defer restore()
	called := false
	next := func(context.Context, string, string) (net.Conn, error) {
		called = true
		return nil, nil
	}
	if _, err := dialguard.Wrap(next)(context.Background(), "tcp", "vendor.example:443"); err != nil {
		t.Fatalf("%v", err)
	}
	if !called {
		t.Fatal("next was not called with no guard installed")
	}
}

// Set returns the guard it replaced, nil too.
func TestSetRestores(t *testing.T) {
	first := func(string) error { return errors.New("first") }
	second := func(string) error { return errors.New("second") }
	// testenv installs the offline guard for every package; start from none
	restoreOffline := dialguard.Set(nil)
	defer restoreOffline()
	restoreNone := dialguard.Set(first)
	defer restoreNone()
	restoreFirst := dialguard.Set(second)
	if err := dialguard.Check("x"); err == nil || err.Error() != "second" {
		t.Fatalf("Check = %v, want second", err)
	}
	restoreFirst()
	if err := dialguard.Check("x"); err == nil || err.Error() != "first" {
		t.Fatalf("Check after restore = %v, want first", err)
	}
	restoreNone()
	if err := dialguard.Check("x"); err != nil {
		t.Fatalf("Check with no guard = %v", err)
	}
}
