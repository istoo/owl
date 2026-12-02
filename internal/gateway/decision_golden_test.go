package gateway

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/provider"
)

// The decision golden is what the three decisions that read a vendor's
// error body gave on every corpus case before the message readers were
// made one. They must give the same after: one reply still rests one
// account or a whole provider, and is still taken for a prompt too long,
// on the same words as before. Display is free to read a better message
// (vendorMessage), but a decision matches vendorMatchText, the reader it
// has always had.
const decisionGoldenPath = "testdata/decision_golden.json"

var updateDecision = flag.Bool("update-decision", false, "rewrite testdata/decision_golden.json from the baseline reader")

type decisionOutcome struct {
	Match         string `json:"match"`
	SaidStatus    int    `json:"saidStatus"`
	SaysLength400 bool   `json:"saysLength400"`
	SaysLength422 bool   `json:"saysLength422"`
	ZCode400      bool   `json:"zcode400"`
	ZCode429      bool   `json:"zcode429"`
}

func TestDecisionsKeepTheirText(t *testing.T) {
	cases := loadCorpus(t)
	zc := candidate{p: provider.PluginForTest("zcode", "zcode"), model: "glm-5.3-Trial"}
	if *updateDecision {
		gold := map[string]decisionOutcome{}
		for _, c := range cases {
			b := []byte(c.Body)
			m := baselineVendorMessage(b)
			gold[c.Name] = decisionOutcome{
				Match:         m,
				SaidStatus:    saidStatus(m),
				SaysLength400: baselineSaysLength(400, b),
				SaysLength422: baselineSaysLength(422, b),
				ZCode400:      baselineZcodeTrialRefused(zc, 400, b),
				ZCode429:      baselineZcodeTrialRefused(zc, 429, b),
			}
		}
		writeDecisionGolden(t, gold)
		return
	}
	want := map[string]decisionOutcome{}
	b, err := os.ReadFile(decisionGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		body := []byte(c.Body)
		m := vendorMatchText(body)
		got := decisionOutcome{
			Match:         m,
			SaidStatus:    vendorMessageStatus(body),
			SaysLength400: saysLength(400, body),
			SaysLength422: saysLength(422, body),
			ZCode400:      zcodeTrialRefused(zc, 400, body),
			ZCode429:      zcodeTrialRefused(zc, 429, body),
		}
		w, ok := want[c.Name]
		if !ok {
			t.Errorf("%s: no golden", c.Name)
			continue
		}
		if got != w {
			t.Errorf("%s: decisions = %+v, want %+v", c.Name, got, w)
		}
	}
}

func writeDecisionGolden(t *testing.T, gold map[string]decisionOutcome) {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(gold); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(decisionGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(decisionGoldenPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// baselineVendorMessage is vendorMessage as it was at 99aa89443, before
// the readers were made one. It is not used by a test run; -update-decision
// uses it to record what the decisions matched then.
func baselineVendorMessage(b []byte) string {
	var e struct {
		Error  json.RawMessage `json:"error"`
		Errors struct {
			Message string `json:"message"`
		} `json:"errors"`
		Code json.RawMessage `json:"code"`
		Msg  string          `json:"msg"`
	}
	if json.Unmarshal(b, &e) == nil && e.Errors.Message != "" {
		return e.Errors.Message
	}
	if json.Unmarshal(b, &e) == nil && len(e.Error) == 0 && e.Msg != "" {
		if code := strings.Trim(string(e.Code), `"`); code != "" && code != "0" && code != "null" {
			return e.Msg + " (" + code + ")"
		}
	}
	if json.Unmarshal(b, &e) == nil && len(e.Error) > 0 {
		var m struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &m) == nil && m.Message != "" {
			return m.Message
		}
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return s
		}
	}
	if said, ok := provider.WebPage(b); ok {
		return said
	}
	return string(b)
}

func baselineSaysLength(status int, body []byte) bool {
	if status != 400 && status != 422 {
		return false
	}
	said := baselineVendorMessage(body)
	return lengthWords.MatchString(said) && !partWords.MatchString(said) && !paceWords.MatchString(said)
}

func baselineZcodeTrialRefused(c candidate, status int, body []byte) bool {
	if c.p.PluginProvider() != "zcode" || !strings.HasSuffix(strings.ToLower(c.model), "-trial") {
		return false
	}
	said := strings.TrimSpace(baselineVendorMessage(body))
	switch status {
	case 400:
		m := zcodeEndedWords.FindStringSubmatch(said)
		return m != nil && strings.EqualFold(m[1], c.model)
	case 429:
		m := zcodeSpentWords.FindStringSubmatch(said)
		return m != nil && strings.EqualFold(m[1]+"-Trial", c.model)
	}
	return false
}
