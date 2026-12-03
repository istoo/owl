package gateway

// GET /v1/owl/heap: a Go heap profile of the process serving the
// gateway, for a report of owl holding too much memory. A macOS
// `sample` of the app names none of Go's frames, so this is the one way
// to see what the Go side holds; `owl heap` asks for it and writes the
// file the user sends.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"

	"github.com/istoo/owl/internal/gwaddr"
	"github.com/istoo/owl/internal/proc"
	"github.com/istoo/owl/internal/provider"
)

// HeapPath is where the gateway answers a heap profile.
const HeapPath = "/v1/owl/heap"

// HeapStatsHeader carries HeapStats, as JSON, beside the profile.
const HeapStatsHeader = "X-Magpie-Heap-Stats"

// HeapStats is what Go's runtime says of the process's memory when the
// profile was taken. HeapAlloc and the others are read before the
// collection the profile runs; LiveHeap is HeapAlloc after it, what is
// still reachable. Sys is all Go took from the system, so a footprint far
// above it is memory outside Go (the webview, cgo).
type HeapStats struct {
	PID          int    `json:"pid"`
	Program      string `json:"program"`
	Version      string `json:"version"`
	Window       bool   `json:"window"` // the app's window or owl web serves the gateway
	Uptime       string `json:"uptime"`
	HeapAlloc    uint64 `json:"heapAlloc"`
	HeapInuse    uint64 `json:"heapInuse"`
	HeapIdle     uint64 `json:"heapIdle"`
	HeapReleased uint64 `json:"heapReleased"`
	HeapSys      uint64 `json:"heapSys"`
	StackSys     uint64 `json:"stackSys"`
	Sys          uint64 `json:"sys"`
	LiveHeap     uint64 `json:"liveHeap"`
	NumGC        uint32 `json:"numGC"`
	Goroutines   int    `json:"goroutines"`
	// the request bodies held past their requests, which a report of owl
	// holding too much wants told apart from a leak: the ones listed for
	// decodeJSON to share (heldBodies), and the ones kept for a prompt's
	// text (trace.keepBody)
	HeldBodies      int    `json:"heldBodies"`
	HeldBodyBytes   uint64 `json:"heldBodyBytes"`
	PromptBodies    int    `json:"promptBodies"`
	PromptBodyBytes uint64 `json:"promptBodyBytes"`

	// the operating system's own count of what this process holds: the
	// webview, cgo and everything else beside Go's Sys. Footprint is 0 and
	// FootprintOK false when this build couldn't read it.
	Footprint     uint64 `json:"footprint"`
	FootprintKind string `json:"footprintKind"`
	FootprintOK   bool   `json:"footprintOK"`

	// runtime/metrics' split of Go's memory: what the heap holds as
	// objects, what is reserved but idle, what was returned to the system,
	// stacks, metadata and everything else, and the collection's live heap,
	// goal and two knobs. MemLimit and GOGC are -1 when off or unset.
	ClassObjects  uint64 `json:"classObjects"`
	ClassUnused   uint64 `json:"classUnused"`
	ClassFree     uint64 `json:"classFree"`
	ClassReleased uint64 `json:"classReleased"`
	ClassStacks   uint64 `json:"classStacks"`
	ClassMetadata uint64 `json:"classMetadata"`
	ClassOther    uint64 `json:"classOther"`
	GCLive        uint64 `json:"gcLive"`
	GCGoal        uint64 `json:"gcGoal"`
	MemLimit      int64  `json:"memLimit"`
	GOGC          int64  `json:"gogc"`
}

// processStarted is when this process began, for HeapStats' Uptime.
var processStarted = time.Now()

