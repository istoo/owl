package gui

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/istoo/owl/internal/gateway"
	"github.com/istoo/owl/internal/gwaddr"
)

// resetSkew forgets what the tests' fakes left of another owl seen
// serving the gateway (set by gateway_skew_test.go).
var resetSkew = func() {}

// skewHome gives the test a home of its own, this owl the version mine
// and the app's handover host, and stops the gateway it comes to serve
// when it ends. The gateway's address is set by the test once its fake
// owl has picked one (startFakeOwl).
func skewHome(t *testing.T, mine string) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	was, wasHost := gwaddr.Version, handoverHost.Load()
	gwaddr.Version = mine
	handoverHost.Store(true)
	served.Store(nil)
	resetSkew()
	waits := []*time.Duration{&quitWait, &killWait, &startWait}
	olds := []time.Duration{quitWait, killWait, startWait}
	quitWait, killWait, startWait = 3*time.Second, 2*time.Second, 5*time.Second
	t.Cleanup(func() {
		gatewayMu.Lock()
		if served.Load() != nil && servedRun.stop != nil {
			servedRun.stop()
			<-servedRun.done
		}
		served.Store(nil)
		gatewayMu.Unlock()
		gwaddr.Version = was
		handoverHost.Store(wasHost)
		for i, w := range waits {
			*w = olds[i]
		}
		resetSkew()
	})
}

// startFakeOwl runs the test binary, named owl, as another owl of version
// v on a port the OS picks, started as serves says, and gives the address
// it listened on. The caller sets OWL_ADDR to that address before
// awaitFakeOwl, which asks it who serves the gateway.
func startFakeOwl(t *testing.T, v, serves string) (fakeOwl, string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "owl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	if runtime.GOOS == "windows" || os.Link(self, bin) != nil {
		b, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bin, b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return launchFakeOwl(t, bin, "OWL_TEST_FAKE_VERSION="+v, "OWL_TEST_FAKE_SERVES="+serves)
}

// fakeOwl is a running copy of the test binary serving as another owl.
type fakeOwl struct {
	cmd   *exec.Cmd
	ended chan struct{} // closed once it has ended
	out   *bytes.Buffer // what it wrote; read only after ended
}

// fakeOwlAddrFile names the file a fake owl writes the address it
// listened on to before it serves, so a test can give it :0 and learn the
// port from there.
const fakeOwlAddrFile = "OWL_TEST_FAKE_ADDR_FILE"

// launchFakeOwl starts bin, a copy of the test binary, with env added, on
// a port the OS picks, and ends it with the test. It returns the fake and
// the address it listened on. The fake picks the port itself: one freed
// by freePort and bound by the child later goes to another package's
// listen on :0 in between, which made the fake end before it answered
// (#54) and the second fake of a test end as well (#40). What it writes
// is kept, so a copy that ends before it answers says why.
func launchFakeOwl(t *testing.T, bin string, env ...string) (fakeOwl, string) {
	t.Helper()
	addrFile := filepath.Join(t.TempDir(), "addr")
	f := fakeOwl{cmd: exec.Command(bin, "-test.run=^$"), ended: make(chan struct{}), out: new(bytes.Buffer)}
	f.cmd.Env = append(os.Environ(), env...)
	f.cmd.Env = append(f.cmd.Env, "OWL_TEST_FAKE_GATEWAY=127.0.0.1:0", fakeOwlAddrFile+"="+addrFile)
	f.cmd.Stdout, f.cmd.Stderr = f.out, f.out
	if err := f.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { f.cmd.Wait(); close(f.ended) }()
	t.Cleanup(func() { f.cmd.Process.Kill(); <-f.ended })
	return f, awaitFakeOwlAddr(t, f, addrFile)
}

