// Package uninstall takes owl off this computer: `owl uninstall` and
// Settings › Uninstall owl.
//
// Jevik_AI on X deleted owl's folders by hand, and Codex's config.toml
// kept openai_base_url on 127.0.0.1:3425: every Codex turn failed with a
// 502, with nothing left that knew why. Deleting owl's files never puts
// an agent back, so uninstalling does that first, the way each agent's
// Disconnect does (what owl changed goes back, what the user changed
// by hand since stays theirs), then removes what owl registered with
// the system, then its own files.
//
// What it leaves: the owl executable itself (a running program can't
// delete itself everywhere, and the user put it there), and the Library's
// folder while it holds skills or servers the user's agents use.
package uninstall

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/appdir"
	"github.com/istoo/owl/internal/autostart"
	"github.com/istoo/owl/internal/claudecode"
	"github.com/istoo/owl/internal/daemon"
	"github.com/istoo/owl/internal/library"
	"github.com/istoo/owl/internal/pathwithin"
	"github.com/istoo/owl/internal/pii"
	"github.com/istoo/owl/internal/proc"
	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/shortcut"
	"github.com/istoo/owl/internal/update"
)

// Done is one thing uninstalling did, or couldn't.
type Done struct {
	What string `json:"what"`
	Err  string `json:"error,omitempty"`
}

// Report is what Run did.
type Report struct {
	Agents []Done `json:"agents"`
	System []Done `json:"system"`
	Data   []Done `json:"data"`
	// Kept are folders left on purpose, each with why
	Kept []Done `json:"kept,omitempty"`
	// CodexApp: a Codex app still on the config it read before, which
	// the user quits and opens
	CodexApp bool `json:"codexApp,omitempty"`
	// Exe is the owl executable, left where it is
	Exe string `json:"exe"`
}

// Failed says whether anything couldn't be done.
func (r *Report) Failed() bool {
	for _, l := range [][]Done{r.Agents, r.System, r.Data} {
		for _, d := range l {
			if d.Err != "" {
				return true
			}
		}
	}
	return false
}

// what Run asks of the system; the tests put fakes in
var (
	agents          = agent.All
	endFailover     = agent.EndCodexFailover
	endLeftovers    = agent.TakeCodexLeftovers
	portRollouts    = agent.PortCodexRollouts
	restartCodexApp = provider.RestartCodexAppWhenIdle
	removeService   = func() error {
		err := daemon.Uninstall()
		if errors.Is(err, daemon.ErrUnsupported) {
			return nil
		}
		return err
	}
	autostartOff   = func() error { return autostart.Set(false) }
	removeShortcut = shortcut.Remove
	removeScheme   = unregisterScheme
	endPII         = pii.Remove
	forgetInstall  = update.ForgetInstallDir
	executable     = os.Executable
	wired          = (*agent.Agent).Wired
	disconnectOne  = disconnect
)

// codexAppWait is how long Run waits for a running Codex turn to end
// before it restarts the Codex app's app-server.
var codexAppWait = 30 * time.Second

// Connected are the agents owl is in now, which Run disconnects.
func Connected() []*agent.Agent {
	var out []*agent.Agent
	for _, a := range agents() {
		if wired(a) {
			out = append(out, a)
		}
	}
	return out
}

// Agents disconnects every agent owl is in: the first half of
// uninstalling, which the app does while it still runs.
func Agents(ctx context.Context, r *Report) {
	// failover first: it is a provider in Codex's config too
	if _, err := endFailover(); err != nil {
		r.Agents = append(r.Agents, Done{What: "Codex account failover", Err: err.Error()})
	}
	codex := false
	for _, a := range Connected() {
		err := disconnectOne(a)
		d := Done{What: a.Name}
		if err != nil {
			d.Err = err.Error()
		}
		r.Agents = append(r.Agents, d)
		codex = codex || a.ID == "codex"
	}
	// what no Disconnect could name: an agent whose config points at
	// owl's gateway with the marks owl kept gone (its folder deleted
	// by hand, a fresh install beside an old config) reads as not
	// connected, and Codex left on that address knocks on a port nothing
	// answers any more (#3866)
	took, err := endLeftovers()
	if took || err != nil {
		d := Done{What: "Codex's leftover settings"}
		if err != nil {
			d.Err = err.Error()
		}
		r.Agents = append(r.Agents, d)
		codex = true
	}
	// the threads Codex ran on owl's models open without owl
	portRollouts(10 * time.Second)
	if codex {
		// the Codex app read the old config as its app-server started
		if _, left, err := restartCodexApp(ctx, codexAppWait); left || err != nil {
			r.CodexApp = true
		}
	}
}

