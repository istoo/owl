package gateway

import "github.com/istoo/owl/internal/mcpwire"

// The MCP hooks the library calls without importing the gateway: the
// gateway knows how a request names its client and how the plugin host's
// tools are reached, so it registers those in its init, beside the
// functions (docs/architecture/decisions/0004-hook-wiring.md).
func init() {
	mcpwire.PluginToolsOf = pluginToolsOf
	mcpwire.RunPluginToolOf = runPluginToolOf
	mcpwire.RunClient = runClient
}
