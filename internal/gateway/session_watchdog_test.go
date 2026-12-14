package gateway

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/usage"
)

func TestSessionWatchdogStopsOverCapSession(t *testing.T) {
	resetSessionWatch()
	t.Cleanup(resetSessionWatch)

	if err := settings.Save(settings.Settings{SessionCostCap: 0.05}); err != nil {
		t.Fatal(err)
	}
	var alerts []string
	restore := SetSessionWatchAlert(func(kind string, st SessionWatchState) {
		alerts = append(alerts, kind+":"+st.Session)
	})
	t.Cleanup(restore)

	// Record a priced call that pushes the session over $0.05.
	ownCost := 0.08
	watchSessionUsage(usage.Record{
		Time:     time.Now(),
		Session:  "ses_runaway_1",
		Agent:    "claude",
		Provider: "anthropic",
		Model:    "claude-sonnet-4-5",
		Input:    50000,
		Output:   10000,
		OwnCost:  &ownCost,
	})

	s := &Server{}
	body := []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"keep going"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req.Header.Set(SessionHeader, "ses_runaway_1")
	rec := httptest.NewRecorder()

	if !s.stoppedSessionCostCap(rec, req, provider.Anthropic, body, settings.Shared().SessionCostCap) {
		t.Fatal("expected over-cap session to be intercepted")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 local notice", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "session cost cap") {
		t.Fatalf("body = %q, want session cost cap notice", rec.Body.String())
	}
	if len(alerts) != 1 || alerts[0] != "cost_cap:ses_runaway_1" {
		t.Fatalf("alerts = %v, want [cost_cap:ses_runaway_1]", alerts)
	}

	// Another session under cap passes through untouched.
	req2 := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req2.Header.Set(SessionHeader, "ses_clean_2")
	rec2 := httptest.NewRecorder()
	if s.stoppedSessionCostCap(rec2, req2, provider.Anthropic, body, settings.Shared().SessionCostCap) {
		t.Fatal("unexpected cap on fresh session")
	}
}

func TestSessionWatchdogDetectsPromptCacheCollapse(t *testing.T) {
	resetSessionWatch()
	t.Cleanup(resetSessionWatch)

	if err := settings.Save(settings.Settings{SessionCacheDropAlert: true}); err != nil {
		t.Fatal(err)
	}
	var alerts []SessionWatchState
	restore := SetSessionWatchAlert(func(kind string, st SessionWatchState) {
		if kind == "cache_collapse" {
			alerts = append(alerts, st)
		}
	})
	t.Cleanup(restore)

	now := time.Now()
	// Two warm turns (>= 40% cache read on >= 4k total input).
	for i := 0; i < 2; i++ {
		watchSessionUsage(usage.Record{
			Time:      now.Add(time.Duration(i) * time.Second),
			Session:   "ses_cache_1",
			Agent:     "codex",
			Input:     2000,
			CacheRead: 8000,
		})
	}
	if len(alerts) != 0 {
		t.Fatalf("unexpected alert during warm turns: %+v", alerts)
	}
	// Two consecutive cold turns (<= 10% cache read on >= 4k total input).
	for i := 2; i < 4; i++ {
		watchSessionUsage(usage.Record{
			Time:      now.Add(time.Duration(i) * time.Second),
			Session:   "ses_cache_1",
			Agent:     "codex",
			Input:     9800,
			CacheRead: 200,
		})
	}
	if len(alerts) != 1 {
		t.Fatalf("alerts = %d, want 1 cache_collapse alert", len(alerts))
	}
	if !alerts[0].CacheCollapsed || alerts[0].CacheDrops != 1 || alerts[0].PeakHitRate < 0.79 {
		t.Fatalf("alert state = %+v, want collapsed with peak ~0.80", alerts[0])
	}
}