// disconnect is the Agents page's Disconnect, and for an app whose
// settings can't be read while it is closed, its offline disconnect.
func disconnect(a *agent.Agent) error {
	err := a.Disconnect()
	var off *agent.RuntimeUnavailableError
	if errors.As(err, &off) && off.Offline == agent.OfflineDisconnect && a.Native != nil && a.Native.ExecuteOffline != nil {
		plan, perr := a.Native.Disconnect()
		if perr != nil {
			return perr
		}
		return a.Native.ExecuteOffline(plan)
	}
	return err
}

// System removes what owl registered with the system: its background
// service, opening at login, its Start menu shortcut and links.
func System(r *Report) {
	exe, _ := executable()
	for _, s := range []struct {
		what string
		do   func() error
	}{
		{"background service", removeService},
		{"open at login", autostartOff},
		{"Start menu shortcut", func() error { return removeShortcut(exe) }},
		{"owl:// links", func() error { return removeScheme(exe) }},
		{"privacy model's helper", endPII},
		// Windows: the folder chosen to install in, so a download opened
		// after this asks again
		{"install folder record", forgetInstall},
	} {
		d := Done{What: s.what}
		if err := s.do(); err != nil {
			d.Err = err.Error()
		}
		r.System = append(r.System, d)
	}
}

// Folders are owl's own folders Data removes, and the Library's folder
// when it keeps that.
func Folders() (remove []string, keep string) {
	home, _ := os.UserHomeDir()
	add := func(p string) {
		if removable(p, home) && !slices.Contains(remove, p) {
			remove = append(remove, p)
		}
	}
	cfg := appdir.Config()
	if libraryInUse() {
		keep = library.Dir()
	}
	add(cfg)
	add(appdir.Cache())
	if c, err := appdir.SystemCache(); err == nil {
		add(c)
	}
	add(appdir.WebView())
	add(claudecode.Root())
	for _, p := range webData() {
		add(p)
	}
	return outermost(remove), keep
}

// outermost is paths less each one inside another of them, which is
// removed with it. Two spellings of one folder (another case, on a disk
// that ignores it) are one folder: the first is kept, not both dropped as
// each inside the other.
func outermost(paths []string) []string {
	var out []string
	for i, p := range paths {
		if !slices.ContainsFunc(paths[:i], func(q string) bool { return pathwithin.Within(p, q) }) &&
			!slices.ContainsFunc(paths[i+1:], func(q string) bool { return pathwithin.Within(p, q) && !pathwithin.Within(q, p) }) {
			out = append(out, p)
		}
	}
	return out
}

// libraryInUse says whether the Library holds skills, servers or hooks:
// an agent given one reads it from there, or has it from there, and it
// is the user's, so it stays.
func libraryInUse() bool {
	es, err := os.ReadDir(library.Dir())
	if err != nil {
		return false
	}
	for _, e := range es {
		if e.IsDir() {
			if sub, _ := os.ReadDir(filepath.Join(library.Dir(), e.Name())); len(sub) > 0 {
				return true
			}
		}
	}
	return false
}

// Data removes owl's own files: settings, providers, sign-ins kept by
// owl, usage, caches. With the Library in use, everything in owl's
// folder but it goes.
func Data(r *Report) {
	remove, keep := Folders()
	// a folder `owl data move` moved is a symlink to the choice's disk: what
	// is owl's is over there, and deleting the link alone would leave every
	// file behind (#79)
	place := appdir.Where()
	home, _ := os.UserHomeDir()
	for _, p := range remove {
		d := Done{What: p}
		at := p
		switch {
		case samePath(p, place.Config) && place.ConfigAt != "":
			at = place.ConfigAt
		case samePath(p, place.Cache) && place.CacheAt != "":
			at = place.CacheAt
		}
		// The link followed may have been made by hand to something that
		// isn't owl's, and RemoveAll follows it: check the folder actually
		// removed, not only the link's path (#H48).
		if !removable(at, home) {
			d.Err = fmt.Sprintf("refusing to remove %s: it isn't one of owl's folders", at)
			r.Data = append(r.Data, d)
			continue
		}
		// A link to a folder owl moved its files into carries the marker
		// Move writes. Without it, the folder is the user's (a hand-made
		// link to a dotfiles or data folder): only the link goes, never
		// its files (#H48).
		if at != p && !appdir.MovedOwns(at) {
			if keep != "" && pathwithin.Within(keep, p) {
				// An agent still reads the Library through this link's
				// own path: the link and the folder it names stay, or
				// its skills and servers go with the folder
				r.Kept = append(r.Kept, Done{What: at, Err: "left with its link: the Library there is still used through it"})
				continue
			}
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				d.Err = err.Error()
				r.Data = append(r.Data, d)
			} else {
				r.Kept = append(r.Kept, Done{What: at, Err: "left as it is: owl didn't move its files there, so only the link was removed"})
			}
			continue
		}
		var err error
		if keep != "" && pathwithin.Within(keep, p) {
			keepAt := keep
			if at != p {
				if rel, rerr := filepath.Rel(p, keep); rerr == nil {
					keepAt = filepath.Join(at, rel)
				}
			}
			// the target's files go, the Library's stay, and so does the
			// link: a skill or server an agent reads is still there
			err = removeAllBut(at, keepAt)
		} else {
			// the disk's folder first, then the link that named it
			err = os.RemoveAll(at)
			if err == nil && at != p {
				if rerr := os.Remove(p); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
					err = rerr
				}
			}
		}
		if err != nil {
			d.Err = err.Error()
		}
		r.Data = append(r.Data, d)
	}
	if keep != "" {
		r.Kept = append(r.Kept, Done{What: keep, Err: "skills and servers your agents use from owl's Library"})
	}
}

