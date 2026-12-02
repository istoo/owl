package provider

import (
	"encoding/json"
	"testing"
	"time"
)

// The time readers read a vendor's epoch, and the merge onto epochWhen
// left each one's answer the same on every listed shape. Where two differ
// (a threshold, a fraction, zero, RFC 3339, Zhipu's own date), the
// difference is the caller's and the row shows it.
func TestTimeReadingShapes(t *testing.T) {
	sec := func(n int64) *time.Time { t := time.Unix(n, 0); return &t }
	ms := func(n int64) *time.Time { t := time.UnixMilli(n); return &t }
	type row struct {
		name string
		v    any
		f    float64 // qoderWhen's input; hasF says it applies
		hasF bool
		// expected; nil is none
		zcode, stepfun, volc, cmd *time.Time
		qoder                     *time.Time
	}
	rfc, err := time.Parse(time.RFC3339, "2026-10-18T12:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	rows := []row{
		{name: "seconds", v: float64(1700000000), f: 1700000000, hasF: true,
			zcode: sec(1700000000), stepfun: sec(1700000000), volc: sec(1700000000), cmd: sec(1700000000), qoder: sec(1700000000)},
		{name: "milliseconds", v: float64(1700000000000), f: 1700000000000, hasF: true,
			zcode: ms(1700000000000), stepfun: ms(1700000000000), volc: ms(1700000000000), cmd: ms(1700000000000), qoder: ms(1700000000000)},
		{name: "rfc3339", v: "2026-10-18T12:00:00Z", volc: &rfc, cmd: &rfc},
		{name: "decimal", v: 1700000000.75, f: 1700000000.75, hasF: true,
			zcode: sec(1700000000), stepfun: sec(1700000000), volc: sec(1700000000),
			cmd: func() *time.Time { return ms(1700000000750) }(), qoder: sec(1700000000)},
		{name: "numeric string", v: "1700000000",
			zcode: sec(1700000000), stepfun: sec(1700000000), volc: sec(1700000000), cmd: sec(1700000000)},
		{name: "zero", v: float64(0), f: 0, hasF: true, qoder: sec(0)},
		{name: "negative", v: float64(-5), f: -5, hasF: true, qoder: sec(-5)},
		{name: "tiny", v: float64(5), f: 5, hasF: true,
			zcode: sec(5), stepfun: sec(5), volc: sec(5), cmd: sec(5), qoder: sec(5)},
		{name: "below 1e11", v: float64(1e11), f: 1e11, hasF: true,
			zcode: sec(1e11), stepfun: sec(1e11), volc: sec(1e11), cmd: sec(1e11), qoder: sec(1e11)},
		{name: "1e12", v: float64(1e12), f: 1e12, hasF: true,
			zcode: sec(1e12), stepfun: sec(1e12), volc: ms(1e12), cmd: ms(1e12), qoder: sec(1e12)},
		{name: "empty", v: ""},
	}
	for _, r := range rows {
		if got := zcodeWhen(r.v); !sameStamp(got, r.zcode) {
			t.Errorf("%s: zcodeWhen = %v, want %v", r.name, got, r.zcode)
		}
		if got, ok := stepfunTime(r.v); !sameStamp(ptrWhen(got, ok), r.stepfun) {
			t.Errorf("%s: stepfunTime = %v %v, want %v", r.name, got, ok, r.stepfun)
		}
		if got := volcTime(r.v); !sameStamp(got, r.volc) {
			t.Errorf("%s: volcTime = %v, want %v", r.name, got, r.volc)
		}
		if got := cmdTime(r.v); !sameStamp(got, r.cmd) {
			t.Errorf("%s: cmdTime = %v, want %v", r.name, got, r.cmd)
		}
		if r.hasF {
			if got := qoderWhen(r.f); !sameStamp(&got, r.qoder) {
				t.Errorf("%s: qoderWhen = %v, want %v", r.name, got, r.qoder)
			}
		}
	}
}

// A value past the threshold in milliseconds is milliseconds, and one
// below it seconds: the crossover moves from 1e11 to 1e12 for Volcengine
// alone, whose seconds and milliseconds are far from it either way.
func TestEpochWhenThresholds(t *testing.T) {
	if got, ok := epochWhen(float64(1e12), 1e12); !ok || !got.Equal(time.Unix(1e12, 0)) {
		t.Errorf("epochWhen(1e12, 1e12) = %v %v, want seconds", got, ok)
	}
	if got, ok := epochWhen(float64(1e12), 1e11); !ok || !got.Equal(time.UnixMilli(1e12)) {
		t.Errorf("epochWhen(1e12, 1e11) = %v %v, want milliseconds", got, ok)
	}
	if got, ok := epochWhen(float64(1e11), 1e11); !ok || !got.Equal(time.Unix(1e11, 0)) {
		t.Errorf("epochWhen(1e11, 1e11) = %v %v, want seconds", got, ok)
	}
	for _, v := range []any{float64(0), float64(-1), ""} {
		if got, ok := epochWhen(v, 1e12); ok {
			t.Errorf("epochWhen(%v) = %v, want none", v, got)
		}
	}
}

// number reads a JSON number, a string of one and a json.Number. The two
// copies it replaced read the first two; no caller of theirs decodes with
// UseNumber, so json.Number is new support and changes no answer.
func TestNumberReadsWhatItsCopiesDid(t *testing.T) {
	cases := []struct {
		in   any
		want float64
		ok   bool
	}{
		{float64(12.5), 12.5, true},
		{" 12.5 ", 12.5, true},
		{"", 0, false},
		{"abc", 0, false},
		{json.Number("12.5"), 12.5, true},
	}
	for _, c := range cases {
		if got, ok := number(c.in); got != c.want || ok != c.ok {
			t.Errorf("number(%#v) = %v %v, want %v %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func ptrWhen(t time.Time, ok bool) *time.Time {
	if !ok {
		return nil
	}
	return &t
}

func sameStamp(got, want *time.Time) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return got.Equal(*want)
}