func TestSessionWatchdogCacheCollapseNeedsConsecutiveColdTurns(t *testing.T) {
	resetSessionWatch()
	t.Cleanup(resetSessionWatch)

	if err := settings.Save(settings.Settings{SessionCacheDropAlert: true}); err != nil {
		t.Fatal(err)
	}
	var alerts []SessionWatchState
	restore := SetSessionWatchAlert(func(kind string, st SessionWatchState) {
		if kind == "cache_collapse" {
			alerts = append(alerts, st)
		}
	})
	t.Cleanup(restore)

	now := time.Now()
	turn := func(i, input, cacheRead int) {
		watchSessionUsage(usage.Record{
			Time:      now.Add(time.Duration(i) * time.Second),
			Session:   "ses_cache_recover",
			Agent:     "codex",
			Input:     input,
			CacheRead: cacheRead,
		})
	}
	// Two warm turns (80% on 10k tokens).
	turn(0, 2000, 8000)
	turn(1, 2000, 8000)
	// Cold (2%), then a measured turn between the floors (25%), then cold
	// again (2%): the cold turns are not consecutive, so no alert.
	turn(2, 9800, 200)
	turn(3, 7500, 2500)
	turn(4, 9800, 200)
	if len(alerts) != 0 {
		t.Fatalf("alerts = %d after cold-middle-cold, want 0 (not consecutive)", len(alerts))
	}

	// The cold run that begins at turn 4 alerts once another measured turn
	// is cold too: two consecutive cold turns still warn.
	turn(5, 9800, 200)
	turn(6, 9800, 200)
	if len(alerts) != 1 {
		t.Fatalf("alerts = %d after consecutively cold turns, want 1", len(alerts))
	}
}

func TestSessionWatchdogCounts1hCacheWriteAndResetsCapWhenRaised(t *testing.T) {
	resetSessionWatch()
	t.Cleanup(resetSessionWatch)

	if err := settings.Save(settings.Settings{SessionCacheDropAlert: true}); err != nil {
		t.Fatal(err)
	}
	var alerts []string
	restore := SetSessionWatchAlert(func(kind string, st SessionWatchState) {
		alerts = append(alerts, kind+":"+st.Session)
	})
	t.Cleanup(restore)

	now := time.Now()
	// 1h cache write of 9000 tokens + 1000 input + 1000 cache read = 11000 totalIn (hitRate ~9.1%),
	// NOT 2000 totalIn (which would falsely report 50% hitRate and skip the >=4000 threshold).
	watchSessionUsage(usage.Record{
		Time:         now,
		Session:      "ses_1h_cache",
		Agent:        "claude",
		Input:        1000,
		CacheRead:    1000,
		CacheWrite1h: 9000,
	})
	var gotHit float64
	for _, st := range SessionWatchSnapshot() {
		if st.Session == "ses_1h_cache" {
			gotHit = st.LastHitRate
		}
	}
	if gotHit > 0.15 {
		t.Fatalf("LastHitRate = %.2f, want ~0.09 (must include CacheWrite1h in totalIn)", gotHit)
	}

	// Trip cap at $0.05, raise cap to $0.20 (must clear Capped), then spend past $0.20 (must alert again).
	cost1 := 0.08
	watchSessionUsage(usage.Record{Time: now, Session: "ses_cap_reset", Agent: "claude", OwnCost: &cost1})
	s := &Server{}
	body := []byte(`{"model":"claude-opus-4-6","messages":[{"role":"user","content":"hi"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req.Header.Set(SessionHeader, "ses_cap_reset")

	if !s.stoppedSessionCostCap(httptest.NewRecorder(), req, provider.Anthropic, body, 0.05) {
		t.Fatal("expected first cap trip at $0.05")
	}
	if s.stoppedSessionCostCap(httptest.NewRecorder(), req, provider.Anthropic, body, 0.20) {
		t.Fatal("expected raised cap $0.20 to let session proceed")
	}
	for _, st := range SessionWatchSnapshot() {
		if st.Session == "ses_cap_reset" && st.Capped {
			t.Fatal("Capped stayed true after raising cap above spend")
		}
	}
	cost2 := 0.15
	watchSessionUsage(usage.Record{Time: now.Add(time.Second), Session: "ses_cap_reset", Agent: "claude", OwnCost: &cost2})
	if !s.stoppedSessionCostCap(httptest.NewRecorder(), req, provider.Anthropic, body, 0.20) {
		t.Fatal("expected second cap trip at $0.20")
	}
	capAlerts := 0
	for _, a := range alerts {
		if a == "cost_cap:ses_cap_reset" {
			capAlerts++
		}
	}
	if capAlerts != 2 {
		t.Fatalf("cost_cap alerts = %d, want 2 after cap raise and re-trip", capAlerts)
	}
}
