// Package testenv gives a package's tests a home of their own, on every OS:
// HOME, USERPROFILE (Windows' home), the XDG folders and Windows' APPDATA
// and LOCALAPPDATA all point into one new temporary folder, the agents' own
// variables (agentenv.Vars) are cleared, and the keychain tools and agent
// CLIs on PATH are failing stand-ins, so that no test reads or writes the
// files of the user running it. Setting HOME alone isn't that: on Windows
// Go reads the home from USERPROFILE, and a test then meets the real
// ~/.claude. A package uses it from its TestMain:
//
//	func TestMain(m *testing.M) { testenv.Main(m) }
//
// and a test that wants a home of its own sets it with SetHome, never
// HOME alone. Only tests import it.
package testenv

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/istoo/owl/internal/agentenv"
	"github.com/istoo/owl/internal/localzone"
	"github.com/istoo/owl/internal/pathwithin"
)

const (
	// prefix starts the temporary home's name; Run removes only a folder
	// so named.
	prefix = "owl-test-home-"
	// Marker holds the temporary home in the environment. A test binary
	// started again by one of its own tests inherits it, and keeps the
	// environment that test gave it (its fixtures) instead of isolating
	// again; a test that hands such a child an environment of its own
	// passes Marker along.
	Marker = "OWL_TEST_SANDBOX"
)

// folderVars are the variables Isolate points into the temporary home.
var folderVars = []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA"}

// proxyVars are the machine's proxy variables. net/http reads them once per
// process, at its first routed request, so a test binary that lets them
// stand freezes the machine's proxy into that read: a test that sets its
// own afterwards reads the machine's instead (search's Auto, which follows
// ALL_PROXY alone for that reason), and Offline's refused hosts are carried
// for real by the machine's proxy standing on loopback.
var proxyVars = []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy", "NO_PROXY", "no_proxy"}

// ClearProxy unsets the machine's proxy variables. Isolate calls it before
// the tests run; a package that isolates itself in its own TestMain calls
// it too, before the first request any test makes.
func ClearProxy() {
	for _, k := range proxyVars {
		os.Unsetenv(k)
	}
}

// Main runs the package's tests in a home of their own and exits with
// their code.
func Main(m *testing.M) {
	os.Exit(Run(m))
}

// Run is Main for a TestMain with more to set up: it isolates, runs the
// tests and removes the temporary home, and gives the code to exit with.
// It runs no test when the home can't be made safe.
func Run(m *testing.M) int {
	return RunIn(m, nil)
}

// RunIn is Run with setup called on the temporary home before the tests,
// for fixtures that live in it.
func RunIn(m *testing.M, setup func(home string)) int {
	if home := os.Getenv(Marker); home != "" {
		// started again by one of the tests: keep what it set up
		if err := checkChild(home); err != nil {
			fmt.Fprintln(os.Stderr, "testenv:", err)
			return 1
		}
		// a test started again by one of the tests is off the network too
		defer Offline()()
		if setup != nil {
			setup(home)
		}
		defer RemovePrograms()
		stopHang := WatchHang(os.TempDir(), hangEvery)
		defer stopHang()
		return m.Run()
	}
	home, err := Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		return 1
	}
	defer remove(home)
	defer RemovePrograms()
	// The tests stay off the network unless setup asked otherwise with
	// AllowNetwork (#57, #1922): every package that goes through testenv
	// used to have to call Offline itself, and the ones that forgot asked
	// real vendors. It is installed before setup, so an opt-out has
	// something to take down.
	defer Offline()()
	if setup != nil {
		setup(home)
	}
	stopHang := WatchHang(os.TempDir(), hangEvery)
	defer stopHang()
	code := m.Run()
	if err := CheckHere(); err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		return 1
	}
	return code
}

// CheckHere runs the per-package checks a test binary owes once its tests
// are done: no package-level regexp (eagerHere), no hook wired outside an
// init unless listed (wiringHere), no hand-built transport or dialer that
// skips dialguard (dialHere), no swap of a process-wide value another
// goroutine reads (globalSwapHere), a cleanup that puts a package-level
// value back as the package had it (cleanupZeroHere), the docs index built
// (docsIndexHere), and the package's imports at its tier or below
// (layersHere). RunIn runs it after the tests; a TestMain that isolates
// itself, as the gateway's does, calls it too, so its package meets the
// same checks as one that goes through Run.
func CheckHere() error {
	for _, check := range []func() error{eagerHere, wiringHere, dialHere, globalSwapHere, cleanupZeroHere, localZoneHere, docsIndexHere, docLinksHere, layersHere} {
		if err := check(); err != nil {
			return err
		}
	}
	return nil
}

