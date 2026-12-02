// Package keychain is macOS' keychain as owl reads, writes and removes an
// item in it. One place runs `security`: another local user's `ps` shows
// every process's arguments (measured on macOS 27.2), so a secret never
// goes on a command line.
//
// A write runs `security -i`, whose command comes on stdin, so argv holds
// only "-i". The password goes as -X hex, which spells any byte out, or
// as a quoted -w when it has none of \r, \n or NUL: hex doubles its
// length, and `security -i` reads a line of at most 4094 bytes (measured
// on macOS 27.2: 4096 was split, and its tail parsed as another command).
// A secret that fits neither form is refused rather than put in argv.
package keychain

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
)

var (
	// ErrMissing: the item isn't there. `security` exits 44 for
	// errSecItemNotFound (-25300). It is fs.ErrNotExist, which callers
	// already read as "no item".
	ErrMissing = fs.ErrNotExist
	// ErrDenied: the prompt was answered no or cancelled
	// (errSecAuthFailed -25293, exit 51; errSecUserCanceled -128, exit
	// 128).
	ErrDenied = errors.New("macOS's keychain prompt was denied or cancelled")
	// ErrNoAnswer: the read got no answer in the time it was given.
	ErrNoAnswer = errors.New("macOS's keychain prompt got no answer in time")
	// ErrUnread: any other failure: the keychain locked, `security` not
	// there, a command it didn't know.
	ErrUnread = errors.New("the keychain didn't give it to owl")
	// ErrTooBig: the item doesn't fit the one line `security -i` reads,
	// and owl doesn't put it in the process arguments.
	ErrTooBig = errors.New("the sign-in is longer than one security -i line, and owl doesn't put it in the process arguments")
	// ErrName: a service, account or trusted application to write has a
	// line break, which a one-line command can't carry.
	ErrName = errors.New("a keychain name has a line break")
)

// LineMax is the longest line `security -i` reads: 4094, with a 4096-byte
// buffer leaving room for the newline. Measured on macOS 27.2; a
// 4096-byte line was split and its tail parsed as another command.
const LineMax = 4094

// exitError carries what a failed `security` was (the class callers test
// with errors.Is) and the raw failure, so a caller can still read the
// exit status.
type exitError struct {
	class error
	raw   error
}

func (e *exitError) Error() string   { return e.class.Error() }
func (e *exitError) Unwrap() []error { return []error{e.class, e.raw} }

// Find runs `security find-generic-password` for an item and returns its
// output as written. secret asks for the password (-w); a read of
// attributes leaves it off, which macOS answers without asking the user.
// ctx bounds the run; nil means no deadline, as a read the user may be
// answering has. account "" reads by service alone. Out goes back on a
// failure too: a caller may read what the run printed.
func Find(ctx context.Context, service, account string, secret bool) ([]byte, error) {
	args := []string{"find-generic-password", "-s", service}
	if account != "" {
		args = append(args, "-a", account)
	}
	if secret {
		args = append(args, "-w")
	}
	cmd := exec.Command("security", args...)
	if ctx != nil {
		cmd = exec.CommandContext(ctx, "security", args...)
	}
	out, err := cmd.Output()
	if err != nil {
		return out, classify(ctx, err)
	}
	return out, nil
}

// Put adds or replaces a generic password without putting the secret in
// the process arguments. A failure is an error: the argv form (another
// local user's `ps` could read it) is never tried.
func Put(ctx context.Context, service, account string, secret []byte) error {
	line, err := AddLine(service, account, secret)
	if err != nil {
		return err
	}
	return run(ctx, line)
}

// AddLine is the one command `security -i` is given for a generic
// password: the item's service and account quoted for its line parser,
// and the password as hex when that fits, else quoted when it can be.
func AddLine(service, account string, secret []byte) (string, error) {
	var b strings.Builder
	b.WriteString("add-generic-password -U -s ")
	s, err := Quote(service)
	if err != nil {
		return "", err
	}
	b.WriteString(s)
	if account != "" {
		a, err := Quote(account)
		if err != nil {
			return "", err
		}
		b.WriteString(" -a ")
		b.WriteString(a)
	}
	return password(b.String(), secret, false)
}