// awaitFakeOwlAddr waits for a fake owl to write the address it listened
// on, and fails with its output when it ends first.
func awaitFakeOwlAddr(t *testing.T, f fakeOwl, path string) string {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(b)) > 0 {
			return string(bytes.TrimSpace(b))
		}
		select {
		case <-f.ended:
			t.Fatalf("the fake owl ended before it listened (exit %d): %s", f.cmd.ProcessState.ExitCode(), f.out)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the fake owl didn't listen in a minute")
		}
	}
}

// awaitFakeOwl waits for a fake owl (a copy of the test binary) to serve the
// gateway at version v. Started under a loaded machine's full suite, the copy
// took longer than a fixed 10s to answer (TestGatewayFixQuitsOnlyAOwl): it is
// waited on while it runs, and one that has ended fails at once.
func awaitFakeOwl(t *testing.T, name, v string, f fakeOwl) {
	t.Helper()
	for deadline := time.Now().Add(time.Minute); gateway.ServedBy().Version != v; time.Sleep(50 * time.Millisecond) {
		select {
		case <-f.ended:
			t.Fatalf("%s ended before it answered (exit %d): %s", name, f.cmd.ProcessState.ExitCode(), f.out)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s didn't answer in a minute", name)
		}
	}
}

// A fake owl starts on a port the OS picks for it, so the port freePort
// gave back being taken at once by another package's listen on :0 can't
// stop it. A start that frees a port and binds it later loses it in
// between: this takes every port freePort returns, and the fake that
// would use one ends before it answers (#54, #40).
func TestFakeOwlKeepsThePortItPicked(t *testing.T) {
	var taken net.Listener
	freePortTaken = func(port int) {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			taken = ln
		}
	}
	t.Cleanup(func() {
		freePortTaken = nil
		if taken != nil {
			taken.Close()
		}
	})
	f, addr := startFakeOwl(t, "0.1.550", "app")
	t.Setenv("OWL_ADDR", addr)
	awaitFakeOwl(t, "the fake owl", "0.1.550", f)
	if taken != nil {
		t.Fatalf("freePort's %s was taken, and the fake owl still used it", taken.Addr())
	}
}

// matrix0487 on Discord: after an update the app kept the gateway an older
// copy of it served, said so nowhere but the Gateway page, and pi got 404
// for a model the newer app had written it. Now the app takes the gateway
// over from its older copy by itself, once that one has no request in
// flight: an agent's stream through it runs to its end, and then this one
// serves the gateway.
func TestAppReplacesItsOlderGatewayOnceIdle(t *testing.T) {
	skewHome(t, "0.1.2500")
	f, addr := startFakeOwl(t, "0.1.2400", "app")
	t.Setenv("OWL_ADDR", addr)
	awaitFakeOwl(t, "the fake owl 0.1.2400", "0.1.2400", f)
	ended := f.ended

	// an agent's reply streaming through the older one
	lines := make(chan int, 1)
	go func() {
		res, err := http.Get("http://" + addr + "/stream")
		if err != nil {
			lines <- -1
			return
		}
		defer res.Body.Close()
		n := 0
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if strings.HasPrefix(sc.Text(), "line ") {
				n++
			}
		}
		lines <- n
	}()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if res, err := http.Get("http://" + addr + "/v1/owl/concurrency"); err == nil {
			b, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if strings.Contains(string(b), `"requests":1,`) {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("the stream never started")
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go watchGateway(ctx, 100*time.Millisecond)

	// while it streams, it is left serving
	select {
	case n := <-lines:
		if n != 20 {
			t.Fatalf("the stream through the older owl was cut at %d lines of 20", n)
		}
	case <-ended:
		t.Fatal("the older owl was quit with a request in flight")
	case <-time.After(15 * time.Second):
		t.Fatal("the stream never ended")
	}

	// then it is quit, and this one serves the gateway
	select {
	case <-ended:
	case <-time.After(15 * time.Second):
		t.Fatal("the older copy of the app still serves the gateway")
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if served.Load() != nil && gateway.ServedBy().Version == "0.1.2500" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not served here after the older one quit: %+v", gateway.ServedBy())
		}
	}
}
