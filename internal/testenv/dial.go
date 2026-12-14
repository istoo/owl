package testenv

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/istoo/owl/internal/pathwithin"
)

// A dialer or transport built by hand outside netproxy must be wired to
// dialguard, the one place a test's guard is asked (#57): a transport of
// its own asks before every DialContext connection, and a net.Dialer's
// dial is passed through dialguard.Wrap. A site that is meant to stay
// outside that is listed in dialAllowed with why; a listed site that is
// gone fails too. Without the guard, a transport the package builds
// itself reaches the real vendor in a test: #56's //backend-api/codex/x
// reached chatgpt.com.

// dialAllowed are the hand-built transports and dialers, by
// "file function" (or package-level variable), with how each reaches
// dialguard or why it needs no connection off this computer.
var dialAllowed = map[string]string{
	"internal/testenv/offline.go Offline":     "the dial Offline wraps with dialguard.Wrap, and the default net/http uses when DialContext is nil",
	"internal/dialguard/dialguard.go Wrap":    "the nil next it falls back to is the dial Wrap asks the guard before, in the same function",
	"internal/dialguard/dialguard.go Default": "the net/http default dialer Default hands to the caller, with Wrap's guard in front",

	"internal/netproxy/lan.go lanDialCap":        "the one dial every dispatched transport goes through; it wraps the default dialer in dialguard.Wrap when the transport named none",
	"internal/netproxy/v4fallback.go v4Fallback": "the one dial every dispatched transport goes through; it wraps a default dialer in dialguard.Wrap when one is named",
	"internal/netproxy/resolve.go resolveTLS":    "the one dial every dispatched transport goes through; it wraps a default dialer in dialguard.Wrap when one is named",
	"internal/netproxy/bridge.go bridgeConn":     "its DialContext is DialSOCKS, which asks the guard for the target and the proxy",
	"internal/netproxy/bridge.go DialSOCKS":      "asks the guard for the target and the proxy before either connection",
	"internal/netproxy/shell.go dialShell":       "a proxy the login shell names; asks dialguard.Check before the probe dial",

	"internal/testenv/lan.go OwnAddrReachable": "dials a listener it just made on this computer's own address, never a vendor",

	"internal/provider/pluginsignin_paste.go openPastedCallback": "a plugin's callback on loopback; DialContext is dialguard.Default()",
	"internal/provider/claude_signin.go signInFlow.claudePaste":  "Claude Code's callback on loopback; DialContext is dialguard.Default()",
	"internal/provider/remote_moved.go dialable":                 "a Remote owl's addresses; its dial is wrapped in dialguard.Wrap",

	"internal/library/bili_saved.go biliFetch":      "a bili on this computer; DialContext is dialguard.Default()",
	"internal/library/bili_config.go biliAskReload": "a bili on this computer; DialContext is dialguard.Default()",

	"internal/agent/reach.go realReachProbe":       "a base the user set; DialContext is dialguard.Default()",
	"internal/agent/codex_proxy.go realProxyProbe": "a proxy the user set; DialContext is dialguard.Default()",
	"internal/agent/avibe.go avibeAt":              "Avibe's unix socket on this computer; no network dial",
	"internal/agent/shelley.go shelleySend":        "Shelley's unix socket on this computer; no network dial",
	"internal/agent/wsl.go wslViaListening":        "the gateway on this computer's own WSL address; a test swaps the probe",

	"internal/gui/pageservice.go pageServiceTransport": "a plugin's service on loopback; DialContext is wrapped in dialguard.Wrap",
	"internal/gui/web.go toGatewayTransport":           "the local gateway on loopback; DialContext is dialguard.Default()",
	"internal/gui/dev_on.go backendClient":             "the dev backend on loopback; DialContext is wrapped in dialguard.Wrap",

	"internal/codexrelay/relay.go Leave":             "a relay on this computer; DialContext is dialguard.Default()",
	"internal/otlp/otel.go newOTelExporter":          "an OTLP endpoint the user set; DialContext is dialguard.Default()",
	"internal/mcpauth/mcpauth.go protectedTransport": "a sign-in's own direct and proxied dialers; the direct transport goes through netproxy.Dispatch, the proxied one asks dialguard.Check",

	"internal/gateway/offline.go dialHost":                            "the other providers' hosts, dialled to tell whether this computer is offline; its dial is wrapped in dialguard.Wrap",
	"internal/gateway/gateway.go Taken":                               "the gateway's own address; asks dialguard.Check before the probe dial",
	"internal/gateway/upstream_transport.go plainVendorTransport":     "a vendor transport built by hand; upstreamTransport puts it through netproxy.Dispatch, which wraps its dial",
	"internal/gateway/image_fetch_guard.go publicTransport.RoundTrip": "a caller's download; its direct DialContext is dialPinned, which wraps the dialer in dialguard.Wrap, and through a proxy it is dialguard.Default()",
	"internal/gateway/image_fetch_guard.go guardDialer":               "the downloader's address check; dialPinned wraps this dialer's DialContext in dialguard.Wrap",
	"internal/gateway/handover.go forwardCallback":                    "the predecessor owl's unix socket on this computer; no network dial",
	"internal/provider/workbuddy_images.go WBConfigClient":            "its transport goes through netproxy.Dispatch, which wraps its dial",

	"internal/omarchy/hypr.go WatchClicks": "Hyprland's unix socket on this computer; no network dial",
	"internal/omarchy/niri.go niriDial":    "niri's unix socket on this computer; no network dial",

	"internal/cli/web_cli.go answers":       "dials 127.0.0.1 only, to see whether the page's port is taken",
	"internal/handoff/handoff_unix.go Take": "the owl before this one's unix socket on this computer; no network dial",
}

