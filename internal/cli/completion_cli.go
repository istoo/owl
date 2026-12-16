package cli

import (
	"fmt"
	"strings"
)

const completionUsage = `usage: owl completion <bash|zsh|fish>

  Print a shell completion script for owl.

  bash:
    eval "$(owl completion bash)"
    # or save to ~/.local/share/bash-completion/completions/owl

  zsh:
    eval "$(owl completion zsh)"
    # or save to a folder in $fpath as _owl

  fish:
    owl completion fish > ~/.config/fish/completions/owl.fish
`

type completionSpec struct {
	name string
	desc string
	subs []string
}

var completionCommands = []completionSpec{
	{"accounts", "Manage subscription accounts and sign-ins", []string{"add", "alias", "access-only", "checkin", "discovery", "export", "import", "project", "refresh", "switch", "switch-only"}},
	{"agents", "List every supported agent", []string{"--json"}},
	{"autostart", "Configure launch at login", []string{"on", "off"}},
	{"backup", "Export a sealed backup file", nil},
	{"claude-code", "Install or remove owl-managed Claude Code", []string{"install", "remove"}},
	{"completion", "Print shell completion script", []string{"bash", "zsh", "fish"}},
	{"cpu", "Capture a CPU profile from the running owl", nil},
	{"daemon", "Manage owl serve as a background service", []string{"install", "uninstall", "start", "stop", "restart", "status", "web"}},
	{"data", "Show or move owl's data folder", nil},
	{"gateway-key", "Manage shared gateway keys", []string{"list", "add", "rotate", "remove", "limit", "models", "accounts", "groups", "quotas", "concurrency", "mcp", "access", "admin", "move", "issue", "issuer", "oidc"}},
	{"github", "Configure GitHub sync", nil},
	{"goroutines", "Capture goroutine stacks from the running owl", nil},
	{"group", "Manage one routing group", []string{"add", "set", "rm", "rule"}},
	{"groups", "List routing groups", []string{"--json"}},
	{"healthcheck", "Exit 0 when the gateway answers", nil},
	{"heap", "Capture a heap profile from the running owl", nil},
	{"help", "Show help for a command", nil},
	{"https", "Configure HTTPS for remote access", []string{"on", "off", "import", "remove", "ca"}},
	{"import", "Import a provider link", nil},
	{"install", "Show or run agent install commands", nil},
	{"library", "Manage shared skills, MCP servers and instructions", []string{"project"}},
	{"licenses", "Show third-party notices", nil},
	{"log", "Show log paths or tail app.log", nil},
	{"ls", "List detected agents and their models", []string{"--json"}},
	{"mcp", "Run one of owl's stdio MCP servers", []string{"image", "browser", "search", "vision", "memory", "sessions"}},
	{"memory", "List, search, add or prune shared memories", []string{"list", "search", "add", "get", "forget", "prune", "stats"}},
	{"model", "Configure per-model settings", []string{"efforts", "api", "spec"}},
	{"models", "List available models", []string{"--json"}},
	{"mtls", "Manage client certificates for mTLS", []string{"on", "off", "issue", "list", "revoke"}},
	{"panel", "Open or close the menu bar quick panel", nil},
	{"plugin", "Manage OpenCode plugins and pi packages", []string{"add", "rm", "update", "on", "off", "login", "logout", "move", "migrate"}},
	{"presets", "List built-in provider presets", nil},
	{"profiles", "List saved profiles", nil},
	{"provider", "Manage one provider", []string{"add", "set", "rm", "test"}},
	{"providers", "List configured providers", []string{"--json"}},
	{"quota", "Check subscription allowances and balances", []string{"wait", "history"}},
	{"rename", "Rename a saved profile", nil},
	{"restore", "Restore from a backup file", nil},
	{"rm", "Remove a saved profile", nil},
	{"s3", "Configure S3 sync", nil},
	{"save", "Save current agent models as a profile", nil},
	{"search", "Manage web search APIs", []string{"add", "rm"}},
	{"serve", "Run the local gateway in the foreground", nil},
	{"sessions", "Inspect and search agent session history", []string{"read", "search", "show"}},
	{"settings", "Read or change owl settings", []string{"list", "get", "set", "reset"}},
	{"status", "Show which owl serves the gateway", nil},
	{"statusline", "Print one-line status for Claude Code", nil},
	{"sync", "Refresh the model catalog", nil},
	{"tool", "Invoke an MCP tool through the running owl", nil},
	{"tools", "List MCP tools exposed by owl", nil},
	{"tray", "Start in the menu bar only", nil},
	{"tui", "Open owl in the terminal", nil},
	{"uninstall", "Uninstall owl", nil},
	{"update", "Check for or install updates", []string{"check", "mirror", "channel", "auto"}},
	{"usage", "Show token usage and estimated costs", []string{"today", "7d", "30d", "all", "--json", "--csv"}},
	{"use", "Apply a saved profile", nil},
	{"version", "Show owl version", nil},
	{"visible", "Configure which models an agent sees", nil},
	{"web", "Serve owl's UI in a browser", nil},
	{"webdav", "Configure WebDAV sync", nil},
}

