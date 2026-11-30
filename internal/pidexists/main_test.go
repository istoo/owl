package pidexists

import (
	"testing"

	"github.com/istoo/owl/internal/testenv"
)

// The package's tests run in a home of their own, never the user's.
func TestMain(m *testing.M) { testenv.Main(m) }