// PutInternet adds or replaces an internet password, as Zed's own
// credential store holds one. Each path in trusted goes as -T, so that
// those applications may read the item without a prompt. A failure is an
// error that carries what `security` printed, never the secret.
func PutInternet(ctx context.Context, service, account string, secret []byte, trusted []string) error {
	line, err := InternetLine(service, account, secret, trusted)
	if err != nil {
		return err
	}
	cmd := exec.Command("security", "-i")
	if ctx != nil {
		cmd = exec.CommandContext(ctx, "security", "-i")
	}
	cmd.Stdin = strings.NewReader(line + "\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("security: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// InternetLine is the one command `security -i` is given for an internet
// password: each trusted application, the server as its service, and the
// account. The password prefers a quoted -w, which carries a longer
// secret than hex, and falls back to -X hex when it can't be quoted.
func InternetLine(service, account string, secret []byte, trusted []string) (string, error) {
	var b strings.Builder
	b.WriteString("add-internet-password -U")
	for _, t := range trusted {
		q, err := Quote(t)
		if err != nil {
			return "", err
		}
		b.WriteString(" -T ")
		b.WriteString(q)
	}
	s, err := Quote(service)
	if err != nil {
		return "", err
	}
	b.WriteString(" -s ")
	b.WriteString(s)
	if account != "" {
		a, err := Quote(account)
		if err != nil {
			return "", err
		}
		b.WriteString(" -a ")
		b.WriteString(a)
	}
	return password(b.String(), secret, true)
}

// password finishes a `security -i` line with the secret. preferQuoted
// asks for the quoted -w first, which carries a longer secret than hex;
// otherwise hex goes first, which spells every byte out, and the quoted
// form is used only when hex doesn't fit the line.
func password(prefix string, secret []byte, preferQuoted bool) (string, error) {
	hexLine := prefix + " -X " + hexArg(secret)
	quoted, quotable := quotedArg(prefix, secret)
	if preferQuoted && quotable && len(quoted) <= LineMax {
		return quoted, nil
	}
	if len(hexLine) <= LineMax {
		return hexLine, nil
	}
	if quotable && len(quoted) <= LineMax {
		return quoted, nil
	}
	return "", ErrTooBig
}

// quotedArg puts the secret on the line as a quoted -w. A secret with
// \r, \n or NUL can't be spelled on one line, so it has no quoted form.
func quotedArg(prefix string, secret []byte) (string, bool) {
	if bytes.ContainsAny(secret, "\x00\r\n") {
		return "", false
	}
	q, err := Quote(string(secret))
	if err != nil {
		return "", false
	}
	return prefix + " -w " + q, true
}

func hexArg(secret []byte) string {
	if len(secret) == 0 {
		// an empty hex argument, which -X otherwise reads as missing
		return "''"
	}
	return hex.EncodeToString(secret)
}

// Quote puts a service, account or trusted application on `security -i`'s
// line: double-quoted, with a backslash before a quote or backslash,
// which its parser reads as the character itself (measured on macOS
// 27.2: \" is a quote, \\ a backslash, and a newline can't be spelled on
// one line).
func Quote(s string) (string, error) {
	if strings.ContainsAny(s, "\n\r") {
		return "", ErrName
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

// Delete removes an item; ErrMissing for one that isn't there.
func Delete(ctx context.Context, service, account string) error {
	args := []string{"delete-generic-password", "-s", service, "-a", account}
	cmd := exec.Command("security", args...)
	if ctx != nil {
		cmd = exec.CommandContext(ctx, "security", args...)
	}
	if err := cmd.Run(); err != nil {
		return classify(ctx, err)
	}
	return nil
}

// Mdat is the "mdat" attribute of `security`'s listing of an item.
func Mdat(out []byte) (string, error) {
	for line := range bytes.Lines(out) {
		if _, v, ok := bytes.Cut(line, []byte(`"mdat"<timedate>=`)); ok {
			if v = bytes.TrimSpace(v); len(v) > 0 {
				return string(v), nil
			}
		}
	}
	return "", errors.New("the keychain item has no modification date")
}

// run gives one command line to `security -i`; argv holds only "-i".
func run(ctx context.Context, line string) error {
	cmd := exec.Command("security", "-i")
	if ctx != nil {
		cmd = exec.CommandContext(ctx, "security", "-i")
	}
	cmd.Stdin = strings.NewReader(line + "\n")
	if err := cmd.Run(); err != nil {
		return classify(ctx, err)
	}
	return nil
}

// classify says what a failed `security` run was: no item, the prompt
// refused, no answer in time, or something else. The raw failure stays
// underneath (exitError), so a caller can read its status.
func classify(ctx context.Context, err error) error {
	var exit *exec.ExitError
	switch {
	case itemMissing(err):
		return ErrMissing
	case ctx != nil && ctx.Err() != nil:
		return &exitError{class: ErrNoAnswer, raw: err}
	case errors.As(err, &exit) && (exit.ExitCode() == 51 || exit.ExitCode() == 128):
		return &exitError{class: ErrDenied, raw: err}
	}
	return &exitError{class: ErrUnread, raw: err}
}

// itemMissing: `security` exits 44 for errSecItemNotFound (-25300; it
// exits with the status' low byte).
func itemMissing(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 44
}