// Isolate points the home and the config, cache and data folders into a
// new temporary folder, clears the agents' variables, puts the stand-ins
// first on PATH and gives the folder. It fails when Go would still
// resolve any of them, or a stand-in's tool, outside that folder. The
// system's config folders ($XDG_CONFIG_DIRS, /etc/xdg when unset), where
// a package keeps its autostart entry (#3372), are one in it too.
func Isolate() (string, error) {
	home, err := os.MkdirTemp("", prefix)
	if err != nil {
		return "", err
	}
	for k, v := range map[string]string{
		"HOME": home, "USERPROFILE": home,
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		"XDG_CONFIG_DIRS": filepath.Join(home, "etc", "xdg"),
		"XDG_CACHE_HOME":  filepath.Join(home, ".cache"),
		"XDG_DATA_HOME":   filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME":  filepath.Join(home, ".local", "state"),
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
		Marker:            home,
	} {
		if err := os.Setenv(k, v); err != nil {
			return "", err
		}
	}
	for _, k := range append(slices.Clone(agentenv.Vars), agentenv.ClaudeProviders...) {
		if err := os.Unsetenv(k); err != nil {
			return "", err
		}
	}
	ClearProxy()
	if err := dropWindowsPath(); err != nil {
		return "", err
	}
	if err := inertTools(home); err != nil {
		return "", err
	}
	for _, name := range tools {
		if p, err := exec.LookPath(name); err != nil || !pathwithin.Within(p, home) {
			return "", fmt.Errorf("%s resolves to %q, not the stand-in in %s (%v)", name, p, home, err)
		}
	}
	for name, dir := range map[string]func() (string, error){
		"home": os.UserHomeDir, "config": os.UserConfigDir, "cache": os.UserCacheDir,
	} {
		p, err := dir()
		if err != nil || !pathwithin.Within(p, home) {
			return "", fmt.Errorf("the %s folder %q is outside the test home %s (%v)", name, p, home, err)
		}
	}
	return home, nil
}

// checkChild accepts the environment a test gave the binary it started
// again: the sandbox, and every folder variable and agent folder set, lie
// in the temporary folder. On Windows that folder must come from TMP or
// TEMP, since without them Go would take it from USERPROFILE, the very
// thing to check.
func checkChild(home string) error {
	if runtime.GOOS == "windows" && os.Getenv("TMP") == "" && os.Getenv("TEMP") == "" {
		return errors.New("a test started this binary again without TMP or TEMP: pass them along")
	}
	tmp := os.TempDir()
	if !pathwithin.Within(home, tmp) {
		return fmt.Errorf("%s is %q, outside the temporary folder %s", Marker, home, tmp)
	}
	vars := append([]string{}, folderVars...)
	for _, k := range agentenv.Vars {
		if !agentenv.NotPaths[k] {
			vars = append(vars, k)
		}
	}
	for _, k := range vars {
		if v := os.Getenv(k); v != "" && !pathwithin.Within(v, tmp) {
			return fmt.Errorf("%s is %q, outside the temporary folder %s", k, v, tmp)
		}
	}
	return nil
}

