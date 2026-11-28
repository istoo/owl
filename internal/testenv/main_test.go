package testenv

import (
	"fmt"
	"os"
	"testing"
)

// This package's tests run without the machine's proxy variables too:
// Offline's guard sits below the proxy hop, so one standing on loopback
// carries a refused host for real, and TestOffline then answers
// models.dev through it.
func TestMain(m *testing.M) {
	ClearProxy()
	code := m.Run()
	// This package's tests make their own homes; it still meets the same
	// per-package checks as a package that goes through Run.
	if err := CheckHere(); err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		code = 1
	}
	os.Exit(code)
}
