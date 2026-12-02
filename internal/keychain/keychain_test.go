//go:build !windows

package keychain

// What `security -i` accepts on its one line, and what a temp keychain
// gives back. No test reaches the user's own keychain: every command
// names a keychain created in a temp folder, and deletes it.

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// securityPath is the real program: testenv puts a stand-in named
// `security` first on PATH, and these tests need the one that makes
// keychains while naming a temp one.
const securityPath = "/usr/bin/security"

func TestLineChoosesTheForm(t *testing.T) {
	prefix := `add-generic-password -U -s "S" -a "a"`
	max := LineMax - len(prefix) - len(` -w ""`)
	// a plain secret whose hex doesn't fit goes quoted, and the line is
	// full at the last byte that fits
	line, err := AddLine("S", "a", bytes.Repeat([]byte("a"), max))
	if err != nil || len(line) != LineMax {
		t.Fatalf("quoted at the line's last byte: %d bytes, %v", len(line), err)
	}
	if !strings.Contains(line, ` -w "`) || strings.Contains(line, " -X ") {
		t.Fatalf("the quoted form wasn't used: %q", line)
	}
	if _, err := AddLine("S", "a", bytes.Repeat([]byte("a"), max+1)); !errors.Is(err, ErrTooBig) {
		t.Fatalf("one byte past the line: %v, want %v", err, ErrTooBig)
	}
	// a secret with a line break or NUL can't be quoted: its hex form is
	// the only one, and past the line it is refused
	for _, c := range []byte{'\n', '\r', 0} {
		if line, err := AddLine("S", "a", append([]byte("abc"), c)); err != nil || !strings.Contains(line, " -X ") {
			t.Fatalf("%q: %v, %v; want the hex form", c, line, err)
		}
		secret := append(bytes.Repeat([]byte("a"), max), c)
		if _, err := AddLine("S", "a", append(secret, 1)); !errors.Is(err, ErrTooBig) {
			t.Fatalf("%q past the line: %v, want %v", c, err, ErrTooBig)
		}
	}
	// an empty secret keeps the empty hex argument its reader knows
	line, err = AddLine("S", "a", nil)
	if err != nil || !strings.HasSuffix(line, " -X ''") {
		t.Fatalf("an empty secret: %q %v", line, err)
	}
}

func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"Claude Code-credentials": `"Claude Code-credentials"`,
		`a"b`:                     `"a\"b"`,
		`a\b`:                     `"a\\b"`,
		`a'b`:                     `"a'b"`,
		"":                        `""`,
	} {
		if got, err := Quote(in); err != nil || got != want {
			t.Errorf("quote %q: %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := Quote("a\nb"); !errors.Is(err, ErrName) {
		t.Errorf("a line break: %v, want %v", err, ErrName)
	}
}

func TestInternetLinePrefersQuotedSecret(t *testing.T) {
	line, err := InternetLine("http://127.0.0.1:7654/v1", "Bearer", []byte("owl-zed"), []string{"/Applications/Zed.app", "/usr/bin/security"})
	if err != nil {
		t.Fatal(err)
	}
	want := `add-internet-password -U -T "/Applications/Zed.app" -T "/usr/bin/security" -s "http://127.0.0.1:7654/v1" -a "Bearer" -w "owl-zed"`
	if line != want {
		t.Fatalf("internet line %q, want %q", line, want)
	}
	// the trusted paths are quoted like any other name, and one with a
	// line break is refused
	if _, err := InternetLine("S", "a", []byte("k"), []string{"a\nb"}); !errors.Is(err, ErrName) {
		t.Fatalf("a trusted path with a newline: %v, want %v", err, ErrName)
	}
	// a secret it can't quote falls back to hex
	line, err = InternetLine("S", "a", []byte("a\nb"), []string{"/bin/sh"})
	if err != nil || !strings.Contains(line, " -X ") {
		t.Fatalf("a secret with a newline: %q %v", line, err)
	}
}

// tempKeychain makes a keychain in a temp folder and returns its path.
// Every security run in these tests names it, so the user's login
// keychain is never written.
func tempKeychain(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS security")
	}
	path := filepath.Join(t.TempDir(), "t.keychain")
	if out, err := exec.Command(securityPath, "create-keychain", "-p", "x", path).CombinedOutput(); err != nil {
		t.Skipf("no temp keychain here: %v: %s", err, out)
	}
	t.Cleanup(func() {
		exec.Command(securityPath, "delete-keychain", path).Run()
	})
	if out, err := exec.Command(securityPath, "unlock-keychain", "-p", "x", path).CombinedOutput(); err != nil {
		t.Fatalf("unlocking the temp keychain: %v: %s", err, out)
	}
	return path
}

// withKeychain appends the keychain as security's positional argument,
// which is how a test keeps the item out of the default keychain.
func withKeychain(line, path string) string {
	q, err := Quote(path)
	if err != nil {
		panic(err)
	}
	return line + " " + q
}