// heapProfile answers HeapPath: the "heap" profile (gzipped protobuf, as
// go tool pprof reads it) after a collection, with HeapStats in
// HeapStatsHeader.
func (s *Server) heapProfile(w http.ResponseWriter, r *http.Request) {
	if why := heapRefused(r); why != "" {
		logRefused(r, refusalSource(r), why)
		writeError(w, provider.Chat, http.StatusForbidden, why)
		return
	}
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	goroutines := runtime.NumGoroutine()
	// what is still reachable, not what the next collection frees: the
	// profile's in-use numbers are as of the last collection
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// read with the numbers above, before writing the profile allocates
	fp, fpOK := proc.CurrentFootprint()
	cl := readHeapClasses()
	var buf bytes.Buffer
	if err := pprof.Lookup("heap").WriteTo(&buf, 0); err != nil {
		writeError(w, provider.Chat, http.StatusInternalServerError, "the heap profile couldn't be written: "+err.Error())
		return
	}
	exe, _ := os.Executable()
	held, heldBytes := heldBodyStats()
	kept, keptBytes := s.trace.keptBodyStats()
	stats, _ := json.Marshal(HeapStats{
		PID:          os.Getpid(),
		Program:      filepath.Base(exe),
		Version:      gwaddr.Version,
		Window:       Window,
		Uptime:       time.Since(processStarted).Round(time.Second).String(),
		HeapAlloc:    before.HeapAlloc,
		HeapInuse:    before.HeapInuse,
		HeapIdle:     before.HeapIdle,
		HeapReleased: before.HeapReleased,
		HeapSys:      before.HeapSys,
		StackSys:     before.StackSys,
		Sys:          before.Sys,
		LiveHeap:     after.HeapAlloc,
		NumGC:        after.NumGC,
		Goroutines:   goroutines,

		HeldBodies:      held,
		HeldBodyBytes:   heldBytes,
		PromptBodies:    kept,
		PromptBodyBytes: keptBytes,

		Footprint:     fp.Bytes,
		FootprintKind: fp.Kind,
		FootprintOK:   fpOK,

		ClassObjects:  cl.Objects,
		ClassUnused:   cl.Unused,
		ClassFree:     cl.Free,
		ClassReleased: cl.Released,
		ClassStacks:   cl.Stacks,
		ClassMetadata: cl.Metadata,
		ClassOther:    cl.Other,
		GCLive:        cl.Live,
		GCGoal:        cl.Goal,
		MemLimit:      cl.MemLimit,
		GOGC:          cl.GOGC,
	})
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Disposition", `attachment; filename="owl-heap.pb.gz"`)
	h.Set("Cache-Control", "no-store")
	h.Set(HeapStatsHeader, string(stats))
	w.Write(buf.Bytes())
}

// heapRefused says why r may not have the heap profile, "" when it may.
// Only a program on this computer, calling it as localhost or a loopback
// address, does — never another machine, even with a gateway key (the
// profile is this computer's, not a shared gateway's), never anything
// carrying a browser's marks, whatever its Origin (a listed page, null, a
// localhost page), and never under another Host (DNS rebinding). lanGuard
// and corsGuard turn most of these away first; this holds where Handler
// is served without them too.
func heapRefused(r *http.Request) string {
	return profileRefusedByReach(r, "heap profile", "owl heap")
}

// profileRefused is heapRefused for any profile of this process (cpuRefused
// too): what names the profile, cmd the command that asks for it.
func profileRefused(r *http.Request, what, cmd string) string {
	return profileRefusalFor(r, what, cmd, !local(r))
}

// profileRefusedByReach is profileRefused for a route whose registration
// declares reachLocal: whether another machine is refused is the
// declaration's answer, so it is read in one place (reachRefusesLocal).
// keyIssuer keeps profileRefused: it shares this wording, but its route is
// reachAny and its own rule is "no key, this computer alone".
func profileRefusedByReach(r *http.Request, what, cmd string) string {
	return profileRefusalFor(r, what, cmd, reachRefusesLocal(r))
}

func profileRefusalFor(r *http.Request, what, cmd string, notLocal bool) string {
	switch {
	case notLocal:
		return "owl hands its " + what + " only to a program on this computer, over loopback: run " + cmd + " there"
	case fromBrowser(r):
		return "owl doesn't hand its " + what + " to a web page: run " + cmd + " in a terminal"
	case !loopbackHost(r.Host):
		return "owl hands its " + what + " only to a call to localhost or a loopback address, not " + r.Host + ": run " + cmd
	}
	return ""
}
