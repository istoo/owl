// Package pathwithin is whether one path is a folder or lies inside it.
// It is the one lexical containment check: paths are cleaned, compared at
// a folder-name boundary, without case on the systems whose file systems
// ignore it, and never by a raw prefix. A check that has to follow links
// resolves both paths first and calls this with the real ones.
package pathwithin

import (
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
func Within(p, dir string) bool {
	if p == "" || dir == "" {
		return false
	}
	p, dir = filepath.Clean(p), filepath.Clean(dir)
	if filepath.IsAbs(p) != filepath.IsAbs(dir) {
		return false
	}
	if foldCase {
		p, dir = strings.ToLower(p), strings.ToLower(dir)
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		// another volume on Windows, or nothing both can be said from
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}