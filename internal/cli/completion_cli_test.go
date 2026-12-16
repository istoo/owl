package cli

import (
	"os/exec"
	"strings"
	"testing"
)

func TestCompletionCLI(t *testing.T) {
	// --help prints usage.
	out, err := captureStdout(t, func() error { return run([]string{"completion", "--help"}) })
	if err != nil || !strings.Contains(out, "bash|zsh|fish") {
		t.Fatalf("help: err=%v out=%q", err, out)
	}

	// bash completion includes key commands and passes bash -n syntax check.
	bashOut, err := captureStdout(t, func() error { return run([]string{"completion", "bash"}) })
	if err != nil {
		t.Fatalf("bash: %v", err)
	}
	for _, want := range []string{"_owl_completions", "complete -F _owl_completions owl", "memory", "completion", "gateway-key"} {
		if !strings.Contains(bashOut, want) {
			t.Errorf("bash completion missing %q", want)
		}
	}
	if bashBin, lookErr := exec.LookPath("bash"); lookErr == nil {
		cmd := exec.Command(bashBin, "-n")
		cmd.Stdin = strings.NewReader(bashOut)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bash -n rejected generated script: %v\n%s", err, b)
		}
	}

	// zsh completion.
	zshOut, err := captureStdout(t, func() error { return run([]string{"completion", "zsh"}) })
	if err != nil {
		t.Fatalf("zsh: %v", err)
	}
	for _, want := range []string{"#compdef owl", "_owl()", "'memory:", "'completion:"} {
		if !strings.Contains(zshOut, want) {
			t.Errorf("zsh completion missing %q", want)
		}
	}

	// fish completion.
	fishOut, err := captureStdout(t, func() error { return run([]string{"completion", "fish"}) })
	if err != nil {
		t.Fatalf("fish: %v", err)
	}
	for _, want := range []string{"complete -c owl -f", "-a 'memory'", "-a 'completion'", "__fish_seen_subcommand_from memory"} {
		if !strings.Contains(fishOut, want) {
			t.Errorf("fish completion missing %q", want)
		}
	}

	// Unsupported shell returns an error.
	if err := run([]string{"completion", "powershell"}); err == nil {
		t.Fatal("expected error for unsupported shell")
	}
	if err := run([]string{"completion"}); err == nil {
		t.Fatal("expected error when shell name is omitted")
	}
}
