//go:build !windows

package provider

// The one keychain implementation: a write never puts the secret in the
// process arguments, and a read classifies what `security` answered. The
// program is a fake on PATH; no test runs the real one.

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// fakeKeychainRuns puts a fake `security` first on PATH. Its script is
// body, with @ARGV@ and @STDIN@ replaced by files it can log to.
func fakeKeychainRuns(t *testing.T, body string) (argv, stdin string) {
	t.Helper()
	bin := t.TempDir()
	argv = filepath.Join(bin, "argv.log")
	stdin = filepath.Join(bin, "stdin.log")
	script := "#!/bin/sh\n" + strings.NewReplacer("@ARGV@", argv, "@STDIN@", stdin).Replace(body)
	testenv.Program(t, filepath.Join(bin, "security"), script)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argv, stdin
}

// TestKeychainWriteKeepsSecretOutOfArgv is P60: another local user's ps
// sees argv, so a write carries only -i; the command, names and hex
// secret go on stdin.
func TestKeychainWriteKeepsSecretOutOfArgv(t *testing.T) {
	argv, stdin := fakeKeychainRuns(t, `printf '%s\n' "$*" >> '@ARGV@'
cat > '@STDIN@'
`)
	secret := []byte("{\"accessToken\":\"sk-secret\",\n\"q\":\"a\\\"b\\\\c\"}")
	if err := keychainPut(context.Background(), `Claude "Code" \ credentials`, "tester", secret); err != nil {
		t.Fatal(err)
	}
	gotArgv, _ := os.ReadFile(argv)
	if strings.TrimSpace(string(gotArgv)) != "-i" {
		t.Fatalf("security ran with %q, want only -i", gotArgv)
	}
	gotStdin, _ := os.ReadFile(stdin)
	want := `add-generic-password -U -s "Claude \"Code\" \\ credentials" -a "tester" -X ` + hex.EncodeToString(secret)
	if strings.TrimSpace(string(gotStdin)) != want {
		t.Fatalf("stdin command %q, want %q", gotStdin, want)
	}
	if strings.Contains(string(gotArgv), "sk-secret") || strings.Contains(string(gotArgv), hex.EncodeToString(secret)) {
		t.Fatalf("the secret reached the process arguments: %q", gotArgv)
	}
}

// TestKeychainWriteCarriesTheWholeSecret: the old stdin prompt stores at
// most 128 bytes and exits 0 (measured on macOS 27.2), so a credential it
// was given was cut silently. The -i line carries all of it.
func TestKeychainWriteCarriesTheWholeSecret(t *testing.T) {
	argv, stdin := fakeKeychainRuns(t, `printf '%s\n' "$*" >> '@ARGV@'
case "$1" in
add-generic-password)
	# the prompt -w as the last option puts up: 128 bytes at most
	IFS= read -r pw
	IFS= read -r _pw
	printf '%.128s' "$pw" > '@STDIN@.cut' ;;
-i)
	read line
	printf '%s' "$line" > '@STDIN@' ;;
esac
`)
	secret := []byte(`{"accessToken":"` + strings.Repeat("a", 1000) + `"}`)
	if err := keychainPut(context.Background(), "Claude Code-credentials", "tester", secret); err != nil {
		t.Fatal(err)
	}
	line, _ := os.ReadFile(stdin)
	if !strings.Contains(string(line), "-X "+hex.EncodeToString(secret)) {
		t.Fatalf("the whole secret is not on the -i line (%d bytes read)", len(line))
	}
	if _, err := os.Stat(stdin + ".cut"); err == nil {
		t.Fatal("the 128-byte password prompt was used")
	}
	if got, _ := os.ReadFile(argv); strings.TrimSpace(string(got)) != "-i" {
		t.Fatalf("security ran with %q", got)
	}
}

