package textcut

import (
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// The package's tests run in a home of their own, and its source meets the
// per-package checks when they are done (testenv.Main).
func TestMain(m *testing.M) { testenv.Main(m) }
