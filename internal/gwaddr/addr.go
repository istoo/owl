// Package gwaddr is the gateway's contract with everything outside it:
// where it listens and is reached (Addr, URL, Port, SavedURL,
// DefaultAddr), the token agents send (Token, TokenFor), its version
// (Version, set by main), and the paths agents reach it by (CodexPath,
// AgentPath, AgentURL). It reads Settings and nothing else of owl's, so
// any layer may import it.
package gwaddr

import (
	"net"
	"strconv"

	"github.com/istoo/owl/internal/settings"
)

// DefaultAddr is where the gateway listens unless Settings' port or
// OWL_ADDR says otherwise.
const DefaultAddr = "127.0.0.1:3425"

// Token is the bearer token agents are told to use. The gateway only
// listens on loopback and accepts anything, but agents insist on one.
const Token = "owl"

// TokenFor is the token an agent that says nothing of itself in its
// User-Agent is told to use, so the gateway still knows it: Alma's requests
// go out as the AI SDK's ("ai-sdk/openai/…"), with nothing of Alma's own.
func TokenFor(agent string) string { return Token + "-" + agent }

// Version is set by main.
var Version = "dev"

// Addr is the listen address: OWL_ADDR, else Settings' port on
// loopback (settings.GatewayAddr).
func Addr() string { return settings.GatewayAddr() }

// SavedURL is URL by Settings alone, OWL_ADDR left aside: where the
// installed owl, whose settings these are, is reached.
func SavedURL() string { return "http://" + settings.SavedAddr() }

// URL is the base URL agents use, e.g. http://127.0.0.1:3425: a gateway
// listening on every interface is reached here on loopback.
func URL() string {
	a := Addr()
	if h, p, err := net.SplitHostPort(a); err == nil && (h == "" || net.ParseIP(h) != nil && net.ParseIP(h).IsUnspecified()) {
		a = net.JoinHostPort("127.0.0.1", p)
	}
	return "http://" + a
}

// Port is the gateway's port.
func Port() string {
	_, p, err := net.SplitHostPort(Addr())
	if err != nil {
		return strconv.Itoa(settings.DefaultPort)
	}
	return p
}
