package media

import (
	"github.com/istoo/owl/internal/provider"
)

// googleAccount is a Google sign-in, Gemini CLI's or Antigravity's, which
// asks Code Assist; a plugin's is left to the plugin.
func GoogleAccount(p provider.Provider) bool {
	return p.Account != nil && (p.Account.Agent == "gemini" || p.Account.Agent == "antigravity") && !p.IsPlugin()
}
