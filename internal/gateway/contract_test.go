package gateway

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// TestGatewayExportsNoContractNames keeps the address, token, version and
// path contract in internal/gwaddr, the MCP hub, server paths, headers and
// _meta keys in internal/mcpwire, Claude Desktop's alias, tier and list
// rules in internal/claudedesk, Claude Science's id in internal/claudedesk too,
// the WSL contract and state in internal/wslrun, the model-thinking knowledge
// (which model thinks how, and an effort's budget) in internal/catalog, and
// the auto-mode review knowledge and Antigravity's model-level rules in
// internal/provider, and the hooks the gateway and the agent call through in
// internal/provider, internal/codexcat, internal/claudecode and
// internal/gwaddr. A name added back here, even as a forwarding alias,
// would let callers keep importing the whole gateway for it (ADR 0003: no
// old and new side by side).
func TestGatewayExportsNoContractNames(t *testing.T) {
	moved := map[string]bool{
		"DefaultAddr": true, "Token": true, "TokenFor": true, "Version": true,
		"Addr": true, "SavedURL": true, "URL": true, "Port": true,
		"CodexPath": true, "AgentPath": true, "AgentURL": true,

		"DesktopID": true, "DesktopNumber": true, "DesktopListed1M": true,
		"DesktopTierNames": true, "DesktopTiers": true, "SetDesktopTier": true,
		"DesktopCatalogID": true, "DesktopBehavesAs": true, "DesktopTierAliases": true,
		"DesktopDiscovers": true, "DesktopInferenceModels": true, "DesktopTierRows": true,

		"HubMCPPath": true, "HubProjectSep": true, "HubAgentOf": true, "HubMCPAll": true,
		"HubTool": true, "HubCaller": true, "HubRootsMeta": true, "HubClientMeta": true,
		"HubModelMeta": true, "HubSessionMeta": true, "WithHubCaller": true,
		"HubCallerOf": true, "Hub": true, "HubServer": true, "HubVisitor": true,
		"WithHubVisitor": true, "HubVisitorOf": true, "RouterHeader": true,
		"WithRouter": true, "FromRouter": true, "HubToolNote": true, "MCPHub": true,
		"HubLine": true, "ToolsMCPPath": true, "ToolsMCPOne": true, "ToolPrefix": true,
		"HostName": true, "ImageMCPPath": true, "GenerateImageTool": true,
		"GenerateVideoTool": true, "GenerationResultTool": true, "ImageToolProps": true,
		"VideoToolProps": true, "ResultToolProps": true, "DrawAgent": true,
		"MCPCalled": true, "MCPCalledMethod": true, "MediaModelMethod": true,
		"SearchMCPPath": true, "VisionMCPPath": true, "MemoryMCPPath": true,
		"SessionsMCPPath": true, "BrowserMCPPath": true, "BrowserSessionHeader": true,
		"MemoryCwdHeader": true, "MemoryClientHeader": true,
		"PluginToolsOf": true, "RunPluginToolOf": true, "RunClient": true,
		"RunMCP": true, "SharedLibrary": true,

		"WSLNets": true, "wslNets": true, "OnWSLNet": true, "WSLVia": true,
		"wslTrying": true, "wslViaAll": true, "SetWSLVia": true, "wslLook": true,
		"wslKeyPrefix": true, "wslKey": true, "wslKeyPath": true, "WSLKey": true,
		"WSLKeyMade": true, "wslKeyHeld": true, "wslToken": true,
		"wslServeEverywhere": true,

		"ThinksOnlyWhenAsked": true, "AdaptiveThinking": true, "ByStrength": true,
		"ThinkingBudget": true, "AsksAdaptively": true, "AdaptiveWithEffort": true,
		"anthropicModel": true, "claudeVersion": true, "adaptiveOnly": true,
		"noXhigh": true, "claudeVersionOf": true, "glmOutputEffort": true,
		"geminiVersion": true, "geminiGeneration": true, "effortRank": true,
		"budgetOf": true, "effortOf": true, "effortOfBudget": true, "fitEffort": true,

		"AutoModeReviewed": true, "AutoModeReviewable": true, "AutoModeAnswered": true,
		"AntigravityFormat": true, "AntigravityModel": true,
		"antigravityLevels": true, "antigravityLevelNames": true,
		"ScienceID": true,

		"StandIn": true, "SetToGroup": true, "ClassifierStandIn": true,
		"CodexOwnOnly": true, "CodexModelNow": true, "CodexSideSet": true,
		"CodexSideModel": true, "CodexDesktopChanged": true,
		"CodexDesktopCatalog": true, "SharedAgentModels": true,
		"LetGoIdleClaudeCode": true, "LANURLs": true,
	}
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	fset := token.NewFileSet()
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					if moved[d.Name.Name] {
						found = append(found, name+": func "+d.Name.Name)
					}
					return false
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, id := range s.Names {
							if moved[id.Name] {
								found = append(found, name+": "+id.Name)
							}
						}
					case *ast.TypeSpec:
						if moved[s.Name.Name] {
							found = append(found, name+": type "+s.Name.Name)
						}
					}
				}
				return false
			}
			return true
		})
	}
	if len(found) > 0 {
		t.Errorf("gateway exports the moved contract again: %s\ncallers use internal/gwaddr, internal/mcpwire, internal/claudedesk, internal/wslrun, internal/catalog, internal/provider, internal/codexcat and internal/claudecode", strings.Join(found, ", "))
	}
}
