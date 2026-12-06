package sessions

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildHandoffFromTranscript(t *testing.T) {
	s := Session{
		Agent: "claude",
		ID:    "ses-abc-123",
		Cwd:   "/Users/dev/project",
		Title: "Fix auth token refresh race",
	}
	tr := Transcript{
		Parts: []Part{
			{Role: "user", Kind: "text", Text: "Investigate why refresh tokens race across two owl instances."},
			{Role: "assistant", Kind: "tool_use", Name: "Read"},
			{Role: "assistant", Kind: "tool_use", Name: "Bash"},
			{Role: "tool", Kind: "tool_result", Name: "Read", Text: "func renewSaved() {}"},
			{Role: "assistant", Kind: "tool_use", Name: "Read"},
			{Role: "assistant", Kind: "text", Text: "Found renewSaved acquires a lax file lock; switching to LockStrictTimeout."},
			{Role: "user", Kind: "text", Text: "Add regression tests and verify with -race."},
			{Role: "assistant", Kind: "text", Text: "Added 6 tests; 4 fail on the old code and all pass under -race."},
		},
	}

	brief := BuildHandoffFromTranscript(s, tr, "gemini")
	if brief.Goal == "" || !strings.Contains(brief.Goal, "refresh tokens race") {
		t.Fatalf("Goal = %q, want original user prompt", brief.Goal)
	}
	if len(brief.ToolsUsed) != 2 || brief.ToolsUsed[0] != "Read" || brief.ToolsUsed[1] != "Bash" {
		t.Fatalf("ToolsUsed = %v, want [Read Bash]", brief.ToolsUsed)
	}
	if brief.RecentTurns != 4 {
		t.Fatalf("RecentTurns = %d, want 4", brief.RecentTurns)
	}
	if !strings.Contains(brief.Markdown, "# Cross-Agent Session Handoff") || !strings.Contains(brief.Markdown, "LockStrictTimeout") {
		t.Fatalf("Markdown missing expected content:\n%s", brief.Markdown)
	}
	if !strings.Contains(brief.LaunchCommand, "gemini") || !strings.Contains(brief.LaunchCommand, "/Users/dev/project") {
		t.Fatalf("LaunchCommand = %q, want cd into project and run gemini", brief.LaunchCommand)
	}
}

// A handoff built from a real agent transcript says what the session was for,
// which tools it exercised and what was said. A transcript's speaker is its
// Role (user, assistant or tool) and its Kind says what the part is (text,
// thinking, tool_use, tool_result, ...), as every agent's reader writes them.
func TestBuildHandoffFromRealTranscript(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sess1.jsonl")
	writeLines(t, file,
		claudeUser(1, `"Investigate why refresh tokens race across two owl instances."`),
		claudeBlocks("m1", 2, `{"type":"text","text":"I'll trace the token refresh path."}`),
		claudeBlocks("m1", 3, `{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/a/auth.go"}}`),
		claudeUser(4, `[{"type":"tool_result","tool_use_id":"t1","content":"func renew() {}"}]`),
		claudeBlocks("m2", 5, `{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"go test ./..."}}`),
		claudeUser(6, `[{"type":"tool_result","tool_use_id":"t2","content":"ok"}]`),
		claudeBlocks("m2", 7, `{"type":"text","text":"Added regression tests and verified with -race."}`),
	)
	tr, err := TranscriptOf(Session{Agent: "claude", ID: "sess1", Path: file})
	if err != nil {
		t.Fatal(err)
	}
	brief := BuildHandoffFromTranscript(Session{Agent: "claude", ID: "sess1", Path: file}, tr, "gemini")
	if !strings.Contains(brief.Goal, "refresh tokens race") {
		t.Fatalf("Goal = %q, want the session's first user prompt", brief.Goal)
	}
	if want := []string{"Read", "Bash"}; !reflect.DeepEqual(brief.ToolsUsed, want) {
		t.Fatalf("ToolsUsed = %v, want %v", brief.ToolsUsed, want)
	}
	if brief.RecentTurns != 3 {
		t.Fatalf("RecentTurns = %d, want 3 (the user's prompt and the two assistant texts)", brief.RecentTurns)
	}
	for _, want := range []string{"## Recent Context", "I'll trace the token refresh path.", "Added regression tests and verified with -race."} {
		if !strings.Contains(brief.Markdown, want) {
			t.Fatalf("Markdown missing %q:\n%s", want, brief.Markdown)
		}
	}
	if strings.Contains(brief.Markdown, "func renew() {}") {
		t.Fatalf("Markdown shows a tool result as a turn:\n%s", brief.Markdown)
	}
}
