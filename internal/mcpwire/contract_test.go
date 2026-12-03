package mcpwire

import (
	"context"
	"os"
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// TestContractGolden holds every naming value the contract hands other
// programs: paths, headers, _meta keys, JSON-RPC methods and tool names.
// Agents, other owls and scripts name these; a refactor that changes one
// changes what they see.
func TestContractGolden(t *testing.T) {
	got := map[string]string{
		"HubMCPPath":           HubMCPPath,
		"HubMCPAll":            HubMCPAll,
		"HubProjectSep":        HubProjectSep,
		"RouterHeader":         RouterHeader,
		"HubRootsMeta":         HubRootsMeta,
		"HubClientMeta":        HubClientMeta,
		"HubModelMeta":         HubModelMeta,
		"HubSessionMeta":       HubSessionMeta,
		"ToolsMCPPath":         ToolsMCPPath,
		"ToolsMCPOne":          ToolsMCPOne,
		"ImageMCPPath":         ImageMCPPath,
		"GenerateImageTool":    GenerateImageTool,
		"GenerateVideoTool":    GenerateVideoTool,
		"GenerationResultTool": GenerationResultTool,
		"DrawAgent":            DrawAgent,
		"MCPCalledMethod":      MCPCalledMethod,
		"MediaModelMethod":     MediaModelMethod,
		"SearchMCPPath":        SearchMCPPath,
		"VisionMCPPath":        VisionMCPPath,
		"MemoryMCPPath":        MemoryMCPPath,
		"MemoryCwdHeader":      MemoryCwdHeader,
		"MemoryClientHeader":   MemoryClientHeader,
		"SessionsMCPPath":      SessionsMCPPath,
		"BrowserMCPPath":       BrowserMCPPath,
		"BrowserSessionHeader": BrowserSessionHeader,
	}
	want := map[string]string{
		"HubMCPPath":           "/mcp/owl/hub/",
		"HubMCPAll":            "/mcp/owl/hub",
		"HubProjectSep":        "~",
		"RouterHeader":         "X-Magpie-Router",
		"HubRootsMeta":         "owl/roots",
		"HubClientMeta":        "owl/client",
		"HubModelMeta":         "owl/model",
		"HubSessionMeta":       "owl/session",
		"ToolsMCPPath":         "/mcp/owl/tools",
		"ToolsMCPOne":          "/mcp/owl/tools/",
		"ImageMCPPath":         "/mcp/owl/image",
		"GenerateImageTool":    "generate_image",
		"GenerateVideoTool":    "generate_video",
		"GenerationResultTool": "generation_result",
		"DrawAgent":            "owl-image/1",
		"MCPCalledMethod":      "owl/toolCalled",
		"MediaModelMethod":     "owl/media_model",
		"SearchMCPPath":        "/mcp/owl/web-search",
		"VisionMCPPath":        "/mcp/owl/vision",
		"MemoryMCPPath":        "/mcp/owl/memory",
		"MemoryCwdHeader":      "X-Magpie-Cwd",
		"MemoryClientHeader":   "X-Magpie-Mcp-Client",
		"SessionsMCPPath":      "/mcp/owl/sessions",
		"BrowserMCPPath":       "/mcp/owl/browser",
		"BrowserSessionHeader": "X-Magpie-Browser-Session",
	}
	for name, w := range want {
		if g := got[name]; g != w {
			t.Errorf("%s = %q, want %q", name, g, w)
		}
	}
	if g := HubAgentOf("claude~1a2b3c4d5e6f"); g != "claude" {
		t.Errorf("HubAgentOf project = %q", g)
	}
	if g := HubAgentOf("claude@wsl:Ubuntu"); g != "claude@wsl:Ubuntu" {
		t.Errorf("HubAgentOf agent = %q", g)
	}
	if g := ToolPrefix("@magpie-community/tools-search1api@0.1.1"); g != "search1api" {
		t.Errorf("ToolPrefix = %q", g)
	}
}

// TestHubContextRoundTrip checks that each context value written is the
// one read back by the exported helpers the gateway and the library both
// call: one package holds the key type, so a writer and a reader in
// different packages cannot disagree.
func TestHubContextRoundTrip(t *testing.T) {
	ctx := context.Background()
	c := HubCaller{Roots: []string{"file:///work"}, Client: "claude-code/2.1", Session: "s1"}
	if got := HubCallerOf(WithHubCaller(ctx, c)); got.Client != c.Client || got.Session != c.Session || len(got.Roots) != 1 {
		t.Errorf("caller: %+v", got)
	}
	v := HubVisitor{Away: true, Held: true, Key: "k"}
	if got := HubVisitorOf(WithHubVisitor(ctx, v)); got != v {
		t.Errorf("visitor: %+v", got)
	}
	if FromRouter(ctx) || !FromRouter(WithRouter(ctx)) {
		t.Error("router flag")
	}
}

// TestHubVisitorGives holds what each kind of caller is given.
func TestHubVisitorGives(t *testing.T) {
	here := HubVisitor{}
	away := HubVisitor{Away: true}
	held := HubVisitor{Away: true, Held: true}
	keyed := HubVisitor{Away: true, Key: "k"}
	for _, c := range []struct {
		name string
		v    HubVisitor
		s    HubServer
		want bool
	}{
		{"here every", here, HubServer{Name: "x", HereOnly: true, Program: true}, true},
		{"away plain", away, HubServer{Name: "x"}, true},
		{"away hereonly", away, HubServer{Name: "x", HereOnly: true}, false},
		{"held program", held, HubServer{Name: "x", Program: true}, false},
		{"away keyed", away, HubServer{Name: "x", Keyed: true}, false},
		{"keyed keyed", keyed, HubServer{Name: "x", Keyed: true}, true},
		{"keyed hereonly", keyed, HubServer{Name: "x", HereOnly: true}, false},
	} {
		if got := c.v.Gives(c.s); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// TestHubLineGolden holds the router's first line as agents show it.
func TestHubLineGolden(t *testing.T) {
	if g := HubLine(nil); g != "" {
		t.Errorf("no server: %q", g)
	}
	ss := []HubServer{{Name: "wiki", About: "A GitHub repository's wiki."}, {Name: "fs"}}
	if g, w := HubLine(ss), "Tools of wiki (A GitHub repository's wiki), fs."; g != w {
		t.Errorf("HubLine: %q, want %q", g, w)
	}
}
