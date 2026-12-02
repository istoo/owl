package provider

// macOS' keychain, as provider reads, writes and removes an item in it.
// One place runs `security`: another local user's `ps` shows every
// process's arguments (measured on macOS 27.2), so a secret never goes on
// a command line. A write runs `security -i`, whose command comes on
// stdin, with the password as -X hex: a quote or a line break in it needs
// no spelling out, and argv holds only "-i".
//
// `security -i` reads a line of at most 4094 bytes (measured on macOS
// 27.2: 4096 was split, and its tail parsed as another command), so it
// carries a sign-in of about 2 KB. A longer one is refused rather than
// put in argv.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os/exec"
	"strings"
	"time"

	"github.com/istoo/owl/internal/proc"
)

var (
	// errKeychainMissing: the item isn't there. `security` exits 44 for
	// errSecItemNotFound (-25300). It is fs.ErrNotExist, which the Codex
	// store and its callers already read as "no item".
	errKeychainMissing = fs.ErrNotExist
	// errKeychainDenied: the prompt was answered no or cancelled
	// (errSecAuthFailed -25293, exit 51; errSecUserCanceled -128, exit
	// 128).
	errKeychainDenied = errors.New("macOS's keychain prompt was denied or cancelled")
	// errKeychainNoAnswer: the read got no answer in the time it was
	// given.
	errKeychainNoAnswer = errors.New("macOS's keychain prompt got no answer in time")
	// errKeychainUnread: any other failure: the keychain locked, `security`
	// not there, a command it didn't know.
	errKeychainUnread = errors.New("the keychain didn't give it to owl")
	// errKeychainTooBig: the sign-in doesn't fit the one line `security -i`
	// reads, and owl doesn't put it in the process arguments.
	errKeychainTooBig = errors.New("the sign-in is longer than one security -i line, and owl doesn't put it in the process arguments")
	// errKeychainName: a service or account to write has a line break,
	// which a one-line command can't carry.
	errKeychainName = errors.New("a keychain service or account has a line break")
)

// errKeychainRefused is the name the Codex reader knows a denial by
// (codexKeychainUnread tests for it).
var errKeychainRefused = errKeychainDenied

// keychainWait bounds a `security` run that puts up no prompt: a Stat, a
// write, a removal.
var keychainWait = 10 * time.Second

// keychainAsk bounds reading the secret, which may put macOS' prompts in
// front of the user, one after the other: the login keychain's password,
// then whether `security` may have the item. The user reads and types in
// that time; under 10s an Allow that took 11–16s failed (#2367,
// Dony2050). Nobody waits on it all that time (findCodexKeychain).
var keychainAsk = 2 * time.Minute

// keychainLineMax is the longest line `security -i` read: 4094, with a
// 4096-byte buffer leaving room for the newline. Measured on macOS 27.2;
// a 4096-byte line was split and its tail parsed as another command.
const keychainLineMax = 4094

// keychainExit carries what a failed `security` was (the class callers
// test with errors.Is) and the raw failure, so keychainDenied can still
// read the exit status.
type keychainExit struct {
	class error
	raw   error
}

func (e *keychainExit) Error() string   { return e.class.Error() }
func (e *keychainExit) Unwrap() []error { return []error{e.class, e.raw} }

// keychainFind runs `security find-generic-password` for an item and
// returns its output as written. secret asks for the password (-w); a
// read of attributes leaves it off, which macOS answers without asking
// the user. ctx bounds the run; nil means no deadline, as a read the user
// may be answering has. account "" reads by service alone.
func keychainFind(ctx context.Context, service, account string, secret bool) ([]byte, error) {
	args := []string{"find-generic-password", "-s", service}
	if account != "" {
		args = append(args, "-a", account)
	}
	if secret {
		args = append(args, "-w")
	}
	cmd := proc.Command("security", args...)
	if ctx != nil {
		cmd = proc.CommandContext(ctx, "security", args...)
	}
	out, err := cmd.Output()
	if err != nil {
		// out goes back too: copilotCLISecret reads what a failed run
		// printed, as it did before there was one keychain reader
		return out, keychainError(ctx, err)
	}
	return out, nil
}

// keychainPut adds or replaces a generic password without putting the
// secret in the process arguments. `security -i` reads the command from
// stdin, and -X takes the password as hex, so neither a quote nor a line
// break in it needs spelling out. A failure is an error: the argv form
// (another local user's `ps` could read it) is never tried.
func keychainPut(ctx context.Context, service, account string, secret []byte) error {
	line, err := keychainAddLine(service, account, secret)
	if err != nil {
		return err
	}
	cmd := proc.Command("security", "-i")
	if ctx != nil {
		cmd = proc.CommandContext(ctx, "security", "-i")
	}
	cmd.Stdin = strings.NewReader(line + "\n")
	if err := cmd.Run(); err != nil {
		return keychainError(ctx, err)
	}
	return nil
}

