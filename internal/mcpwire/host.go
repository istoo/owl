package mcpwire

import (
	"os"
	"strings"
	"sync"
	"unicode"
)

// HostName is this computer's name, what the router says of itself to an
// agent on another computer when the user set no words of their own.
func HostName() string { return hostName() }

// hostName is this computer's name as people know it (MacBook-Pro, not
// MacBook-Pro.local).
var hostName = sync.OnceValue(func() string {
	h, _ := os.Hostname()
	h, _, _ = strings.Cut(h, ".")
	return Label(h)
})

// Label is a header's name for an agent or a computer, if it is a fit one
// to show: short, one word of printable characters.
func Label(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 64 || strings.IndexFunc(v, func(r rune) bool { return !unicode.IsPrint(r) || unicode.IsSpace(r) }) >= 0 {
		return ""
	}
	return v
}
