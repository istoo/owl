package testenv

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/istoo/owl/internal/dialguard"
)

// Offline keeps the package's tests off the network: http.DefaultTransport
// (and so http.DefaultClient, and every transport cloned from it after the
// call) dials this computer only — localhost, a name under .localhost, a
// loopback or unspecified address — and refuses anything else before it is
// looked up, saying so on stderr once per address. Every other dial owl
// builds itself asks the same guard (dialguard), through netproxy.Transport,
// the default dialer netproxy gives a transport, or the DialContext the
// transport is built with, so a vendor's transport the package builds by
// hand is refused too (#57). A test that wants a vendor serves it
// on loopback and points the request there (an httptest.Server, a
// Transport rewriting the host). Without it the tests of internal/gateway
// and internal/provider asked the real models.dev (its catalog, fetched as
// each plugin host started), api.github.com, chatgpt.com and Devin's
// server.codeium.com with made-up accounts, and a plan key with a vendor's
// real base URL would have its windows read for routing (#1016).
//
// RunIn installs it before the tests, so every package that goes through
// testenv is off the network by default. A package that really needs a
// vendor's server in a test calls AllowNetwork with a reason, from its
// setup. Calling Offline twice is one install: the second returns a
// restore that does nothing, and so does each restore after the first.
func Offline() (restore func()) {
	offlineMu.Lock()
	defer offlineMu.Unlock()
	if offlineInstalled || len(offlineAllowed) > 0 {
		// already on, or a package asked before RunIn installed it
		return func() {}
	}
	var mu sync.Mutex
	said := map[string]bool{}
	guard := func(addr string) error {
		if local(addr) {
			return nil
		}
		mu.Lock()
		if !said[addr] {
			said[addr] = true
			fmt.Fprintf(os.Stderr, "testenv: a test asked %s, refused: tests stay off the network\n", addr)
		}
		mu.Unlock()
		return fmt.Errorf("testenv: %s is not this computer; tests stay off the network", addr)
	}
	restoreGuard := dialguard.Set(guard)
	offlineInstalled = true
	offlineRestore = func() {
		restoreGuard()
	}
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return uninstallOffline
	}
	dial := t.DialContext
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	was := t.DialContext
	t.DialContext = dialguard.Wrap(dial)
	offlineRestore = func() {
		t.DialContext = was
		restoreGuard()
	}
	return uninstallOffline
}

// Offline's state, held by the process: RunIn installs the guard, and a
// package's AllowNetwork takes it down. A restore is idempotent, so the
// defer RunIn puts on it is harmless after an opt-out.
var (
	offlineMu        sync.Mutex
	offlineInstalled bool
	offlineRestore   func()
	offlineAllowed   []string
)

// uninstallOffline removes the guard Offline installed, if it is still
// there.
func uninstallOffline() {
	offlineMu.Lock()
	if !offlineInstalled {
		offlineMu.Unlock()
		return
	}
	restore := offlineRestore
	offlineInstalled = false
	offlineRestore = nil
	offlineMu.Unlock()
	if restore != nil {
		restore()
	}
}

// AllowNetwork opts this package's tests out of Offline, so a test can
// reach a vendor's server, and records why. Call it from a TestMain's
// setup, with the reason a package can't serve the vendor on loopback; an
// empty reason is a mistake and panics. A package that needs only one test
// online should prefer pointing that test at a loopback fake.
func AllowNetwork(reason string) {
	if strings.TrimSpace(reason) == "" {
		panic("testenv.AllowNetwork: say why the tests need the network")
	}
	offlineMu.Lock()
	offlineAllowed = append(offlineAllowed, reason)
	offlineMu.Unlock()
	uninstallOffline()
}

// local says addr, a host:port, is this computer, without looking it up.
func local(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
}
