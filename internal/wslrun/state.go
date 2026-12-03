package wslrun

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/istoo/owl/internal/edit"
	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/settings"
)

// OnWSLNet says base (an agent's gateway URL) names an address Windows has
// on a WSL network: where a distro under NAT reaches the gateway.
func OnWSLNet(base string) bool {
	h := base
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	ip := net.ParseIP(strings.Trim(h, "[]"))
	if ip == nil {
		return false
	}
	return slices.ContainsFunc(Nets(), func(n *net.IPNet) bool { return n.IP.Equal(ip) }) || slices.ContainsFunc(WSLVia(), ip.Equal)
}

// A firewall that keeps WSL off vEthernet (WSL) and can't be opened (a
// company's 火绒企业版, H1_B1_K1 on X: "我wsl只能通过vEthernet(172开头)访问
// 主机，而防火墙不允许"), lets the distro reach Windows at its own address on
// the LAN all the same. A distro under NAT whose way to the gateway on the
// WSL network is found shut is pointed at such an address of Windows'
// (agent.wslFindVia), which the gateway, on loopback, then listens at too:
// the WSL vias, kept in owl's folder (wsl-via), one address a line.
// Under NAT a distro's connection to that address comes from the address
// itself (Windows NATs it, tried on Windows 11 with WSL 2), and nothing
// else is let in there: a connection from anywhere else (the LAN) is
// closed as soon as it is taken (viaListener). A request that comes there
// from Windows' own address or a WSL network, with the WSL key, is this
// computer's, as on the WSL network (fromWSL).

// WSLVia are the WSL vias (Via), and wslTrying those being tried.
// None off Windows unless the tests serve WSL there. Vars for the tests.
var WSLVia = func() []net.IP {
	if runtime.GOOS != "windows" && !ServeEverywhere {
		return nil
	}
	v, _ := Via()
	return v
}

var wslTrying = func() []net.IP {
	if runtime.GOOS != "windows" && !ServeEverywhere {
		return nil
	}
	_, t := Via()
	return t
}

// WSLViaAll are the vias and those being tried: where the gateway listens.
func WSLViaAll() []net.IP { return append(slices.Clone(WSLVia()), wslTrying()...) }

// SetWSLVia makes via the WSL vias and trying those tried
// (SetVia); the gateway listens at them within wslWatch, at once in
// this process.
func SetWSLVia(via, trying []string) error {
	if err := SetVia(via, trying); err != nil {
		return err
	}
	select {
	case viaChanged <- struct{}{}:
	default:
	}
	return nil
}

// viaChanged asks a listener to look again now: a WSL via was set.
var viaChanged = make(chan struct{}, 1)

// ViaChanged is the channel a listener waits on to look at the WSL vias
// again now, which SetWSLVia signals.
func ViaChanged() <-chan struct{} { return viaChanged }

// ServeEverywhere lets the tests serve WSL networks off Windows.
var ServeEverywhere = false

// WSLKeyPrefix starts the WSL key. Neither sk-owl- (a named gateway
// key's, looked up among the keys) nor owl- (the token with an agent's
// id after it, agentOf).
const WSLKeyPrefix = "wsl-"

var wslKey struct {
	sync.Mutex
	v, at string // the key, and the file it was read from
}

func wslKeyPath() string { return filepath.Join(settings.Dir(), "wsl-key") }

// WSLKey is the key owl gives the agents of a WSL distro that reaches
// the gateway on the WSL network (OnWSLNet): made once, kept in owl's
// folder, readable by this user only. "" when it can't be read or made, and
// the agent is given the gateway's token as before.
func WSLKey() string {
	wslKey.Lock()
	defer wslKey.Unlock()
	path := wslKeyPath()
	if wslKey.v != "" && wslKey.at == path {
		return wslKey.v
	}
	b, err := os.ReadFile(path)
	if err == nil {
		if k := strings.TrimSpace(string(b)); strings.HasPrefix(k, WSLKeyPrefix) && len(k) > len(WSLKeyPrefix)+16 {
			wslKey.v, wslKey.at = k, path
			return k
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "" // unknown: never written over
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	k := WSLKeyPrefix + hex.EncodeToString(buf)
	if err := os.MkdirAll(settings.Dir(), 0o700); err != nil {
		return ""
	}
	// made 0600 first, so the write keeps that mode
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600); err == nil {
		f.Close()
	} else if !errors.Is(err, os.ErrExist) {
		return ""
	}
	if err := edit.WriteAtomic(path, []byte(k+"\n")); err != nil {
		return ""
	}
	wslKey.v, wslKey.at = k, path
	return k
}

// WSLKeyMade is the WSL key when one was made, "" when not: for telling
// whether a key is it without making one.
func WSLKeyMade() string { return WSLKeyHeld() }

// WSLKeyHeld is the WSL key as the gateway takes it: the one in owl's
// folder, read again when the cache is empty (another owl made it).
func WSLKeyHeld() string {
	path := wslKeyPath()
	wslKey.Lock()
	v, at := wslKey.v, wslKey.at
	wslKey.Unlock()
	if v != "" && at == path {
		return v
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return WSLKey()
}

// WSLToken is what v, a key a caller sent, stands for when it is the WSL
// key: the gateway's token, with the agent's id after it when the key has
// one (WSLKey()+"-codex" is Token+"-codex", TokenFor). "" when it isn't.
func WSLToken(v, k string) string {
	v = strings.TrimSpace(v)
	if k == "" || len(v) < len(k) {
		return ""
	}
	head, rest := v[:len(k)], v[len(k):]
	if subtle.ConstantTimeCompare([]byte(head), []byte(k)) != 1 {
		return ""
	}
	if rest == "" {
		return gwaddr.Token
	}
	if id, ok := strings.CutPrefix(rest, "-"); ok && id != "" {
		return gwaddr.Token + "-" + id
	}
	return ""
}
