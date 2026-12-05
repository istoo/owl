package gateway

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// zzProbeStallThenDropped: the first and third tries never take the body
// (the stall ends them); the second ends as the dropped connection's does.
type zzProbeStallThenDropped struct{ calls atomic.Int32 }

func (f *zzProbeStallThenDropped) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.calls.Add(1) == 2 {
		return nil, fmt.Errorf(`Post %q: %w`, r.URL, io.ErrUnexpectedEOF)
	}
	if _, err := r.Body.Read(make([]byte, 1)); err != nil {
		return nil, err
	}
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestZZProbeStallRetryOnDroppedConnectionEnds(t *testing.T) {
	was := bodyStall
	bodyStall = 20 * time.Millisecond
	t.Cleanup(func() { bodyStall = was })
	f := &zzProbeStallThenDropped{}
	req, err := http.NewRequest(http.MethodPost, "https://vendor.invalid/x", bytes.NewReader(bytes.Repeat([]byte("a"), 1<<10)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = stallGuard{f}.RoundTrip(req)
	if err == nil || !strings.Contains(err.Error(), stalledWords) {
		t.Fatalf("error = %v; want one saying %q", err, stalledWords)
	}
	if n := f.calls.Load(); n != 3 {
		t.Fatalf("tries = %d; want 3 (the stall, the dropped connection's end, the stall)", n)
	}
}

// zzProbeStallThenWrittenEOF: the first try stalls; the second takes the
// whole body, tells the trace the request went out, and then ends with
// unexpected EOF. The vendor may have that request: it is never sent again.
type zzProbeStallThenWrittenEOF struct{ calls atomic.Int32 }

func (f *zzProbeStallThenWrittenEOF) RoundTrip(r *http.Request) (*http.Response, error) {
	if f.calls.Add(1) == 1 {
		if _, err := r.Body.Read(make([]byte, 1)); err != nil {
			return nil, err
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return nil, err
	}
	r.Body.Close()
	if tr := httptrace.ContextClientTrace(r.Context()); tr != nil && tr.WroteRequest != nil {
		tr.WroteRequest(httptrace.WroteRequestInfo{})
	}
	return nil, fmt.Errorf(`Post %q: %w`, r.URL, io.ErrUnexpectedEOF)
}

func TestZZProbeWrittenRequestIsNotSentAgain(t *testing.T) {
	was := bodyStall
	bodyStall = 20 * time.Millisecond
	t.Cleanup(func() { bodyStall = was })
	f := &zzProbeStallThenWrittenEOF{}
	req, err := http.NewRequest(http.MethodPost, "https://vendor.invalid/x", bytes.NewReader(bytes.Repeat([]byte("a"), 1<<10)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = stallGuard{f}.RoundTrip(req)
	if err == nil {
		t.Fatal("no error; want the written try's end")
	}
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("tries = %d; want 2: a try whose whole request went out is not sent again", n)
	}
}
