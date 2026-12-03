package gateway

import (
	"reflect"
	"testing"

	"github.com/istoo/owl/internal/claudecode"
	"github.com/istoo/owl/internal/codexcat"
	"github.com/istoo/owl/internal/gwaddr"
)

// TestGatewayHooksAreItsFunctions holds the gateway's registrations to the
// functions they name: the call through the lower package and the call in
// the gateway are the same implementation, so a hook reached by an agent
// answers exactly as it did when the agent imported the gateway.
func TestGatewayHooksAreItsFunctions(t *testing.T) {
	for _, c := range []struct {
		name string
		hook any
		fn   any
	}{
		{"codexcat.CodexDesktopCatalog", codexcat.CodexDesktopCatalog, codexDesktopCatalog},
		{"claudecode.LetGoIdleClaudeCode", claudecode.LetGoIdleClaudeCode, letGoIdleClaudeCode},
		{"gwaddr.LANURLs", gwaddr.LANURLs, lanURLs},
	} {
		if c.hook == nil {
			t.Errorf("%s is not registered", c.name)
			continue
		}
		if reflect.ValueOf(c.hook).Pointer() != reflect.ValueOf(c.fn).Pointer() {
			t.Errorf("%s is not the gateway's function", c.name)
		}
	}
}
