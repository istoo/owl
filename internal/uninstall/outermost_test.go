package uninstall

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/istoo/owl/internal/pathwithin"
)

// A folder inside another of the list goes with it, and two spellings of
// one folder are one: before, on a disk that ignores case, each read as
// inside the other and both were dropped, so neither was removed.
func TestOutermostKeepsOneOfEachFolder(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "x")
	a, inner, other := filepath.Join(root, "owl"), filepath.Join(root, "owl", "cache"), filepath.Join(root, "other")
	if got := outermost([]string{a, inner, other}); !slices.Equal(got, []string{a, other}) {
		t.Fatalf("outermost = %v, want %v", got, []string{a, other})
	}
	if got := outermost([]string{inner, a}); !slices.Equal(got, []string{a}) {
		t.Fatalf("outermost of a folder after one inside it = %v, want %v", got, []string{a})
	}
	upper := filepath.Join(root, "OWL")
	if !pathwithin.Within(upper, a) {
		t.Skip("this system compares paths with case")
	}
	if got := outermost([]string{a, upper}); !slices.Equal(got, []string{a}) {
		t.Fatalf("two spellings of one folder: outermost = %v, want %v", got, []string{a})
	}
}
