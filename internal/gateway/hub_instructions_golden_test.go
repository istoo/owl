package gateway

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/mcpwire"
)

// TestHubInstructionsGolden holds the router's first line and its
// instructions for a fixed set of servers. The golden was recorded on
// 6b589ab89, before HubLine and its helpers moved to internal/mcpwire; it
// proves the gateway's instruction text is unchanged to the byte now that
// the gateway and the hub call one set of helpers.
func TestHubInstructionsGolden(t *testing.T) {
	b, err := os.ReadFile("testdata/hub-instructions.golden")
	if err != nil {
		t.Fatal(err)
	}
	var line, about string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			t.Fatalf("golden line %q", l)
		}
		s, err := strconv.Unquote(v)
		if err != nil {
			t.Fatalf("golden %s: %v", k, err)
		}
		switch k {
		case "LINE":
			line = s
		case "ABOUT":
			about = s
		default:
			t.Fatalf("golden key %q", k)
		}
	}
	ss := []mcpwire.HubServer{
		{Name: "wiki", About: "A GitHub repository's wiki.", Known: true,
			Tools: []mcpwire.HubToolNote{{Name: "search", About: "Search pages."}, {Name: "read", About: "Read a page."}}},
		{Name: "fs", Title: "File System", About: "Reads files: local ones, and remote ones; never writes.", Known: true,
			Tools: []mcpwire.HubToolNote{{Name: "read_file", About: "Reads a file, whole."}}},
		{Name: "long", About: strings.Repeat("word ", 120), Known: true,
			Tools: []mcpwire.HubToolNote{{Name: "t1", About: strings.Repeat("detail ", 40)}, {Name: "t2", About: "Another."}}},
		{Name: "中文", About: "描述：带逗号、括号（不切开）。", Known: true,
			Tools: []mcpwire.HubToolNote{{Name: "工具", About: "读一段文字，多字节。"}}},
		{Name: "bare"},
	}
	if got := mcpwire.HubLine(ss); got != line {
		t.Errorf("HubLine changed:\n got %q\nwant %q", got, line)
	}
	if got := hubAbout(ss, "This router: la-box.", " Its tools are given on demand: say so here."); got != about {
		t.Errorf("hubAbout changed:\n got %q\nwant %q", got, about)
	}
}
