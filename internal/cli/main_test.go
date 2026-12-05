package cli

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/dialguard"
	"github.com/istoo/owl/internal/testenv"
)

// The tests run in a home of their own, never the user's real files, and
// off the network (testenv.RunIn installs testenv.Offline): the plugin
// tests start plugin hosts, and a host started in a home without a
// models.dev catalog fetched the real one for up to 30s (#1922).
//
// With OWL_CLI_TEST_SERVE set, inside a test's sandbox, the test binary
// is `owl serve` of a released version (serve_update_test.go).
func TestMain(m *testing.M) {
	if os.Getenv("OWL_CLI_TEST_SERVE") != "" {
		if os.Getenv(testenv.Marker) == "" {
			os.Exit(2)
		}
		testenv.Offline()
		version = "0.1.9999"
		if err := serve(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(testenv.Run(m))
}

// A package's tests start off the network without calling Offline itself:
// RunIn installs the guard before the tests. This fails, without dialing
// anything, when that default is taken away.
func TestPackageStartsOffline(t *testing.T) {
	if !dialguard.On() {
		t.Fatal("no dial guard: the package's tests may reach the network")
	}
	if err := dialguard.Check("models.dev:443"); err == nil {
		t.Fatal("models.dev is allowed: the package's tests may reach the network")
	}
}

// A host start's models.dev fetch is refused at once, never sent (#1922).
func TestStaysOffTheNetwork(t *testing.T) {
	resp, err := http.Get("https://models.dev/api.json")
	if err == nil {
		resp.Body.Close()
		t.Fatalf("models.dev answered %s: the package's tests reach the network", resp.Status)
	}
	if !strings.Contains(err.Error(), "tests stay off the network") {
		t.Fatalf("models.dev: %v, not testenv's refusal", err)
	}
}
