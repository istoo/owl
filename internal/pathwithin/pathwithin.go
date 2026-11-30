// Package pathwithin is whether one path is a folder or lies inside it.
// It is the one lexical containment check: paths are cleaned, compared at
// a folder-name boundary, without case on the systems whose file systems
// ignore it, and never by a raw prefix. A check that has to follow links
// resolves both paths first and calls this with the real ones.
package pathwithin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// foldCase is whether paths are compared without case: Windows's own
// file systems ignore it and a Mac's do by default. A variable, so tests
// can try both.
var foldCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// Within reports whether p is dir itself or a folder inside it. The
// comparison is lexical and at a folder-name boundary: "/a/bc" is not in
// "/a/b" and "/a/b" is not in "/a/bc". Both paths are cleaned first, so
// "/a/b/" and "/a/./b" are the same folder. Case is ignored on Windows
// and macOS; on a case-sensitive volume those spellings are different
// folders, and there the comparison is exact. An empty path is in
// nothing. Both must be whole paths, or both relative to the working
// folder.
//
// It holds no bytes of its own: the checks run on every file of a
// listing and on a poll's every reply, so a string prefix and a
// separator, not filepath.Rel's fresh path or a lowercased copy, do the
// work.
func Within(p, dir string) bool { return within(p, dir, foldCase) }

// WithinFold is Within with case ignored on every system: for paths that
// are Windows' wherever owl reads them (a winget install's folder, a
// Windows download folder), judged the same on a Linux or Mac owl.
func WithinFold(p, dir string) bool { return within(p, dir, true) }

func within(p, dir string, fold bool) bool {
	if p == "" || dir == "" {
		return false
	}
	p, dir = filepath.Clean(p), filepath.Clean(dir)
	if filepath.IsAbs(p) != filepath.IsAbs(dir) {
		return false
	}
	if dir == "." {
		// the working folder itself; Clean keeps it as "."
		return p == "." || !(p == ".." || len(p) > 2 && p[0] == '.' && p[1] == '.' && os.IsPathSeparator(p[2]))
	}
	same := func(a, b string) bool {
		if fold {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	if same(p, dir) {
		return true
	}
	if os.IsPathSeparator(dir[len(dir)-1]) {
		// a root: everything of its volume is in it
		return len(p) >= len(dir) && same(p[:len(dir)], dir)
	}
	return len(p) > len(dir) && same(p[:len(dir)], dir) && os.IsPathSeparator(p[len(dir)])
}
