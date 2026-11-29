package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A quotas.json that doesn't parse is no readings to load, so the next good
// reading would be written over it alone, losing the others. It is copied
// aside first (P41).
func TestKeepLastKeepsUnparsedFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	reset := func() {
		lastQuotas.Lock()
		lastQuotas.m, lastQuotas.loaded = nil, false
		lastQuotas.failedFrom, lastQuotas.failedAt = "", time.Time{}
		lastQuotas.Unlock()
	}
	reset()
	t.Cleanup(reset)
	bad := []byte("{not json")
	p := lastQuotasPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	keepLast(SubscriptionQuota{Provider: "claude", User: "a@x.com", Windows: []QuotaWindow{
		{Name: "5 hours", Used: 4, Span: time.Hour},
	}}, "")
	badNames, err := filepath.Glob(p + ".bad-*")
	if err != nil || len(badNames) != 1 {
		t.Fatalf(".bad copies of quotas.json = %v, %v", badNames, err)
	}
	if kept, err := os.ReadFile(badNames[0]); err != nil || !slices.Equal(kept, bad) {
		t.Fatalf("kept aside %q, %v; want %q", kept, err, bad)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]lastQuota
	if err := json.Unmarshal(after, &m); err != nil || len(m) != 1 {
		t.Fatalf("written over: %q, %v", after, err)
	}
}

func TestKeepLast(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	restart := func() {
		lastQuotas.Lock()
		lastQuotas.m, lastQuotas.loaded = nil, false
		lastQuotas.Unlock()
	}
	restart()
	defer restart()
	later := time.Now().Add(time.Hour)
	good := SubscriptionQuota{Provider: "claude", Name: "Claude Code", User: "A@x.com", Windows: []QuotaWindow{
		{Name: "5 hours", Used: 40, ResetsAt: &later, Span: 5 * time.Hour},
		{Name: "7 days · Opus", Used: 10, Model: "opus", Span: 7 * 24 * time.Hour},
	}}
	if q := keepLast(good, ""); q.AsOf != nil || q.Windows[0].Used != 40 {
		t.Fatalf("%+v", q)
	}
	restart() // what was read is on disk

	limited := SubscriptionQuota{Provider: "claude", Name: "Claude Code", User: "a@x.com", Windows: []QuotaWindow{},
		Error: errClaudeNotAsked.Error()}
	q := keepLast(limited, "")
	if q.Error != "" || q.AsOf == nil || len(q.Windows) != 2 || q.Windows[0].Used != 40 || q.Windows[1].Model != "opus" || q.Windows[0].Span != 5*time.Hour {
		t.Fatalf("not asked: %+v", q)
	}

	// the same through LoginUsage, which knows the user but not the name
	q = keepLast(SubscriptionQuota{Provider: "claude", Windows: []QuotaWindow{}, Error: "Too Many Requests"}, "a@x.com")
	if q.Error != "" || q.Name != "Claude Code" || q.Windows[0].Used != 40 {
		t.Fatalf("login: %+v", q)
	}

	// a sign-in gone bad is said, not covered up
	if q := keepLast(SubscriptionQuota{Provider: "claude", User: "a@x.com", Error: "Claude Code's sign-in has expired"}, ""); q.Error == "" {
		t.Fatalf("expired: %+v", q)
	}

	// a new reading is used at once
	good.Windows[0].Used = 70
	keepLast(good, "")
	if q := keepLast(limited, ""); q.Windows[0].Used != 70 {
		t.Fatalf("newer: %+v", q)
	}

	// a window that has reset since starts again from nothing
	past := time.Now().Add(-time.Minute)
	good.Windows[0].ResetsAt = &past
	keepLast(good, "")
	if q := keepLast(limited, ""); q.Windows[0].Used != 0 {
		t.Fatalf("reset: %+v", q)
	}
}
