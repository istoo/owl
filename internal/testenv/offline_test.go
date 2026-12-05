package testenv

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/dialguard"
)

func TestLocal(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:80": true, "[::1]:443": true, "localhost:3425": true, "LOCALHOST.:1": true,
		"owl.localhost:80": true, "0.0.0.0:80": true, "[::]:80": true, "127.8.0.1:9": true,
		"models.dev:443": false, "api.kimi.com:443": false, "10.0.0.132:22": false,
		"192.168.1.2:80": false, "localhost.example.com:80": false, "decide.test:443": false,
	} {
		if got := local(addr); got != want {
			t.Errorf("local(%q) = %v, want %v", addr, got, want)
		}
	}
}

// Offline lets a loopback server answer through http.DefaultClient and
// refuses a vendor's host without dialing it.
func TestOffline(t *testing.T) {
	tr := http.DefaultTransport.(*http.Transport)
	restore := Offline()
	t.Cleanup(restore)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("here")) }))
	defer srv.Close()
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatalf("loopback refused: %v", err)
	}
	resp.Body.Close()
	clone := tr.Clone() // a transport made from it after the call
	for _, c := range []*http.Client{http.DefaultClient, {Transport: clone}} {
		_, err := c.Get("https://models.dev/api.json")
		if err == nil || !strings.Contains(err.Error(), "tests stay off the network") {
			t.Errorf("models.dev: %v", err)
		}
	}
}

// TestOfflineRefusesAPublicHost is the guard a package's tests now rest
// on by default: a request to a public name must fail before it is
// dialed. If the guard is missing, the request answers and this test
// fails.
func TestOfflineRefusesAPublicHost(t *testing.T) {
	restore := Offline()
	t.Cleanup(restore)
	resp, err := http.Get("https://example.com/")
	if err == nil {
		resp.Body.Close()
		t.Fatal("example.com answered: the package's tests reach the network")
	}
	if !strings.Contains(err.Error(), "tests stay off the network") {
		t.Fatalf("example.com: %v, not testenv's refusal", err)
	}
}

// TestAllowNetworkRestoresTheDialGuard holds the opt-out: it takes down
// the guard Offline installed, so a package that asked to be online can
// reach a host, and its restore is harmless afterwards.
func TestAllowNetworkRestoresTheDialGuard(t *testing.T) {
	restore := Offline()
	t.Cleanup(restore)
	if !dialguard.On() {
		t.Fatal("Offline installed no dial guard")
	}
	if err := dialguard.Check("example.com:443"); err == nil {
		t.Fatal("the dial guard allowed example.com")
	}
	AllowNetwork("a test of the opt-out")
	if dialguard.On() {
		t.Fatal("AllowNetwork left the dial guard installed")
	}
	if err := dialguard.Check("example.com:443"); err != nil {
		t.Fatalf("after AllowNetwork the dial guard still refuses: %v", err)
	}
}

// TestAllowNetworkNeedsAReason rejects an opt-out that does not say why.
func TestAllowNetworkNeedsAReason(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("AllowNetwork accepted an empty reason")
		}
	}()
	AllowNetwork(" \t")
}
