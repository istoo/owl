// Package applog writes the desktop app's log to a file, as well as to
// stderr. The app opened from the Finder, the Dock, the Start menu or a
// desktop launcher has no terminal: what it logged went nowhere, so a user
// asked for owl's log had none to send (rayem1w on X, a Codex "hit a
// snag" through the gateway, 0.1.2330). Only the launch agent
// (`owl daemon install`, serve.log) and a `owl tui` that left the
// gateway running (serve.log in owl's cache) kept one.
//
// The file is app.log in appdir.Logs. It is the app's alone: the launch
// agent's serve.log, in the same folder on a Mac, is written by launchd for
// `owl serve`, a process of its own. At 5 MiB app.log becomes
// app.old.log, over the one before, so two files at most are kept.
//
// A panic or fatal error's trace goes to a file of its own beside the log,
// crash.log (0600, debug.SetCrashOutput), because the runtime writes it
// with the app's code no longer running and it would bypass scrub. The next
// start reads it, masks each line (ScrubLog), adds it to the log and
// removes it. A trace of many MB, a goroutine dump, is read at its
// beginning and end alone (crashKept), with the middle left out and said
// so. `owl serve` does the same with a crash file of its own, and replays
// it into its own log.
//
// What is logged names no key or token (the gateway logs header names,
// never values, and paths without their query); scrub masks what looks
// like one anyway, in case a vendor's error carries it.
package applog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/istoo/owl/internal/appdir"
	"github.com/istoo/owl/internal/redact"
)

const (
	// Name is the log's file name in appdir.Logs.
	Name = "app.log"
	// OldName is the log before the last rotation, kept beside it.
	OldName = "app.old.log"
	// Limit is the size at which the log is rotated.
	Limit = 5 << 20
	// CrashName is the file the desktop app's panic or fatal error's trace
	// goes in, beside its log: the runtime writes it with no app code
	// running, so it can't be scrubbed as it is written.
	CrashName = "crash.log"
	// ServeCrashName is the same for `owl serve`. It is a process of its
	// own, and the two never write one crash file.
	ServeCrashName = "serve-crash.log"
	// crashKept is how much of a crash file's beginning and end a start
	// reads. A crash is usually a few KB; a goroutine dump is tens of MB,
	// and reading it whole would hold the app's first seconds. 256 KiB of
	// each end holds where it panicked and the stack that got there, which
	// is what a report needs; the middle is left out and said so.
	crashKept = 256 << 10
)

// Path is where the desktop app writes its log.
func Path() string { return filepath.Join(appdir.Logs(), Name) }

// CrashPath is where the desktop app's crash trace goes.
func CrashPath() string { return filepath.Join(appdir.Logs(), CrashName) }

// ServeCrashPath is where `owl serve`'s crash trace goes.
func ServeCrashPath() string { return filepath.Join(appdir.Logs(), ServeCrashName) }

// current is the log this process writes, "" when it writes none, active
// its file, and crashOut the file the runtime writes a crash's trace to.
var (
	current  atomic.Pointer[string]
	active   atomic.Pointer[file]
	crashOut atomic.Pointer[os.File]
)

// Current is the log this process writes, or "" when it writes none (the
// TUI, `owl serve`, a command).
func Current() string {
	if p := current.Load(); p != nil {
		return *p
	}
	return ""
}

// Start sends the standard logger's output to the log as well as to
// stderr, sends a crash's trace to crash.log (StartCrash), and logs that
// this owl started. It answers the log's path; when the file can't be
// opened, the error, and the log goes to stderr alone as before.
func Start(version, how string) (string, error) {
	path := Path()
	w, err := open(path, Limit)
	if err != nil {
		return "", err
	}
	log.SetOutput(io.MultiWriter(quiet{Scrubbed(os.Stderr)}, w))
	if was := active.Swap(w); was != nil {
		was.Close()
	}
	current.Store(&path)
	if _, err := StartCrash(CrashName, w); err != nil {
		log.Printf("log: the crash file: %v", err)
	}
	log.Printf("owl %s started (%s, pid %d, %s/%s); this log: %s", version, how, os.Getpid(), runtime.GOOS, runtime.GOARCH, path)
	return path, nil
}

