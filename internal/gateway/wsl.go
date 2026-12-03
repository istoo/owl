package gateway

import (
	"context"
	"log"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/wslrun"
)

// A WSL distro in NAT networking (WSL's default) reaches Windows at the
// address Windows has on the WSL network (vEthernet (WSL), 172.17.32.1 for
// a distro at 172.17.38.240), not at 127.0.0.1. owl wrote that address
// into the distro's agents, but the gateway listened on 127.0.0.1 alone, so
// Codex and the other CLIs there were refused or timed out until the user
// shared owl on the local network (zaidu259434 on X: "启动codex这些cli连接
// 会失败，没自动启动owl的网关"). Now, while the gateway is on loopback, it
// also listens on each address Windows has on a WSL network, and a request
// that arrives there from that network with the WSL key (wslrun.WSLKey,
// which owl writes into those agents only) is this computer's, as it is from a
// distro in mirrored networking, whose 127.0.0.1 is Windows'. Anything else
// arriving there is judged as a request from another machine: a container
// of Docker Desktop's, which shares that network, has no key.

// viaListener lets in only connections from Windows' own address it
// listens at (a NATed distro's), or from a WSL network.
type viaListener struct{ net.Listener }

func (l viaListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if viaPeer(c.RemoteAddr(), c.LocalAddr()) {
			return c, nil
		}
		c.Close()
	}
}

// viaPeer: a connection from peer to local, a WSL via, is let in.
func viaPeer(peer, local net.Addr) bool {
	p, ok1 := peer.(*net.TCPAddr)
	l, ok2 := local.(*net.TCPAddr)
	if !ok1 || !ok2 {
		return false
	}
	return p.IP.Equal(l.IP) || slices.ContainsFunc(wslrun.Nets(), func(n *net.IPNet) bool { return n.Contains(p.IP) })
}

// ownIP: this computer has ip on one of its interfaces now. A var for the
// tests.
var ownIP = func(ip net.IP) bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(addrs, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		return ok && n.IP.Equal(ip)
	})
}

// fromWSL: r came to an address Windows has on a WSL network, from that
// network, with the WSL key.
func fromWSL(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(peer)
	la, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	tcp, ok := la.(*net.TCPAddr)
	if ip == nil || ip.IsLoopback() || !ok || tcp.IP.IsLoopback() || tcp.IP.IsUnspecified() {
		return false
	}
	if !slices.ContainsFunc(wslrun.Nets(), func(n *net.IPNet) bool { return n.IP.Equal(tcp.IP) && n.Contains(ip) }) &&
		!(slices.ContainsFunc(wslrun.WSLViaAll(), tcp.IP.Equal) && viaPeer(&net.TCPAddr{IP: ip}, tcp)) {
		return false
	}
	k := wslrun.WSLKeyHeld()
	if k == "" {
		return false
	}
	if v, _ := r.Context().Value(wslPathKeyCtx{}).(string); wslrun.WSLToken(v, k) != "" {
		return true
	}
	return slices.ContainsFunc(callerKeys(r), func(v string) bool { return wslrun.WSLToken(v, k) != "" })
}

// wslPathKeyCtx holds the WSL key a request's path began with
// (takeWSLPathKey).
type wslPathKeyCtx struct{}

// takeWSLPathKey is r without the WSL key its path begins with, which is
// kept for fromWSL: /wsl-…/v1/messages is /v1/messages. A client that
// can't send the key as its own is given it in the address: Claude Science
// takes only ANTHROPIC_BASE_URL, with no key of owl's (it sends its
// Claude sign-in as its bearer), and http there only to a loopback
// address, so in a distro under NAT it is given the relay owl runs
// there (agent/claudescience_wsl.go), http://127.0.0.1:<port>/wsl-…, to
// this address on the WSL network. A path whose first segment isn't the
// key is left as it is.
func takeWSLPathKey(r *http.Request) *http.Request {
	seg, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !strings.HasPrefix(seg, wslrun.WSLKeyPrefix) {
		return r
	}
	if wslrun.WSLToken(seg, wslrun.WSLKeyHeld()) == "" {
		return r
	}
	r2 := r.Clone(context.WithValue(r.Context(), wslPathKeyCtx{}, seg))
	r2.URL.Path = "/" + rest
	if raw := r2.URL.RawPath; raw != "" {
		_, rawRest, _ := strings.Cut(strings.TrimPrefix(raw, "/"), "/")
		r2.URL.RawPath = "/" + rawRest
	}
	r2.RequestURI = r2.URL.RequestURI()
	return r2
}

