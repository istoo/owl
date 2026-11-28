package agentenv_test

import (
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// testenv imports agentenv, so agentenv's own tests can't import testenv in
// package agentenv. This external test package gives the whole test binary,
// its internal tests included, the same home and per-package checks.
func TestMain(m *testing.M) { testenv.Main(m) }
