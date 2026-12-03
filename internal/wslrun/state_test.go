package wslrun

import (
	"net"
	"os"
	"regexp"
	"testing"
)

// The golden below was recorded in the gateway on the tree before the
// move (dfa99b3b9) and is compared after it, line for line: the key's
// shape and file, its cache per path, and what OnWSLNet makes of each
// kind of base URL.

var wslKeyShape = regexp.MustCompile(`^wsl-[0-9a-f]{48}$`)

// fakeWSLNets makes cidrs the WSL networks Windows has an address on.
func fakeWSLNets(t *testing.T, cidrs ...string) {
	t.Helper()
	var nets []*net.IPNet
	for _, c := range cidrs {
		ip, n, err := net.ParseCIDR(c)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		nets = append(nets, n)
	}
	old := Nets
	Nets = func() []*net.IPNet { return nets }
	t.Cleanup(func() { Nets = old })
}

func TestWSLKeyGolden(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	key := WSLKey()
	if !wslKeyShape.MatchString(key) {
		t.Fatalf("key %q is not wsl- and 48 hex digits", key)
	}
	b, err := os.ReadFile(wslKeyPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != key+"\n" {
		t.Fatalf("file %q, want the key and a newline", b)
	}
	if fi, err := os.Stat(wslKeyPath()); err != nil {
		t.Fatal(err)
	} else if os.PathSeparator == '/' && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, want 0600", fi.Mode().Perm())
	}
	// the same key again, from the cache, while the path is the same
	if got := WSLKey(); got != key {
		t.Fatalf("second WSLKey = %q, want %q", got, key)
	}
	// another HOME is another path: read there, and made when none is
	moved := t.TempDir()
	t.Setenv("HOME", moved)
	t.Setenv("USERPROFILE", moved)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if other := WSLKey(); !wslKeyShape.MatchString(other) || other == key {
		t.Fatalf("key under another HOME = %q, want a new wsl- key", other)
	}
}

func TestOnWSLNetGolden(t *testing.T) {
	fakeWSLNets(t, "172.17.32.1/20", "fd00::1/64")
	oldVia := WSLVia
	WSLVia = func() []net.IP { return []net.IP{net.ParseIP("10.0.0.132"), net.ParseIP("::1")} }
	t.Cleanup(func() { WSLVia = oldVia })
	for _, c := range []struct {
		base string
		ok   bool
	}{
		{"http://172.17.32.1:3425/v1", true},
		{"172.17.32.1", true},
		{"http://172.17.32.1", true},
		{"https://172.17.32.1:443/v1/messages?beta=true", true},
		{"http://[fd00::1]:3425/v1", true},
		{"http://10.0.0.132:3425", true},     // a WSL via
		{"http://[::1]:3425", true},          // an IPv6 WSL via
		{"http://172.17.38.240:3425", false}, // on the network, not Windows' address
		{"http://172.17.32.2:3425", false},
		{"https://10.9.9.9:443", false},
		{"http://example.com:3425", false},
		{"not a url", false},
		{"", false},
	} {
		if got := OnWSLNet(c.base); got != c.ok {
			t.Errorf("OnWSLNet(%q) = %v, want %v", c.base, got, c.ok)
		}
	}
}
