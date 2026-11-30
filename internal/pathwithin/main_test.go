package pathwithin_test

import (
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// The tests run in a home of their own, never the user's real files.
// This file is the external test package: testenv imports pathwithin, so
// a same-package test importing testenv would be a cycle.
func TestMain(m *testing.M) { testenv.Main(m) }
