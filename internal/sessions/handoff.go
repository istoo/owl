package sessions

import (
	"fmt"
	"strings"
)

// HandoffBrief is a structured, compact cross-agent context handoff document
// synthesized from any readable session transcript so a user can switch
// smoothly between Claude Code, Codex, Gemini CLI, OpenCode, Pi, etc.
type HandoffBrief struct {
	Agent         string   `json:"agent"`
	ID            string   `json:"id"`
	Target        string   `json:"target,omitempty"`
	Cwd           string   `json:"cwd,omitempty"`
	Title         string   `json:"title,omitempty"`
	Goal          string   `json:"goal,omitempty"`
	ToolsUsed     []string `json:"toolsUsed,omitempty"`
	RecentTurns   int      `json:"recentTurns"`
	Markdown      string   `json:"markdown"`
	LaunchCommand string   `json:"launchCommand,omitempty"`
}

const (
	handoffMaxRecentParts = 12
	handoffPartCharLimit  = 1200
)

// BuildHandoff constructs a structured Markdown handoff brief from s and its
// transcript, plus a ready-to-run shell command for the requested target agent
// (claude, codex, gemini, opencode, pi, etc.).
func BuildHandoff(s Session, target string) (HandoffBrief, error) {
	tr, err := TranscriptOf(s)
	if err != nil {
		return HandoffBrief{}, err
	}
	return BuildHandoffFromTranscript(s, tr, target), nil
}

// BuildHandoffFromTranscript builds a HandoffBrief from an already-read Transcript.
func BuildHandoffFromTranscript(s Session, tr Transcript, target string) HandoffBrief {
	target = strings.ToLower(strings.TrimSpace(target))
	brief := HandoffBrief{
		Agent:  s.Agent,
		ID:     s.ID,
		Target: target,
		Cwd:    s.Cwd,
		Title:  strings.TrimSpace(s.Title),
	}

	var goal string
	seenTools := map[string]bool{}
	var tools []string
	var convo []Part

	for _, p := range tr.Parts {
		// A transcript's speaker is its Role and what it says is its Kind
		// (text, thinking, tool_use, tool_result, context or image), as every
		// agent's reader writes them.
		if p.Kind == "tool_use" {
			name := strings.TrimSpace(p.Name)
			if name != "" && !seenTools[name] {
				seenTools[name] = true
				tools = append(tools, name)
			}
		}
		if p.Kind != "text" {
			continue
		}
		switch p.Role {
		case "user":
			txt := strings.TrimSpace(p.Text)
			if txt != "" {
				if goal == "" {
					goal = trimRunes(txt, 500)
				}
				convo = append(convo, p)
			}
		case "assistant":
			if strings.TrimSpace(p.Text) != "" {
				convo = append(convo, p)
			}
		}
	}
	brief.Goal = goal
	brief.ToolsUsed = tools

	if len(convo) > handoffMaxRecentParts {
		convo = convo[len(convo)-handoffMaxRecentParts:]
	}
	brief.RecentTurns = len(convo)

	var md strings.Builder
	md.WriteString("# Cross-Agent Session Handoff\n\n")
	fmt.Fprintf(&md, "- **Source agent**: `%s` (session `%s`)\n", s.Agent, s.ID)
	if s.Cwd != "" {
		fmt.Fprintf(&md, "- **Working directory**: `%s`\n", s.Cwd)
	}
	if brief.Title != "" {
		fmt.Fprintf(&md, "- **Session title**: %s\n", brief.Title)
	}
	if len(tools) > 0 {
		fmt.Fprintf(&md, "- **Tools exercised**: %s\n", strings.Join(tools, ", "))
	}
	md.WriteString("\n## Original Goal\n\n")
	if goal != "" {
		md.WriteString(goal)
		md.WriteString("\n")
	} else {
		md.WriteString("_(no initial user prompt recorded)_\n")
	}

	if len(convo) > 0 {
		md.WriteString("\n## Recent Context (latest exchanges)\n\n")
		for _, p := range convo {
			role := "User"
			if p.Role == "assistant" {
				role = "Assistant"
			}
			fmt.Fprintf(&md, "### %s\n%s\n\n", role, trimRunes(strings.TrimSpace(p.Text), handoffPartCharLimit))
		}
	}

	md.WriteString("## Next Steps\n\nContinue from the current working tree state and recent context above. Check `git status` and `git diff` first before making further edits.\n")
	brief.Markdown = md.String()
	brief.LaunchCommand = handoffLaunchCommand(s.Cwd, target)
	return brief
}

func handoffLaunchCommand(cwd, target string) string {
	var cmd string
	switch target {
	case "claude":
		cmd = `claude`
	case "codex":
		cmd = `codex`
	case "gemini":
		cmd = `gemini`
	case "opencode":
		cmd = `opencode`
	case "pi":
		cmd = `pi`
	case "omp":
		cmd = `omp`
	default:
		return ""
	}
	if cwd != "" {
		return inFolder(cwd, cmd)
	}
	return cmd
}

func trimRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}