// SetHome makes dir the home for one test, on every OS: HOME, and
// USERPROFILE, which Go reads on Windows.
func SetHome(t testing.TB, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

// tools are the programs a test must never reach for real: the system
// keychains (macOS' security, Linux's secret-tool), which hold the user's
// sign-ins outside any home, the agents' CLIs, and wsl.exe, which opens
// the WSL distros' homes: a home of its own doesn't cover those, and a
// test on Windows listed the real distro's Codex sessions beside its
// fixtures (#4177). A test of the real WSL puts System32 before the
// stand-in itself.
var tools = []string{"security", "secret-tool", "claude", "codex", "cursor-agent", "devin", "grok", "kiro-cli", "wsl.exe"}

// inertTools puts a failing stand-in for each of tools first on PATH, in
// home/bin. Tests can still put their own fakes before it.
func inertTools(home string) error {
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		return err
	}
	if err := StandIns(bin, tools); err != nil {
		return err
	}
	return os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// dropWindowsPath takes Windows' folders off PATH in WSL. WSL's interop
// appends them (/mnt/c/Windows/System32, …\VS Code\bin and the rest)
// over 9P, where a stat takes milliseconds, and a test binary takes the
// PATH folders' stamp again at every look (proc's lookFreshInTests): a
// `owl <agent> <field>` run looked for each agent's command through
// them, and internal/cli's TestEveryAgentFieldNameWritesNothing ran past
// 40 minutes in the owl-desktop distro (0.3s without them). They
// also hold the machine's own Windows programs, such as VS Code's `code`
// script, which no Linux test is to find.
func dropWindowsPath() error {
	if runtime.GOOS != "linux" || !inWSL() {
		return nil
	}
	dirs := filepath.SplitList(os.Getenv("PATH"))
	kept := slices.DeleteFunc(slices.Clone(dirs), windowsDrive)
	if len(kept) == len(dirs) {
		return nil
	}
	return os.Setenv("PATH", strings.Join(kept, string(os.PathListSeparator)))
}

// inWSL is whether this Linux runs in WSL, with Windows' interop on.
func inWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "" {
		return true
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop")
	return err == nil
}

// windowsDrive is whether dir is on a Windows drive WSL mounts:
// /mnt/<letter> or below it.
func windowsDrive(dir string) bool {
	rest, ok := strings.CutPrefix(dir, "/mnt/")
	if !ok || rest == "" {
		return false
	}
	c := rest[0] | 0x20
	return c >= 'a' && c <= 'z' && (len(rest) == 1 || rest[1] == '/')
}

// StandIns writes a failing program for each name in bin. On macOS each
// is run once now, in the background, so that the check macOS makes of a
// new program's first run (Program) is made while the tests start rather
// than in the first test to reach it, and without holding them up.
// Windows finds a program by PATHEXT and passes over a file with no
// extension, so there each also gets a .bat, which comes before the user's
// own codex.cmd further down PATH: without it the gateway's tests, which
// make their stand-ins here, read the installed Codex's version (#1827,
// EdwinDigital: TestCodexPoolSaysTheClientsVersion saw 0.162.0).
func StandIns(bin string, names []string) error {
	for _, name := range names {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			return err
		}
		if runtime.GOOS == "windows" {
			if err := os.WriteFile(p+".bat", []byte("@exit /b 1\r\n"), 0o755); err != nil {
				return err
			}
		}
		if runtime.GOOS == "darwin" {
			warming.Add(1)
			go warm(p)
		}
	}
	return nil
}

// Zone runs the test in loc as this computer's day: the packages that cut
// days by this computer's zone read localzone.Local, and this sets it. It
// never assigns time.Local: every time.Now, every timer and every os.Stat
// in the process reads that from their own goroutines, so a test that
// swapped it raced them all (#4360), and no wait can outlive them.
func Zone(t testing.TB, loc *time.Location) {
	t.Cleanup(localzone.SetLocal(loc))
}

// warming is the stand-ins' first runs under way, and warmers each one's
// process and path.
var (
	warming sync.WaitGroup
	warmers = struct {
		sync.Mutex
		m map[*os.Process]string
	}{m: map[*os.Process]string{}}
)

// warm runs the program at p once, for StandIns, and notes it as run
// unless settleWarming had to kill it.
func warm(p string) {
	defer warming.Done()
	proc, err := os.StartProcess(p, []string{p}, &os.ProcAttr{})
	if err != nil {
		return
	}
	warmers.Lock()
	warmers.m[proc] = p
	warmers.Unlock()
	st, _ := proc.Wait()
	warmers.Lock()
	delete(warmers.m, proc)
	warmers.Unlock()
	if st != nil && st.Exited() {
		record(p)
	}
}

// warmLimit bounds the wait for the stand-ins' first runs. A first run
// takes well under a second, and seconds on a loaded machine.
const warmLimit = 30 * time.Second

// settleWarming waits out the stand-ins' first runs, at most limit. A run
// macOS's first-run check never lets go of is killed then and named on
// stderr: on 11-29 internal/routes' nine stand-ins sat at _dyld_start for
// 49 minutes after its tests had passed, RemovePrograms waited on them,
// and the package died at the suite's timeout with the nine left running.
func settleWarming(limit time.Duration) {
	done := make(chan struct{})
	go func() { warming.Wait(); close(done) }()
	select {
	case <-done:
		return
	case <-time.After(limit):
	}
	warmers.Lock()
	for proc, p := range warmers.m {
		fmt.Fprintf(os.Stderr, "testenv: %s's first run took over %s; killed\n", p, limit)
		proc.Kill()
	}
	warmers.Unlock()
	<-done
}

// remove deletes the temporary home Isolate made, and nothing else: a
// folder in the temporary folder, named as Isolate names them.
func remove(home string) {
	if filepath.IsAbs(home) && filepath.Dir(home) == filepath.Clean(os.TempDir()) && strings.HasPrefix(filepath.Base(home), prefix) {
		os.RemoveAll(home)
	}
}