// DialSite is a hand-built http.Transport or net.Dialer, or a net/tls
// dial call, in a non-test Go file.
type DialSite struct {
	File string // relative to the module root, slash-separated
	Func string // enclosing function (a method by its receiver), or package-level variable
}

func (s DialSite) String() string { return s.File + " " + s.Func }

// DialSites lists the hand-built transports and dialers in the Go file at
// path, which is rel (relative to the module root, slash-separated). A
// file that doesn't parse lists nothing: that is the compiler's to judge.
func DialSites(rel string, src []byte) []DialSite {
	f, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	var stack []ast.Node
	var sites []DialSite
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		if dialNode(n) {
			if fn := dialSiteOf(stack); fn != "" {
				sites = append(sites, DialSite{File: rel, Func: fn})
			}
		}
		return true
	})
	return sites
}

// dialNode says n builds a transport or a dialer, or dials directly.
func dialNode(n ast.Node) bool {
	switch x := n.(type) {
	case *ast.CompositeLit:
		return typeName(x.Type) == "http.Transport" || typeName(x.Type) == "net.Dialer"
	case *ast.ValueSpec:
		return typeName(x.Type) == "net.Dialer"
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "new" && len(x.Args) == 1 {
			return typeName(x.Args[0]) == "http.Transport" || typeName(x.Args[0]) == "net.Dialer"
		}
		sel, ok := x.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			return false
		}
		switch pkg.Name + "." + sel.Sel.Name {
		case "net.Dial", "net.DialTimeout", "net.DialIP", "net.DialTCP", "net.DialUDP", "net.DialUnix",
			"tls.Dial", "tls.DialWithDialer":
			return true
		}
	}
	return false
}

// typeName is e's "pkg.Type" for a package type, "" otherwise.
func typeName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name + "." + t.Sel.Name
		}
	case *ast.StarExpr:
		return typeName(t.X)
	}
	return ""
}

// dialSiteOf is the function (a method by its receiver) around the node at
// the top of stack; without one, the outermost package-level variable (a
// transport built in an initialiser).
func dialSiteOf(stack []ast.Node) string {
	for i := len(stack) - 1; i >= 0; i-- {
		fd, ok := stack[i].(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fd.Recv == nil || len(fd.Recv.List) == 0 {
			return fd.Name.Name
		}
		recv := fd.Recv.List[0].Type
		if star, ok := recv.(*ast.StarExpr); ok {
			recv = star.X
		}
		if id, ok := recv.(*ast.Ident); ok {
			return id.Name + "." + fd.Name.Name
		}
		return fd.Name.Name
	}
	for _, n := range stack {
		if vs, ok := n.(*ast.ValueSpec); ok && len(vs.Names) > 0 {
			return vs.Names[0].Name
		}
	}
	return ""
}

// dialHere checks the package being tested, and the listed sites of that
// package that are gone. testenv.Run calls it after the tests, so the
// package that adds a hand-built transport or dialer fails its own run, a
// -run of one test included.
func dialHere() error {
	root, ok := moduleRoot()
	if !ok {
		return nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return nil
	}
	if !pathwithin.Within(dir, root) {
		return nil
	}
	relDir, err := filepath.Rel(root, dir)
	if err != nil {
		return nil
	}
	relDir = filepath.ToSlash(relDir)
	files, err := filepath.Glob("*.go")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var bad []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		for _, site := range DialSites(path.Join(relDir, name), src) {
			seen[site.String()] = true
			if _, ok := dialAllowed[site.String()]; !ok {
				bad = append(bad, site.String())
			}
		}
	}
	sort.Strings(bad)
	var stale []string
	for key := range dialAllowed {
		if path.Dir(key) != relDir {
			continue
		}
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	var msg []string
	if len(bad) > 0 {
		msg = append(msg, "transports and dialers built by hand, not in dialAllowed:\n\t"+strings.Join(bad, "\n\t"))
	}
	if len(stale) > 0 {
		msg = append(msg, "dialAllowed names sites that no longer exist:\n\t"+strings.Join(stale, "\n\t"))
	}
	if len(msg) == 0 {
		return nil
	}
	return fmt.Errorf("a dial off this computer goes through dialguard (netproxy.Dispatch or dialguard.Wrap):\n%s", strings.Join(msg, "\n"))
}
