package keychain

import (
	"os"
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// TestMain keeps the tests off the real home and the real keychain's
// folders, and runs the per-package checks.
func TestMain(m *testing.M) { os.Exit(testenv.Run(m)) }