func completionCmd(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("expected one shell name (bash, zsh or fish)\n\n%s", strings.TrimRight(completionUsage, "\n"))
	}
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "bash":
		fmt.Print(bashCompletion())
		return nil
	case "zsh":
		fmt.Print(zshCompletion())
		return nil
	case "fish":
		fmt.Print(fishCompletion())
		return nil
	default:
		return fmt.Errorf("unsupported shell %q: choose bash, zsh or fish\n\n%s", args[0], strings.TrimRight(completionUsage, "\n"))
	}
}

func bashCompletion() string {
	var top []string
	var cases strings.Builder
	for _, c := range completionCommands {
		top = append(top, c.name)
		if len(c.subs) > 0 {
			fmt.Fprintf(&cases, "      %s)\n        COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") )\n        return 0\n        ;;\n", c.name, strings.Join(c.subs, " "))
		}
	}
	return fmt.Sprintf(`# bash completion for owl
_owl_completions() {
  local cur prev cmd
  COMPREPLY=()
  cur="${COMP_WORDS[COMP_CWORD]}"
  prev="${COMP_WORDS[COMP_CWORD-1]}"

  if [[ ${COMP_CWORD} -eq 1 ]]; then
    COMPREPLY=( $(compgen -W "%s" -- "$cur") )
    return 0
  fi

  cmd="${COMP_WORDS[1]}"
  if [[ ${COMP_CWORD} -eq 2 ]]; then
    case "$cmd" in
%s      help)
        COMPREPLY=( $(compgen -W "%s" -- "$cur") )
        return 0
        ;;
    esac
  fi

  if [[ "$cur" == -* ]]; then
    COMPREPLY=( $(compgen -W "--help --json" -- "$cur") )
    return 0
  fi
}
complete -F _owl_completions owl
`, strings.Join(top, " "), cases.String(), strings.Join(top, " "))
}

func zshCompletion() string {
	var topLines strings.Builder
	var subCases strings.Builder
	for _, c := range completionCommands {
		fmt.Fprintf(&topLines, "    '%s:%s'\n", c.name, strings.ReplaceAll(c.desc, "'", `'\''`))
		if len(c.subs) > 0 {
			fmt.Fprintf(&subCases, "        %s)\n          local -a subs=(%s)\n          _describe 'subcommand' subs\n          ;;\n", c.name, strings.Join(c.subs, " "))
		}
	}
	return fmt.Sprintf(`#compdef owl

_owl() {
  local -a commands
  commands=(
%s  )

  _arguments -C \
    '1:command:->cmd' \
    '*::arg:->args'

  case $state in
    cmd)
      _describe 'command' commands
      ;;
    args)
      case $words[1] in
%s        help)
          _describe 'command' commands
          ;;
      esac
      ;;
  esac
}

if [ "$funcstack[1]" = "_owl" ]; then
  _owl "$@"
else
  compdef _owl owl
fi
`, topLines.String(), subCases.String())
}

func fishCompletion() string {
	var b strings.Builder
	b.WriteString("# fish completion for owl\n")
	b.WriteString("complete -c owl -f\n")
	for _, c := range completionCommands {
		desc := strings.ReplaceAll(c.desc, "'", `\'`)
		fmt.Fprintf(&b, "complete -c owl -n '__fish_use_subcommand' -a '%s' -d '%s'\n", c.name, desc)
		for _, sub := range c.subs {
			fmt.Fprintf(&b, "complete -c owl -n '__fish_seen_subcommand_from %s' -a '%s'\n", c.name, sub)
		}
	}
	return b.String()
}