// TestTempKeychainRoundTrips writes through the line AddLine and
// InternetLine build, with only the keychain appended, and reads every
// byte back.
func TestTempKeychainRoundTrips(t *testing.T) {
	path := tempKeychain(t)
	run := func(line string) {
		t.Helper()
		cmd := exec.Command(securityPath, "-i")
		cmd.Stdin = strings.NewReader(withKeychain(line, path) + "\n")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("security -i: %v: %s\nline: %s", err, out, line)
		}
	}
	read := func(cmd string, args ...string) []byte {
		t.Helper()
		out, err := exec.Command(cmd, append(args, path)...).Output()
		if err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
		out = bytes.TrimSuffix(out, []byte("\n"))
		// `security -w` prints a password with a byte it can't print as
		// hex, which callers decode the same way (keychainText, provider).
		if b, err := hex.DecodeString(string(out)); err == nil {
			return b
		}
		return out
	}

	// hex: every byte, including a line break and NUL
	hexSecret := []byte("pre\nline\x00post")
	line, err := AddLine("Svc Hex", "acct", hexSecret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, " -X ") {
		t.Fatalf("a secret with NUL isn't hex: %q", line)
	}
	run(line)
	if got := read(securityPath, "find-generic-password", "-s", "Svc Hex", "-a", "acct", "-w"); !bytes.Equal(got, hexSecret) {
		t.Fatalf("hex bytes %q, want %q", got, hexSecret)
	}

	// quoted: a long plain secret, with the characters a quote escapes
	quotedSecret := []byte(`a"b\c$d` + "`e!f g" + strings.Repeat("x", 3900))
	line, err = AddLine("Svc Quoted", "acct", quotedSecret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, ` -w "`) {
		t.Fatalf("a long plain secret isn't quoted: %q", line)
	}
	if len(line) > LineMax {
		t.Fatalf("the line is %d bytes, past %d", len(line), LineMax)
	}
	run(line)
	if got := read(securityPath, "find-generic-password", "-s", "Svc Quoted", "-a", "acct", "-w"); !bytes.Equal(got, quotedSecret) {
		t.Fatalf("quoted bytes differ: got %d, want %d", len(got), len(quotedSecret))
	}

	// internet: Zed's item, -T trusted paths and a quoted secret
	line, err = InternetLine("http://127.0.0.1:7654/v1", "Bearer", []byte("owl-zed"), []string{"/usr/bin/security", "/usr/bin/security"})
	if err != nil {
		t.Fatal(err)
	}
	run(line)
	if got := read(securityPath, "find-internet-password", "-s", "http://127.0.0.1:7654/v1", "-a", "Bearer", "-w"); string(got) != "owl-zed" {
		t.Fatalf("internet password %q, want owl-zed", got)
	}
}

// TestQuotedCapacityOnAKeychain finds the longest plain secret AddLine
// takes, and writes one that long (with the keychain appended) to a temp
// keychain and reads it back.
func TestQuotedCapacityOnAKeychain(t *testing.T) {
	path := tempKeychain(t)
	const service, account = "Codex Auth", "cli|0123456789abcdef"
	qs, err := Quote(service)
	if err != nil {
		t.Fatal(err)
	}
	qa, err := Quote(account)
	if err != nil {
		t.Fatal(err)
	}
	base := "add-generic-password -U -s " + qs + " -a " + qa
	maxProd := LineMax - len(base) - len(` -w ""`)
	suffix := len(withKeychain("", path))
	secret := bytes.Repeat([]byte("z"), maxProd-suffix)
	line, err := AddLine(service, account, secret)
	if err != nil {
		t.Fatalf("the longest quoted secret: %v", err)
	}
	if len(withKeychain(line, path)) > LineMax {
		t.Fatalf("the line with the keychain is %d bytes, past %d", len(withKeychain(line, path)), LineMax)
	}
	cmd := exec.Command(securityPath, "-i")
	cmd.Stdin = strings.NewReader(withKeychain(line, path) + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("security -i at %d bytes: %v: %s", len(secret), err, out)
	}
	out, err := exec.Command(securityPath, "find-generic-password", "-s", service, "-a", account, "-w", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := bytes.TrimSuffix(out, []byte("\n")); !bytes.Equal(got, secret) {
		t.Fatalf("capacity secret: got %d bytes, want %d", len(got), len(secret))
	}
}

// TestClassify: the exit codes provider's callers read.
func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		code int
		want error
	}{{44, ErrMissing}, {51, ErrDenied}, {128, ErrDenied}, {1, ErrUnread}} {
		err := classify(context.Background(), &exec.ExitError{ProcessState: fakeState(t, tc.code)})
		if !errors.Is(err, tc.want) {
			t.Errorf("exit %d: %v, want %v", tc.code, err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := classify(ctx, errors.New("killed")); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("a cancelled run: %v, want %v", err, ErrNoAnswer)
	}
	_, err := AddLine("a\nb", "c", nil)
	if !errors.Is(err, ErrName) {
		t.Errorf("a name with a newline: %v, want %v", err, ErrName)
	}
}

// fakeState is a process state that exited with code, for classify.
func fakeState(t *testing.T, code int) *os.ProcessState {
	t.Helper()
	// a real child is the portable way to get a ProcessState with a code
	cmd := exec.Command("sh", "-c", fmt.Sprintf("exit %d", code))
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("exit %d: %v", code, err)
	}
	return exit.ProcessState
}