// keychainAddLine is the one command `security -i` is given: the item's
// service and account quoted for its line parser, and the password as
// hex.
func keychainAddLine(service, account string, secret []byte) (string, error) {
	var b strings.Builder
	b.WriteString("add-generic-password -U -s ")
	s, err := keychainQuote(service)
	if err != nil {
		return "", err
	}
	b.WriteString(s)
	if account != "" {
		a, err := keychainQuote(account)
		if err != nil {
			return "", err
		}
		b.WriteString(" -a ")
		b.WriteString(a)
	}
	b.WriteString(" -X ")
	if len(secret) == 0 {
		// an empty hex argument, which -X otherwise reads as missing
		b.WriteString("''")
	} else {
		b.WriteString(hex.EncodeToString(secret))
	}
	line := b.String()
	if len(line) > keychainLineMax {
		return "", errKeychainTooBig
	}
	return line, nil
}

// keychainQuote puts a service or account on `security -i`'s line:
// double-quoted, with a backslash before a quote or backslash, which its
// parser reads as the character itself (measured on macOS 27.2: \" is a
// quote, \\ a backslash, and a newline can't be spelled on one line).
func keychainQuote(s string) (string, error) {
	if strings.ContainsAny(s, "\n\r") {
		return "", errKeychainName
	}
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	b.WriteByte('"')
	return b.String(), nil
}

// keychainDelete removes an item; errKeychainMissing for one that isn't
// there.
func keychainDelete(ctx context.Context, service, account string) error {
	args := []string{"delete-generic-password", "-s", service, "-a", account}
	cmd := proc.Command("security", args...)
	if ctx != nil {
		cmd = proc.CommandContext(ctx, "security", args...)
	}
	if err := cmd.Run(); err != nil {
		return keychainError(ctx, err)
	}
	return nil
}

// keychainDenied says whether a failed `security find-generic-password`
// could have been a dialog the user answered no to: 44 is the item not
// being there, which asks nobody.
func keychainDenied(err error) bool {
	var xe *exec.ExitError
	return errors.As(err, &xe) && xe.ExitCode() != 44
}

// keychainError says what a failed `security` run was: no item, the
// prompt refused, no answer in time, or something else. The raw failure
// stays underneath (keychainExit), so keychainDenied reads its status.
func keychainError(ctx context.Context, err error) error {
	var exit *exec.ExitError
	switch {
	case keychainItemMissing(err):
		return errKeychainMissing
	case ctx != nil && ctx.Err() != nil:
		return &keychainExit{class: errKeychainNoAnswer, raw: err}
	case errors.As(err, &exit) && (exit.ExitCode() == 51 || exit.ExitCode() == 128):
		return &keychainExit{class: errKeychainDenied, raw: err}
	}
	return &keychainExit{class: errKeychainUnread, raw: err}
}

// keychainItemMissing: `security` exits 44 for errSecItemNotFound
// (-25300; it exits with the status' low byte).
func keychainItemMissing(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 44
}

// keychainText undoes `security find-generic-password -w` printing a
// password with a character it can't print — a newline — as hex.
func keychainText(out []byte) ([]byte, bool) {
	if len(out) == 0 || len(out)%2 != 0 || out[0] == '{' {
		return out, false
	}
	b, err := hex.DecodeString(string(out))
	if err != nil || !json.Valid(b) {
		return out, false
	}
	return b, true
}

// keychainMdat is the "mdat" attribute of `security`'s listing of an item.
func keychainMdat(out []byte) (string, error) {
	for line := range bytes.Lines(out) {
		if _, v, ok := bytes.Cut(line, []byte(`"mdat"<timedate>=`)); ok {
			if v = bytes.TrimSpace(v); len(v) > 0 {
				return string(v), nil
			}
		}
	}
	return "", errors.New("the keychain item has no modification date")
}

// keychain is the system keychain as owl reaches an item in it. Find
// gives fs.ErrNotExist for no item; Remove, nil. Stat gives the item's
// modification date, or fs.ErrNotExist: it reads only attributes, which
// macOS gives without asking the user (only the secret is behind the
// item's access list), so a kept read is checked with it instead of read
// again. Tests put a fake in codexKeychain: no test reaches the user's own
// keychain.
type keychain interface {
	Find(service, account string) ([]byte, error)
	Stat(service, account string) (string, error)
	Put(service, account string, secret []byte) error
	Remove(service, account string) error
}

// securityKeychain is macOS' `security`, as readClaudeKeychainItem and
// writeClaudeCredential run it. Neither its output nor its arguments go
// into an error: both can hold the credential.
type securityKeychain struct{}

func (securityKeychain) Find(service, account string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keychainAsk)
	defer cancel()
	out, err := keychainFind(ctx, service, account, true)
	if err != nil {
		return nil, err
	}
	b, _ := keychainText(bytes.TrimSpace(out))
	return b, nil
}

// Stat reads the item without -w: its attributes, never its secret, so
// macOS doesn't ask. Its "mdat" line is the modification date, to the
// second.
func (securityKeychain) Stat(service, account string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keychainWait)
	defer cancel()
	out, err := keychainFind(ctx, service, account, false)
	if err != nil {
		return "", err
	}
	return keychainMdat(out)
}

func (securityKeychain) Put(service, account string, secret []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), keychainWait)
	defer cancel()
	if err := keychainPut(ctx, service, account, secret); err != nil {
		return errors.New("the keychain didn't take the sign-in")
	}
	return nil
}

func (securityKeychain) Remove(service, account string) error {
	ctx, cancel := context.WithTimeout(context.Background(), keychainWait)
	defer cancel()
	if err := keychainDelete(ctx, service, account); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("the keychain didn't remove the sign-in")
	}
	return nil
}
