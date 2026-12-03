package mcpwire

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/istoo/owl/internal/plugin"
)

// MCPHub is set by the library; nil, the hub has no server.
var MCPHub Hub

// RunMCP serves /mcp/run/<server>: a server owl runs by its command,
// for an agent on this computer given it that way (library's ServeRun);
// nil until the library sets it.
var RunMCP func(w http.ResponseWriter, r *http.Request, name string)

// RunClient names the agent behind a request to /mcp/run/<server>, the
// route only Codex is given: what its headers say, else Codex. Set by
// the gateway.
var RunClient func(r *http.Request) string

// SharedLibrary is the Library as another owl is told it (JSON), set
// by the app: the gateway doesn't know the library package.
var SharedLibrary func() ([]byte, error)

// PluginToolsOf are the tools of the plugin called name (plugin.Name of
// its spec) while it is on and Plugin tools is served: what the MCP hub
// lists for its Library server. Set by the gateway.
var PluginToolsOf func(ctx context.Context, name string) ([]plugin.Tool, error)

// RunPluginToolOf runs tool of the plugin called name for agent, as the
// MCP hub calls it: the text it answered, or why it couldn't run. The hub
// has held the call to the caller's key limit already. Set by the
// gateway.
var RunPluginToolOf func(ctx context.Context, name, tool string, args json.RawMessage, agent string) (string, error)
