package media

import (
	"github.com/istoo/owl/internal/provider"
)

// isWorkBuddy is whether p is a WorkBuddy account, either build's: the
// built-in's, or the WorkBuddy plugin's.
func IsWorkBuddy(p provider.Provider) bool {
	if p.Account == nil {
		return false
	}
	id := p.PluginProvider()
	if id == "" {
		id = p.Account.Agent
	}
	return id == "workbuddy" || id == provider.WorkBuddyAIID
}
