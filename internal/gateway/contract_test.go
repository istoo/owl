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
// internal/provider, the hooks the gateway and the agent call through in
// internal/provider, internal/codexcat, internal/claudecode and
// internal/gwaddr, the draw and video model selection in internal/media,
// and the web search's selection in internal/search.
// A name added back here, even as a forwarding alias, would let callers keep
// importing the whole gateway for it (ADR 0003: no old and new side by
// side).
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

		"Drawer": true, "DrawerChoice": true, "DrawerMissing": true,
		"DrawerMissingOf": true, "DrawerHidden": true, "GroupDraws": true,
		"DrawingMembers": true, "DrawsModel": true, "ResolveDrawing": true,
		"DrawnAs": true, "DrawsFamily": true, "ListedDrawer": true,
		"DrawsGrok": true, "DrawsCopilot": true, "DrawsMuse": true, "DrawsCodex": true,
		"Drawers": true, "DrawersOf": true, "OfferedDrawers": true,
		"VendorPicksDrawer": true, "AutoDrawer": true, "ImagesOnly": true,
		"PluginDrawsGemini": true, "MediaModels": true, "ImageModels": true,
		"ImageModel": true, "GPTImageGen": true, "GPTImageGenOf": true,
		"MediaMembers": true, "MediaGroupFirst": true, "ServesKind": true,
		"CanDecide": true, "ServesDecision": true, "KindDecision": true,
		"IsWorkBuddy": true, "GoogleAccount": true, "Videomakers": true,
		"VideomakersOf": true, "OfferedVideomakers": true, "CustomVideomakers": true,
		"CustomVideomakersOf": true, "VideoBase": true, "Videomaker": true,
		"VideomakerMissing": true, "VideomakerMissingOf": true, "AutoVideomaker": true,
		"MinimaxHost": true, "FilmsMiniMax": true, "MinimaxDrawers": true,
		"MakesMiniMaxVideo": true, "DrawsMiniMax": true, "DrawsWorkBuddy": true,
		"CodexDrawer": true, "CodexDrawerFamily": true, "IsArk": true, "IsMiniMaxHost": true,

		"drawer": true, "drawerMissing": true, "drawingMembers": true,
		"drawsModel": true, "resolveDrawing": true, "drawnAs": true,
		"drawsFamily": true, "drawsGrok": true, "drawsCopilot": true,
		"drawsMuse": true, "drawsCodex": true, "kindModel": true,
		"mediaModels": true, "mediaMembers": true, "servesKind": true,
		"offChatList": true, "mediaGroupFirst": true, "canDecide": true,
		"servesDecision": true, "isWorkBuddy": true, "googleAccount": true,
		"customVideomakers": true, "customVideomakersOf": true, "videoBase": true,
		"arkVideoModel": true, "videomaker": true, "minimaxHost": true,
		"filmsMiniMax": true, "minimaxVideomakers": true, "makesMiniMaxVideo": true,
		"drawsMiniMax": true, "minimaxDrawers": true, "wbDrawers": true,
		"drawsWorkBuddy": true, "gptImageGen": true, "gptImageGenOf": true,
		"isArk": true, "isMiniMaxHost": true, "decisionModels": true,
		"codexDrawerFamily": true, "grokDrawerFamily": true, "codexDrawers": true,
		"grokDrawers": true, "grokVideoModels": true, "minimaxDrawModels": true,
		"minimaxVideoModels": true, "museDrawer": true, "kindDecision": true,

		"searchesItself": true, "geminiKeySearches": true, "searchModel": true,
		"searchModels": true, "searchModelsHosts": true, "modelSearches": true,
		"modelSearchesAny": true, "pluginSearches": true, "searchesAlone": true,
		"partSearcher": true, "searchHosts": true, "searcher": true,
		"searchRank": true, "manualRelayRank": true, "namedSearcherRank": true,
		"autoSearcher": true, "autoSearcherReady": true, "SearcherGone": true,
		"SearcherOff": true, "SearcherCant": true, "SearcherNoneOf": true,
		"chosenSearcher": true, "namedSearcher": true, "searcherModels": true,
		"smallReadyOf": true, "smallCand": true, "smallCands": true,
		"smallKept": true, "smallKey": true, "keptSmallCands": true,
		"smallWords": true, "rankSmall": true, "falseFirst": true,
		"searcherModel": true, "searcherReady": true, "searchServed": true,
		"canSearch": true, "CanSearch": true, "NamedSearchModel": true,
		"arkHost": true, "codexSearchModel": true, "codexSearches": true,
		"searchNative": true, "searchOwl": true, "remoteSearch": true,
		"remoteSearchesAny": true, "searchableModel": true,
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
		t.Errorf("gateway exports the moved contract again: %s\ncallers use internal/gwaddr, internal/mcpwire, internal/claudedesk, internal/wslrun, internal/catalog, internal/provider, internal/codexcat, internal/claudecode, internal/media and internal/search", strings.Join(found, ", "))
	}
}