// asFromLoopback is r as a request from this computer: from loopback, its
// WSL key put back as the gateway's token, so it is judged, counted and
// routed as an agent on this machine's is.
func asFromLoopback(r *http.Request) *http.Request {
	k := wslrun.WSLKeyHeld()
	r2 := r.Clone(r.Context())
	_, port, _ := net.SplitHostPort(r.RemoteAddr)
	r2.RemoteAddr = net.JoinHostPort("127.0.0.1", port)
	if a := strings.TrimSpace(r2.Header.Get("Authorization")); len(a) >= 7 && strings.EqualFold(a[:7], "Bearer ") {
		if t := wslrun.WSLToken(a[7:], k); t != "" {
			r2.Header.Set("Authorization", "Bearer "+t)
		}
	}
	for _, h := range []string{"x-api-key", "x-goog-api-key"} {
		if t := wslrun.WSLToken(r2.Header.Get(h), k); t != "" {
			r2.Header.Set(h, t)
		}
	}
	if q := r2.URL.Query(); q.Has("key") {
		if t := wslrun.WSLToken(q.Get("key"), k); t != "" {
			q.Set("key", t)
			r2.URL.RawQuery = q.Encode()
		}
	}
	return r2
}

// wslWatch is how often the gateway looks for WSL networks come or gone:
// WSL's VM, and its adapter with it, starts with the first distro and goes
// with wsl --shutdown, often on another address.
var wslWatch = 10 * time.Second

// serveWSL serves srv on each address Windows has on a WSL network, while
// the gateway listens on loopback alone, until ctx ends.
func (s *Server) serveWSL(ctx context.Context, srv *http.Server) {
	if runtime.GOOS != "windows" && !wslrun.ServeEverywhere {
		return
	}
	lns := map[string]net.Listener{}
	defer func() {
		for _, ln := range lns {
			ln.Close()
		}
	}()
	look := func() {
		want := map[string]bool{}
		via := map[string]bool{}
		if s.onLoopback() {
			for _, n := range wslrun.Nets() {
				want[net.JoinHostPort(n.IP.String(), gwaddr.Port())] = true
			}
			for _, ip := range wslrun.WSLViaAll() {
				if a := net.JoinHostPort(ip.String(), gwaddr.Port()); !want[a] && ownIP(ip) {
					want[a], via[a] = true, true
				}
			}
		}
		for a, ln := range lns {
			if !want[a] {
				ln.Close()
				delete(lns, a)
			}
		}
		for a := range want {
			if lns[a] != nil {
				continue
			}
			ln, err := net.Listen("tcp", a)
			if err != nil {
				log.Printf("gateway: can't listen for WSL at %s: %v", a, err)
				continue
			}
			if via[a] {
				ln = viaListener{ln}
			}
			lns[a] = ln
			go srv.Serve(ln)
		}
	}
	look()
	t := time.NewTicker(wslWatch)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			look()
		case <-wslrun.ViaChanged():
			look()
		}
	}
}

// onLoopback: the gateway listens on loopback alone now — not shared on
// every address, nor at an address OWL_ADDR pins beyond loopback.
func (s *Server) onLoopback() bool {
	s.lnMu.Lock()
	ln := s.ln
	s.lnMu.Unlock()
	if ln == nil {
		return false
	}
	a, ok := ln.Addr().(*net.TCPAddr)
	return ok && a.IP.IsLoopback()
}
