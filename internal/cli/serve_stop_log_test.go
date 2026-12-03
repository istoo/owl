package cli

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/applog"
)

// A serve that can't bind says why in its own log. Under launchd or a owl
// tui's background serve, stderr is the null device, so main's "owl: …" line
// never reaches serve.log; a service KeepAlive then keeps restarting it with
// no reason written anywhere. The test binary is the serve (its TestMain,
// OWL_CLI_TEST_SERVE), on a port the test holds.
func TestServeStoppedReasonIsInItsLog(t *testing.T) {
	t.Setenv("JOURNAL_STREAM", "")
	_ = os.Remove(applog.ServePath())
	t.Cleanup(func() { os.Remove(applog.ServePath()); os.Remove(applog.ServeOldPath()) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "serve")
	cmd.Env = withoutEnv(os.Environ(), "OWL_ADDR", "OWL_CLI_TEST_SERVE", "JOURNAL_STREAM")
	cmd.Env = append(cmd.Env, "OWL_CLI_TEST_SERVE=1", "OWL_ADDR="+addr)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err == nil {
		t.Fatalf("serve served on a port the test holds; it output: %s", out.String())
	}
	if ctx.Err() != nil {
		t.Fatalf("serve didn't stop: %v; it output: %s", ctx.Err(), out.String())
	}
	got, err := os.ReadFile(applog.ServePath())
	if err != nil {
		t.Fatalf("serve wrote no log: %v; it output: %s", err, out.String())
	}
	if !strings.Contains(string(got), "serve: stopped:") || !strings.Contains(string(got), addr) {
		t.Errorf("serve.log has no exit reason on %s:\n%s", addr, got)
	}
	// the banner a service's stdio would lose is in it too
	if !strings.Contains(string(got), "serve: gateway on") {
		t.Errorf("serve.log has no listening address:\n%s", got)
	}
}

// withoutEnv is env without the named variables.
func withoutEnv(env []string, names ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		drop := false
		for _, n := range names {
			if k == n {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}