// Stop sends the log to stderr alone again and closes the file: for
// tests, whose home is removed after them (Windows removes no folder with
// a file open in it).
func Stop() {
	log.SetOutput(os.Stderr)
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	if f := crashOut.Swap(nil); f != nil {
		f.Close()
	}
	current.Store(nil)
	if w := active.Swap(nil); w != nil {
		w.Close()
	}
}

// StartCrash sends the runtime's panic and fatal-error trace to the file at
// appdir.Logs()/name, readable by the user alone, and replays a crash file
// an earlier run left there into dst, each line masked, before removing it.
// dst is the log the replayed trace, and why one couldn't be replayed, go
// in. It answers the file's path; a crash file that can't be opened is the
// error, and the log goes without a crash file as before.
//
// The replay is done first and the new crash file opened after it, so a
// crash during startup goes to a file of its own and never mixes with the
// trace of the run before. A crash file already in use by this process is
// left alone: a second Start in one process (the app opened again) has
// nothing to replay and must not remove the file the runtime is writing to.
func StartCrash(name string, dst io.Writer) (string, error) {
	path := filepath.Join(appdir.Logs(), name)
	if crashOut.Load() != nil {
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return path, err
	}
	replayCrash(path, dst)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return path, err
	}
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	if was := crashOut.Swap(f); was != nil {
		was.Close()
	}
	return path, nil
}

// crashNote heads a crash trace replayed from the run before.
const crashNote = "the previous run crashed; its trace, masked:\n"

// replayCrash adds the crash file at path to dst, each line masked, and
// removes it. A file that can't be read or written is kept, and the reason
// is added to dst, so a trace is never lost.
func replayCrash(path string, dst io.Writer) {
	f, err := os.Open(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			crashSay(dst, "applog: the crash file %s of the run before isn't readable, so it is kept: %v", path, err)
		}
		return
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		crashSay(dst, "applog: the crash file %s of the run before isn't readable, so it is kept: %v", path, err)
		return
	}
	if fi.Size() == 0 {
		f.Close()
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			crashSay(dst, "applog: the empty crash file %s can't be removed: %v", path, err)
		}
		return
	}
	head, tail, omitted, err := crashParts(f, fi.Size())
	f.Close()
	if err != nil {
		crashSay(dst, "applog: the crash file %s of the run before isn't readable, so it is kept: %v", path, err)
		return
	}
	if err := crashWrite(dst, head, tail, omitted); err != nil {
		crashSay(os.Stderr, "applog: the crash trace in %s couldn't be added to the log, so the file is kept: %v", path, err)
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		crashSay(dst, "applog: the crash file %s was added to the log but can't be removed, so it is added again: %v", path, err)
	}
}

// crashWrite adds a trace's two read parts, masks, to dst, saying how many
// bytes of its middle were left out.
func crashWrite(dst io.Writer, head, tail []byte, omitted int64) error {
	if _, err := io.WriteString(dst, crashNote); err != nil {
		return err
	}
	if err := writeScrubbed(dst, head); err != nil {
		return err
	}
	if omitted > 0 {
		if len(head) > 0 && head[len(head)-1] != '\n' {
			if _, err := io.WriteString(dst, "\n"); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(dst, "[applog: %d bytes left out of the middle of the crash file]\n", omitted); err != nil {
			return err
		}
	}
	return writeScrubbed(dst, tail)
}

// writeScrubbed writes b a line at a time, each line masked.
func writeScrubbed(dst io.Writer, b []byte) error {
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i+1], b[i+1:]
		} else {
			b = nil
		}
		if _, err := io.WriteString(dst, redact.ScrubLog(string(line))); err != nil {
			return err
		}
	}
	return nil
}

