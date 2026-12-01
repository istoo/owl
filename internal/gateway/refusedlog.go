package gateway

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"time"
)

// refusedLogEvery is how often one refusal is logged at most: the same
// source asking the same path for the same reason, as failedCallLine
// keeps a failure.
const refusedLogEvery = time.Minute

var refusedLog = repeatLog{every: refusedLogEvery, most: 256}

// logRefused is the app.log line of a request owl turned away: what it
// asked, where from and why. A source that asks again for the same reason
// within refusedLogEvery is counted, not logged again, so a client in a
// loop (or a network scanning owl) can't fill app.log and push the useful
// history out of its rotation. The count follows on the next line kept.
//
// from names where the request came from as the reason judges it: the
// peer's address, or the page an Origin names. why is the reason as the
// caller words it.
func logRefused(r *http.Request, from, why string) {
	logRefusedAt(r, from, why, time.Now())
}

// logRefusedAt is logRefused with the clock given, for tests.
func logRefusedAt(r *http.Request, from, why string, now time.Time) {
	key := from + "|" + r.Method + "|" + r.URL.Path + "|" + why
	skipped, ok := refusedLog.allow(key, now)
	if !ok {
		return
	}
	line := fmt.Sprintf("refused %s %s from %s: %s", r.Method, r.URL.Path, from, why)
	if skipped > 0 {
		line += fmt.Sprintf(" (and %d times more like it since the last line)", skipped)
	}
	log.Print(line)
}

// refusalSource is r's peer as a refusal names it: its address without the
// port, so one client's reconnections share a line. "" when the request
// carries no usable address.
func refusalSource(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