// removeAllBut removes dir but keep, which is inside it.
func removeAllBut(dir, keep string) error {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		switch {
		case samePath(p, keep):
		case pathwithin.Within(keep, p):
			errs = append(errs, removeAllBut(p, keep))
		default:
			errs = append(errs, os.RemoveAll(p))
		}
	}
	return errors.Join(errs...)
}

// Run uninstalls owl: agents, then the system, then its files. The
// app runs Data itself once it has quit (WebView2 holds its folder open
// while it runs), so it calls Agents and System only.
func Run(ctx context.Context) *Report {
	r := &Report{}
	// the service first: one still serving would put owl back
	System(r)
	Agents(ctx, r)
	Data(r)
	r.Exe, _ = executable()
	return r
}

// KeepData is Run without Data: every agent put back as it was and
// owl's service, login item and shortcuts removed, with its settings,
// providers and usage kept for a owl installed again. install.sh
// --uninstall runs it, so an agent never stays pointed at a gateway the
// script took away (whimsical_wolf_15477 on Discord: Codex after
// uninstalling).
func KeepData(ctx context.Context) *Report {
	r := &Report{}
	System(r)
	Agents(ctx, r)
	r.Exe, _ = executable()
	return r
}

// AfterExit waits for process pid to end, for up to wait, then removes
// owl's files: what the app starts as it quits.
func AfterExit(pid int, wait time.Duration) *Report {
	until := time.Now().Add(wait)
	for update.Alive(pid) && time.Now().Before(until) {
		time.Sleep(200 * time.Millisecond)
	}
	r := &Report{}
	Data(r)
	return r
}

// startAfter starts cmd outside this process, which it outlives; the
// tests put a fake in
var startAfter = func(cmd *exec.Cmd) error {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	proc.Detach(cmd)
	return proc.StartReaped(cmd)
}

// DataAfterExit starts `owl uninstall --data-after <this pid>`, which
// removes owl's files once this process, the app, has quit: the app's
// half of Run after Agents and System.
func DataAfterExit() error {
	exe, err := executable()
	if err != nil {
		return err
	}
	return startAfter(proc.Command(exe, "uninstall", "--data-after", strconv.Itoa(os.Getpid())))
}

// removable says whether p can be one of owl's folders: never one
// that holds more than owl's, as the home, a root or a relative path
// would, from a variable set to one.
func removable(p, home string) bool {
	return p != "" && filepath.IsAbs(p) && filepath.Dir(p) != p && (home == "" || !pathwithin.Within(home, p))
}

func samePath(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

// Says is the report as lines, for the terminal and the app's log.
func (r *Report) Says() []string {
	var out []string
	line := func(kind string, d Done) {
		if d.Err != "" {
			out = append(out, fmt.Sprintf("! %s %s: %s", kind, d.What, d.Err))
		} else {
			out = append(out, fmt.Sprintf("✓ %s %s", kind, d.What))
		}
	}
	for _, d := range r.Agents {
		line("disconnected", d)
	}
	for _, d := range r.System {
		line("removed", d)
	}
	for _, d := range r.Data {
		line("deleted", d)
	}
	for _, d := range r.Kept {
		out = append(out, "· kept "+d.What+": "+d.Err)
	}
	return out
}
