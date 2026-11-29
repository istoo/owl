package provider

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// These writers each read a file their reader takes as empty or zero when
// it doesn't parse, and write their whole in-memory state back over it. A
// file that can't be parsed is copied aside (.bad-<time>) first (P41).

// sweepBad writes {not json at p and gives its bytes.
func sweepBad(t *testing.T, p string) []byte {
	t.Helper()
	bad := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	return bad
}

// sweepKept checks p's unparsable file was copied aside as .bad-*, byte
// for byte, and that p now parses into v.
func sweepKept(t *testing.T, p string, bad []byte, v any) {
	t.Helper()
	names, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(names) != 1 {
		t.Fatalf(".bad copies of %s = %v, %v", filepath.Base(p), names, err)
	}
	if kept, err := os.ReadFile(names[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, v); err != nil {
		t.Fatalf("%s after the write: %q, %v", filepath.Base(p), after, err)
	}
}

func TestNoteWalletSpendKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	walletSpends.Lock()
	walletSpends.path, walletSpends.m = "", nil
	walletSpends.Unlock()
	t.Cleanup(func() {
		walletSpends.Lock()
		walletSpends.path, walletSpends.m = "", nil
		walletSpends.Unlock()
	})
	p := walletSpendPath()
	bad := sweepBad(t, p)
	left := 100.0
	noteWalletSpend("p/a/w", QuotaWindow{Name: "points", Balance: &left}, time.Now())
	var m map[string]walletSpend
	sweepKept(t, p, bad, &m)
	if len(m) != 1 {
		t.Fatalf("written: %+v", m)
	}
}

func TestCLIIdentityKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	was := keepInSandbox
	keepInSandbox = true
	t.Cleanup(func() { keepInSandbox = was })
	p := identityPath()
	bad := sweepBad(t, p)
	c := &cliIdentity{name: "claude", user: "u@x.com", plan: "pro", ok: true}
	c.keep()
	var m map[string]keptIdentity
	sweepKept(t, p, bad, &m)
	if m["claude"].User != "u@x.com" || !m["claude"].OK {
		t.Fatalf("written: %+v", m)
	}
}

func TestSeatsKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	seatMemo.Lock()
	seatMemo.path, seatMemo.m = "", nil
	seatMemo.Unlock()
	t.Cleanup(func() {
		seatMemo.Lock()
		seatMemo.path, seatMemo.m = "", nil
		seatMemo.Unlock()
	})
	p := seatsPath()
	bad := sweepBad(t, p)
	seatMemo.Lock()
	seatsLocked() // reads the bad file as no seats, as a start would
	seatMemo.m["p/k"] = seat{Provider: "zcode", User: "a@x.com"}
	writeSeatsLocked()
	seatMemo.Unlock()
	var m map[string]seat
	sweepKept(t, p, bad, &m)
	if m["p/k"].User != "a@x.com" {
		t.Fatalf("written: %+v", m)
	}
}

func TestPartnerCountsKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	p := partnerCountFile()
	bad := sweepBad(t, p)
	writePartnerCounts(partnerCounts{Days: map[string]map[string]map[string]int{
		"2026-11-29": {"codex": {"request": 2}},
	}})
	var c partnerCounts
	sweepKept(t, p, bad, &c)
	if c.Days["2026-11-29"]["codex"]["request"] != 2 {
		t.Fatalf("written: %+v", c)
	}
}

func TestSaveCodexPromptsKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	p := codexPromptsPath()
	bad := sweepBad(t, p)
	saveCodexPrompts([]byte(`{"models":[{"slug":"m1","base_instructions":"hi"}]}`))
	var m map[string]string
	sweepKept(t, p, bad, &m)
	if m["m1"] != "hi" {
		t.Fatalf("written: %+v", m)
	}
}

func TestWriteWarmStateKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	p := codexWarmPath()
	bad := sweepBad(t, p)
	writeWarmState(p, warmState{"a@x.com": {"5 hours": warmWindow{Used: 4}}})
	var st warmState
	sweepKept(t, p, bad, &st)
	if st["a@x.com"]["5 hours"].Used != 4 {
		t.Fatalf("written: %+v", st)
	}
}

func TestSawClientKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	clientShapes.Lock()
	clientShapes.written = nil
	clientShapes.Unlock()
	t.Cleanup(func() {
		clientShapes.Lock()
		clientShapes.written = nil
		clientShapes.Unlock()
	})
	p := clientShapesPath()
	bad := sweepBad(t, p)
	SawClient(ClientCodex, http.Header{"User-Agent": {"codex/1"}})
	var m map[string]http.Header
	sweepKept(t, p, bad, &m)
	if m[ClientCodex].Get("User-Agent") != "codex/1" {
		t.Fatalf("written: %+v", m)
	}
}

func TestCheckAlertsKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	p := filepath.Join(t.TempDir(), "usage-alerts.json")
	bad := sweepBad(t, p)
	qs := []SubscriptionQuota{{Provider: "claude", User: "a@x.com", Windows: []QuotaWindow{
		{Name: "5 hours", Used: 95, Limit: 100, Span: 5 * time.Hour},
	}}}
	if got := checkAlerts(p, qs, 90, 0, 0, time.Now()); len(got) != 1 {
		t.Fatalf("alerts = %+v", got)
	}
	var m map[string]alertMark
	sweepKept(t, p, bad, &m)
	if len(m) != 1 {
		t.Fatalf("written: %+v", m)
	}
}

func TestFlushServedKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	// what the package holds is put back as it was, maps included: a
	// cleanup that leaves nil behind is the shape the gateway's sticks
	// cleanup broke a later test with (733a388ff)
	servedAt.Lock()
	wasPath, wasM, wasBy := servedAt.path, servedAt.m, servedAt.by
	servedAt.path, servedAt.m, servedAt.by = "", map[string]time.Time{}, map[string]string{}
	servedAt.Unlock()
	servedFlush.Lock()
	servedFlush.pending = false
	servedFlush.Unlock()
	t.Cleanup(func() {
		servedAt.Lock()
		servedAt.path, servedAt.m, servedAt.by = wasPath, wasM, wasBy
		servedAt.Unlock()
		servedFlush.Lock()
		servedFlush.pending = false
		servedFlush.Unlock()
	})
	p := servedPath()
	bad := sweepBad(t, p)
	servedAt.Lock()
	ours(p)["claude@a@x.com"] = time.Now()
	servedAt.Unlock()
	servedFlush.Lock()
	servedFlush.pending = true
	servedFlush.Unlock()
	flushServed(p)
	var m map[string]time.Time
	sweepKept(t, p, bad, &m)
	if len(m) != 1 {
		t.Fatalf("written: %+v", m)
	}
}

func TestSaveProbedKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	probed.Lock()
	probed.m = nil
	probed.Unlock()
	t.Cleanup(func() {
		probed.Lock()
		probed.m = nil
		probed.Unlock()
	})
	p := probesPath()
	bad := sweepBad(t, p)
	probed.Lock()
	probed.m = map[string]probeFound{"k": {url: "https://relay/v1/usage", until: time.Now().Add(time.Hour)}}
	saveProbedLocked()
	probed.Unlock()
	var m map[string]probeSaved
	sweepKept(t, p, bad, &m)
	if m["k"].URL != "https://relay/v1/usage" {
		t.Fatalf("written: %+v", m)
	}
}

func TestRetireKeepsUnparsedFile(t *testing.T) {
	probeSandbox(t)
	retired.Lock()
	retired.at, retired.from, retired.mod = nil, "", time.Time{}
	retired.checked, retired.failedFrom, retired.failedAt = time.Time{}, "", time.Time{}
	retired.Unlock()
	t.Cleanup(func() {
		retired.Lock()
		retired.at, retired.from, retired.mod = nil, "", time.Time{}
		retired.checked, retired.failedFrom, retired.failedAt = time.Time{}, "", time.Time{}
		retired.Unlock()
	})
	p := retiredPath()
	bad := sweepBad(t, p)
	retired.Lock()
	readRetired() // the bad file is unknown, as a start would find it
	retired.at = map[string]time.Time{"p/m": time.Now()}
	writeRetired()
	retired.Unlock()
	var m map[string]time.Time
	sweepKept(t, p, bad, &m)
	if len(m) != 1 {
		t.Fatalf("written: %+v", m)
	}
}
