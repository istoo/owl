package provider

import (
	"context"
	"errors"
)

// Antigravity subscription proxying via either @magpie-community/opencode-antigravity-auth
// or @magpie-community/opencode-agy-cli-auth violates Google Antigravity's Terms
// of Service (clauses (a) and (b)) and risks suspending Antigravity access.
// Both plugins are blocked in internal/plugin/withdrawn.go; owl offers no
// migration onto agy-cli.
const (
	agyCLIID      = "agy-cli"
	agyCLIPackage = "@magpie-community/opencode-agy-cli-auth"
)

// errAntigravityProxyRemoved is returned whenever a caller attempts to move
// Antigravity accounts onto the blocked agy-cli proxy plugin.
var errAntigravityProxyRemoved = errors.New("moving Antigravity accounts to agy-cli is disabled: proxying Antigravity subscriptions violates Google's Terms of Service. Use a Gemini API key or official Antigravity directly")

// AgyMoveUsers always returns nil: owl no longer offers migrating accounts
// onto the agy-cli proxy plugin.
func AgyMoveUsers() []string { return nil }

// MoveToAgy always refuses: owl no longer installs or migrates accounts onto
// @magpie-community/opencode-agy-cli-auth.
func MoveToAgy(ctx context.Context) ([]ImportedAccount, error) {
	return nil, errAntigravityProxyRemoved
}