func TestKeychainWriteTooLongIsRefusedAndNotArgv(t *testing.T) {
	argv, stdin := fakeKeychainRuns(t, `printf '%s\n' "$*" >> '@ARGV@'
cat > '@STDIN@'
`)
	secret := []byte(strings.Repeat("a", keychainLineMax))
	err := keychainPut(context.Background(), "S", "a", secret)
	if !errors.Is(err, errKeychainTooBig) {
		t.Fatalf("a sign-in past one line: %v, want %v", err, errKeychainTooBig)
	}
	if strings.Contains(err.Error(), "aaaa") || strings.Contains(err.Error(), hex.EncodeToString(secret)) {
		t.Fatalf("the error names the secret: %v", err)
	}
	if b, _ := os.ReadFile(argv); len(b) > 0 {
		t.Fatalf("security ran with %q, want not at all", b)
	}
	if b, _ := os.ReadFile(stdin); len(b) > 0 {
		t.Fatalf("stdin got %q", b)
	}
}

func TestKeychainWriteFailureDoesNotFallBackToArgv(t *testing.T) {
	argv, _ := fakeKeychainRuns(t, `printf '%s\n' "$*" >> '@ARGV@'
exit 51
`)
	err := keychainPut(context.Background(), "S", "a", []byte("sk-secret"))
	if !errors.Is(err, errKeychainDenied) {
		t.Fatalf("a refused write: %v, want %v", err, errKeychainDenied)
	}
	got, _ := os.ReadFile(argv)
	if strings.TrimSpace(string(got)) != "-i" {
		t.Fatalf("security ran with %q, want one -i and no argv fallback", got)
	}
}

func TestKeychainQuote(t *testing.T) {
	for in, want := range map[string]string{
		"Claude Code-credentials": `"Claude Code-credentials"`,
		`a"b`:                     `"a\"b"`,
		`a\b`:                     `"a\\b"`,
		`a'b`:                     `"a'b"`,
		"":                        `""`,
	} {
		if got, err := keychainQuote(in); err != nil || got != want {
			t.Errorf("quote %q: %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := keychainQuote("a\nb"); !errors.Is(err, errKeychainName) {
		t.Errorf("a line break: %v, want %v", err, errKeychainName)
	}
	line, err := keychainAddLine("S", "a", nil)
	if err != nil || !strings.HasSuffix(line, " -X ''") {
		t.Errorf("an empty secret: %q %v, want an empty -X argument", line, err)
	}
}

func TestKeychainFindClassifiesFailures(t *testing.T) {
	argv, _ := fakeKeychainRuns(t, `case "$FAKE_SECURITY" in
missing) exit 44 ;;
denied) exit 51 ;;
cancelled) exit 128 ;;
broken) exit 1 ;;
esac
printf '%s\n' "$*" >> '@ARGV@'
echo value
`)
	for mode, want := range map[string]error{
		"missing": errKeychainMissing, "denied": errKeychainDenied,
		"cancelled": errKeychainDenied, "broken": errKeychainUnread,
	} {
		t.Setenv("FAKE_SECURITY", mode)
		if _, err := keychainFind(context.Background(), "S", "a", true); !errors.Is(err, want) {
			t.Errorf("find, %s: %v, want %v", mode, err, want)
		}
	}
	t.Setenv("FAKE_SECURITY", "")
	if out, err := keychainFind(context.Background(), "S", "", true); err != nil || strings.TrimSpace(string(out)) != "value" {
		t.Fatalf("find by service alone: %q %v", out, err)
	}
	got, _ := os.ReadFile(argv)
	if strings.Contains(string(got), "-a") {
		t.Fatalf("an empty account still passed -a: %q", got)
	}
}

func TestKeychainDeleteClassifiesFailures(t *testing.T) {
	fakeKeychainRuns(t, `case "$FAKE_SECURITY" in
missing) exit 44 ;;
denied) exit 51 ;;
esac
exit 0
`)
	for mode, want := range map[string]error{
		"missing": errKeychainMissing, "denied": errKeychainDenied, "": nil,
	} {
		t.Setenv("FAKE_SECURITY", mode)
		if err := keychainDelete(context.Background(), "S", "a"); !errors.Is(err, want) && !(want == nil && err == nil) {
			t.Errorf("delete, %q: %v, want %v", mode, err, want)
		}
	}
}
