package netproxy

import (
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// The tests run in a home of their own, never the user's real files.
//
// They also ask for the network: this package's subject is the machine's
// system proxy, and the default guard makes System() return none, so a
// test holding a system read would wait for an answer the guard never asks
// for. The package's own requests are served on loopback and readSystem is
// swapped for a fake; the guard itself is tested in system_guard_*_test.go,
// which installs one on purpose.
func TestMain(m *testing.M) {
	testenv.AllowNetwork("netproxy tests the machine's system proxy, which Offline hides; requests are served on loopback and readSystem is swapped")
	testenv.Main(m)
}
