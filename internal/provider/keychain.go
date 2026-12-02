package provider

// macOS' keychain as provider reads, writes and removes an item in it.
// internal/keychain runs `security`; another local user's `ps` shows
// every process's arguments (measured on macOS 27.2), so a secret never
// goes on a command line, and a write gives `security -i` its command on
// stdin.
//
// What is provider's own stays here: a read's hex-decoded output, the
// denial test its backoffs go by, and each call site's handling. Tests
// drive the package through a fake `security` on PATH.

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os/exec"
	"time"

	kc "github.com/istoo/owl/internal/keychain"
)

var (
	// errKeychainMissing: the item isn't there (exit 44). It is
	// fs.ErrNotExist, which the Codex store and its callers already read
	// as "no item".
	errKeychainMissing = kc.ErrMissing
	// errKeychainDenied: the prompt was answered no or cancelled.
	errKeychainDenied = kc.ErrDenied
	// errKeychainNoAnswer: the read got no answer in its time.
	errKeychainNoAnswer = kc.ErrNoAnswer
	// errKeychainUnread: any other failure.
	errKeychainUnread = kc.ErrUnread
	// errKeychainTooBig: the sign-in doesn't fit the one line `security
	// -i` reads, and owl doesn't put it in the process arguments.
	errKeychainTooBig = kc.ErrTooBig
	// errKeychainName: a service or account to write has a line break.
	errKeychainName = kc.ErrName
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

// keychainLineMax is the longest line `security -i` reads.
const keychainLineMax = kc.LineMax

// keychainFind runs `security find-generic-password` for an item.
func keychainFind(ctx context.Context, service, account string, secret bool) ([]byte, error) {
	return kc.Find(ctx, service, account, secret)
}

// keychainPut adds or replaces a generic password without putting the
// secret in the process arguments.
func keychainPut(ctx context.Context, service, account string, secret []byte) error {
	return kc.Put(ctx, service, account, secret)
}

// keychainDelete removes an item; errKeychainMissing for one that isn't
// there.
func keychainDelete(ctx context.Context, service, account string) error {
	return kc.Delete(ctx, service, account)
}

// keychainQuote puts a service or account on `security -i`'s line.
func keychainQuote(s string) (string, error) {
	return kc.Quote(s)
}

// keychainAddLine is the one command `security -i` is given for a
// generic password.
func keychainAddLine(service, account string, secret []byte) (string, error) {
	return kc.AddLine(service, account, secret)
}

// keychainDenied says whether a failed `security find-generic-password`
// could have been a dialog the user answered no to: 44 is the item not
// being there, which asks nobody.
func keychainDenied(err error) bool {
	var xe *exec.ExitError
	return errors.As(err, &xe) && xe.ExitCode() != 44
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
	return kc.Mdat(out)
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