// crashParts is a crash file's beginning and end, at most crashKept bytes
// each, and how many bytes of its middle they leave out. Only whole lines
// are taken, so a value is never cut in two between the part read and the
// part left out; a part with no newline (a line longer than crashKept) is
// taken as it is.
func crashParts(f *os.File, size int64) (head, tail []byte, omitted int64, err error) {
	if size <= 2*crashKept {
		b := make([]byte, size)
		if _, err := io.ReadFull(f, b); err != nil {
			return nil, nil, 0, err
		}
		return b, nil, 0, nil
	}
	head = make([]byte, crashKept)
	if _, err := f.ReadAt(head, 0); err != nil {
		return nil, nil, 0, err
	}
	head = wholeLines(head)
	tail = make([]byte, crashKept)
	if _, err := f.ReadAt(tail, size-crashKept); err != nil {
		return nil, nil, 0, err
	}
	tail = fromLineStart(tail)
	omitted = size - int64(len(head)) - int64(len(tail))
	if omitted < 0 {
		omitted = 0
	}
	return head, tail, omitted, nil
}

// wholeLines is b up to its last newline, or b when it holds none.
func wholeLines(b []byte) []byte {
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		return b[:i+1]
	}
	return b
}

// fromLineStart is b from after its first newline, or b when it holds none.
func fromLineStart(b []byte) []byte {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return b[i+1:]
	}
	return b
}

// crashSay adds a line saying why a crash file wasn't replayed to dst, and
// to stderr when dst can't be written either.
func crashSay(dst io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(dst, format+"\n", args...); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

// file is a log file rotated at limit bytes.
type file struct {
	mu    sync.Mutex
	path  string
	old   string
	limit int64
	f     *os.File
	size  int64
}

// open opens the log at path to append to, making its folder, readable by
// the user alone.
func open(path string, limit int64) (*file, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	w := &file{path: path, old: filepath.Join(filepath.Dir(path), OldName), limit: limit}
	if err := w.reopen(false); err != nil {
		return nil, err
	}
	return w, nil
}

// reopen opens the file at w.path, emptied when truncate is set. The
// runtime's crash output is not this file (see StartCrash): it is a file of
// its own, so this one can be rotated and closed under it.
func (w *file) reopen(truncate bool) error {
	flag := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if truncate {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(w.path, flag, 0o600)
	if err != nil {
		return err
	}
	w.f, w.size = f, 0
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
	}
	return nil
}

// Write writes p to the log, rotating it first when p would take it past
// its limit. It answers len(p) for what it wrote, after masking, so an
// io.MultiWriter goes on to stderr.
func (w *file) Write(p []byte) (int, error) {
	n := len(p)
	p = scrub(p)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, errors.New("applog: the log is closed")
	}
	if w.size > 0 && w.size+int64(len(p)) > w.limit {
		w.rotate()
	}
	m, err := w.f.Write(p)
	w.size += int64(m)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// rotate makes the log app.old.log and starts a new one. When another
// owl rotated it already (an update's new process beside the old one),
// the log at w.path is already new and is only opened. When it can't be
// moved (Windows, while another process has it open), it is emptied, so
// it stays bounded either way.
func (w *file) rotate() {
	if at, err := os.Stat(w.path); err == nil {
		if mine, err := w.f.Stat(); err == nil && !os.SameFile(at, mine) {
			w.f.Close()
			if w.reopen(false) == nil {
				return
			}
		}
	}
	// Windows moves no file with a handle open
	w.f.Close()
	moved := os.Rename(w.path, w.old)
	if err := w.reopen(moved != nil); err != nil {
		w.f = nil
		return
	}
	if moved != nil {
		n, _ := fmt.Fprintf(w.f, "applog: %s couldn't be kept as %s (%v): emptied instead\n", Name, OldName, moved)
		w.size += int64(n)
	}
}

// Close closes the log; for tests.
func (w *file) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// quiet is stderr that never fails a write: the app opened from Windows
// Explorer has no stderr at all, and io.MultiWriter stops at the first
// writer that fails.
type quiet struct{ w io.Writer }

func (q quiet) Write(p []byte) (int, error) {
	_, _ = q.w.Write(p)
	return len(p), nil
}

// scrub is p with whatever looks like a key or token masked. It is
// redact's one reading of a secret: applog had a second, six rules wide,
// which missed a signed URL's X-Amz-Signature and the values of short
// query parameters, and disagreed with redact on how long a key must be.
func scrub(p []byte) []byte {
	return []byte(redact.ScrubLog(string(p)))
}
