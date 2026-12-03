package gateway

import (
	"github.com/istoo/owl/internal/claudecode"
	"github.com/istoo/owl/internal/codexcat"
	"github.com/istoo/owl/internal/gwaddr"
)

// The gateway supplies what agents and the desktop list call through a
// lower package: they must not import the gateway (ADR 0003). Registering
// here, beside the functions, means a process that links the gateway has
// them before any command does anything (testenv's wiring guard holds it).
func init() {
	codexcat.CodexDesktopCatalog = codexDesktopCatalog
	claudecode.LetGoIdleClaudeCode = letGoIdleClaudeCode
	gwaddr.LANURLs = lanURLs
}
