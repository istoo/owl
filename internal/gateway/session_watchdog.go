package gateway

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/istoo/owl/internal/provider"
	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/usage"
)

// Session watchdog: guards unattended coding-agent runs against two failure
// modes that single-turn checks miss:
//   1. Session cost runaway (Settings.SessionCostCap): once a single session's
//      accumulated USD cost reaches the cap, subsequent turns are answered
//      locally by owl before reaching any upstream model.
//   2. Prompt-cache hit collapse (Settings.SessionCacheDropAlert): when a
//      session that previously had strong prompt-cache hits (>= 40% across
//      >= 2 turns with >= 4k input tokens) suddenly drops below 10% for two
//      consecutive turns, owl records an alert (and logs once per collapse)
//      so the user catches accidental context truncation or header drift.

const (
	sessionWatchMaxEntries = 512
	sessionWatchIdleTTL    = 6 * time.Hour

	cacheWarmMinTokens = 4000
	cacheWarmHitFloor  = 0.40
	cacheColdHitCeil   = 0.10
	cacheColdStreak    = 2
	sessionCapWho      = "Session cost cap"
)

// SessionWatchState summarizes a tracked session's spend and cache health.
type SessionWatchState struct {
	Session        string    `json:"session"`
	Agent          string    `json:"agent,omitempty"`
	Turns          int       `json:"turns"`
	CostUSD        float64   `json:"costUSD"`
	LastHitRate    float64   `json:"lastHitRate"`
	PeakHitRate    float64   `json:"peakHitRate"`
	CacheCollapsed bool      `json:"cacheCollapsed,omitempty"`
	CacheDrops     int       `json:"cacheDrops,omitempty"`
	Capped         bool      `json:"capped,omitempty"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type sessionWatchEntry struct {
	state      SessionWatchState
	warmTurns  int
	coldStreak int
	warnedDrop bool
}

var sessionWatch struct {
	mu      sync.Mutex
	entries map[string]*sessionWatchEntry
	// onAlert is an optional hook (e.g. desktop notifications or tests) called
	// when a session triggers a cache collapse or cost cap.
	onAlert func(kind string, st SessionWatchState)
}

func resetSessionWatch() {
	sessionWatch.mu.Lock()
	sessionWatch.entries = nil
	sessionWatch.mu.Unlock()
}

// SetSessionWatchAlert installs an optional callback for watchdog alerts.
func SetSessionWatchAlert(fn func(kind string, st SessionWatchState)) func() {
	sessionWatch.mu.Lock()
	prev := sessionWatch.onAlert
	sessionWatch.onAlert = fn
	sessionWatch.mu.Unlock()
	return func() {
		sessionWatch.mu.Lock()
		sessionWatch.onAlert = prev
		sessionWatch.mu.Unlock()
	}
}

// SessionWatchSnapshot returns a copy of currently tracked sessions.
func SessionWatchSnapshot() []SessionWatchState {
	sessionWatch.mu.Lock()
	defer sessionWatch.mu.Unlock()
	out := make([]SessionWatchState, 0, len(sessionWatch.entries))
	for _, e := range sessionWatch.entries {
		out = append(out, e.state)
	}
	return out
}

func watchSessionUsage(rec usage.Record) {
	sid := strings.TrimSpace(rec.Session)
	if sid == "" || rec.IsProbe() || rec.IsRejected() {
		return
	}
	var usd float64
	if rec.OwnCost != nil {
		usd = *rec.OwnCost
	} else {
		coster := usage.NewCoster()
		if c, priced := coster(rec); priced {
			usd = c
		}
	}
	totalIn := rec.Input + rec.CacheRead + rec.CacheWrite + rec.CacheWrite1h
	var hitRate float64
	if totalIn > 0 {
		hitRate = float64(rec.CacheRead) / float64(totalIn)
	}
	now := rec.Time
	if now.IsZero() {
		now = time.Now()
	}

	var alertKind string
	var alertState SessionWatchState
	var alertFn func(string, SessionWatchState)

	sessionWatch.mu.Lock()
	if sessionWatch.entries == nil {
		sessionWatch.entries = map[string]*sessionWatchEntry{}
	}
	pruneSessionWatchLocked(now)
	e := sessionWatch.entries[sid]
	if e == nil {
		e = &sessionWatchEntry{state: SessionWatchState{Session: sid, Agent: rec.Agent}}
		sessionWatch.entries[sid] = e
	}
	if e.state.Agent == "" && rec.Agent != "" {
		e.state.Agent = rec.Agent
	}
	e.state.Turns++
	e.state.CostUSD += usd
	e.state.LastHitRate = hitRate
	if hitRate > e.state.PeakHitRate {
		e.state.PeakHitRate = hitRate
	}
	e.state.UpdatedAt = now

	if totalIn >= cacheWarmMinTokens {
		if hitRate >= cacheWarmHitFloor {
			e.warmTurns++
			e.coldStreak = 0
			e.state.CacheCollapsed = false
			e.warnedDrop = false
		} else if e.warmTurns >= 2 && hitRate <= cacheColdHitCeil {
			e.coldStreak++
			if e.coldStreak >= cacheColdStreak && !e.warnedDrop {
				e.warnedDrop = true
				e.state.CacheCollapsed = true
				e.state.CacheDrops++
				if settings.Shared().SessionCacheDropAlert {
					alertKind = "cache_collapse"
					alertState = e.state
					alertFn = sessionWatch.onAlert
				}
			}
		} else {
			// A measured turn between the floors is neither warm nor cold:
			// it breaks the run, so a collapse alert means consecutive cold
			// turns, not two cold turns with a recovered one between them.
			e.coldStreak = 0
		}
	}
	sessionWatch.mu.Unlock()

	if alertKind == "cache_collapse" {
		log.Printf("gateway: session %s prompt cache collapsed (hit=%.0f%%, peak=%.0f%%, turns=%d)", sid, alertState.LastHitRate*100, alertState.PeakHitRate*100, alertState.Turns)
		if alertFn != nil {
			alertFn(alertKind, alertState)
		}
	}
}

func pruneSessionWatchLocked(now time.Time) {
	if len(sessionWatch.entries) < sessionWatchMaxEntries {
		return
	}
	for k, e := range sessionWatch.entries {
		if now.Sub(e.state.UpdatedAt) > sessionWatchIdleTTL {
			delete(sessionWatch.entries, k)
		}
	}
	if len(sessionWatch.entries) < sessionWatchMaxEntries {
		return
	}
	// Evict oldest entry when still full.
	var oldestKey string
	var oldestTime time.Time
	for k, e := range sessionWatch.entries {
		if oldestKey == "" || e.state.UpdatedAt.Before(oldestTime) {
			oldestKey, oldestTime = k, e.state.UpdatedAt
		}
	}
	if oldestKey != "" {
		delete(sessionWatch.entries, oldestKey)
	}
}

// stoppedSessionCostCap intercepts a turn when its session has reached the
// configured USD cost ceiling (either global SessionCostCap or a project cap).
func (s *Server) stoppedSessionCostCap(w http.ResponseWriter, r *http.Request, from provider.Protocol, body []byte, capUSD float64) bool {
	if capUSD <= 0 {
		return false
	}
	sid := strings.TrimSpace(sessionOf(r.Header))
	if sid == "" {
		return false
	}
	var spent float64
	var turns int
	var alertState SessionWatchState
	var alertFn func(string, SessionWatchState)
	var firstTrip bool

	sessionWatch.mu.Lock()
	if e := sessionWatch.entries[sid]; e != nil {
		spent = e.state.CostUSD
		turns = e.state.Turns
		if spent >= capUSD {
			if !e.state.Capped {
				e.state.Capped = true
				firstTrip = true
				alertState = e.state
				alertFn = sessionWatch.onAlert
			}
		} else if e.state.Capped {
			e.state.Capped = false
		}
	}
	sessionWatch.mu.Unlock()

	if spent < capUSD {
		return false
	}
	if firstTrip {
		log.Printf("gateway: session %s reached cost cap ($%.2f >= $%.2f after %d turns)", sid, spent, capUSD, turns)
		if alertFn != nil {
			alertFn("cost_cap", alertState)
		}
	}
	req, err := parse(from, tailOf(from, body))
	if err != nil {
		req = &Request{Model: modelOf(body), Stream: streamOf(body)}
	}
	why := fmt.Sprintf("session cost cap: session spent $%.2f (cap $%.2f across %d turns); answered by owl, sent nowhere", spent, capUSD, turns)
	lang := conversationLang(from, body)
	notice := sessionCapNotice(lang, spent, capUSD, turns)
	s.answeredHere(r, from, body, sessionCapWho, why, func() {
		writeLocalText(w, from, req, notice)
	})
	return true
}

func sessionCapNotice(lang string, spent, capUSD float64, turns int) string {
	switch lang {
	case langZH:
		return fmt.Sprintf("这一轮在发给模型之前已被停止：当前会话已花费约 $%.2f（共 %d 轮），达到设定的单会话费用上限 $%.2f。请在 Owl 设置或项目策略中调高上限，或新开一个会话继续。", spent, turns, capUSD)
	case langZHTW:
		return fmt.Sprintf("這一輪在送給模型之前已被停止：目前工作階段已花費約 $%.2f（共 %d 輪），達到設定的單一工作階段費用上限 $%.2f。請在 Owl 設定或專案策略中調高上限，或開啟新工作階段繼續。", spent, turns, capUSD)
	case langJA:
		return fmt.Sprintf("このターンはモデルに送る前に止めました：このセッションの推定コストが $%.2f（%d ターン）に達し、設定されたセッション上限 $%.2f を超えました。Owl の設定で上限を引き上げるか、新しいセッションを開始してください。", spent, turns, capUSD)
	case langDE:
		return fmt.Sprintf("Dieser Zug wurde angehalten, bevor er das Modell erreichte: Diese Sitzung hat geschätzt $%.2f (%d Züge) verbraucht und das Sitzungslimit von $%.2f erreicht. Erhöhe das Limit in den Owl-Einstellungen oder starte eine neue Sitzung.", spent, turns, capUSD)
	default:
		return fmt.Sprintf("This turn was stopped before it reached the model: this session has spent an estimated $%.2f across %d turns, reaching the configured session cost cap of $%.2f. Raise the cap in Owl settings (or project policy) or start a new session to continue.", spent, turns, capUSD)
	}
}
