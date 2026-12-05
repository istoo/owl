package sessions

import (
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
			{Kind: "user", Text: "Investigate why refresh tokens race across two owl instances."},
			{Kind: "tool", Name: "Read"},
			{Kind: "tool", Name: "Bash"},
			{Kind: "tool", Name: "Read"},
			{Kind: "assistant", Text: "Found renewSaved acquires a lax file lock; switching to LockStrictTimeout."},
			{Kind: "user", Text: "Add regression tests and verify with -race."},
			{Kind: "assistant", Text: "Added 6 tests; 4 fail on the old code and all pass under -race."},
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
