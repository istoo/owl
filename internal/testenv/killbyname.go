package testenv

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// killByNameFields are the files and folders a cleanup may name a process
// by: the release and test scripts, the build tree, the Makefile, the GUI
// tests and the workflows. A kill by name there can reach a process the run
// didn't start — another session's suite, a user's editor, an agent — which
// is why a run ends its own tree by pid (scripts/heavy.sh, proc).
var killByNameFields = []string{"scripts", "build", "Makefile", "internal/gui/tests", ".github/workflows"}

// killByNameAllowed names a hit that must stay, and why. Empty with the
// guard green: an entry is a hole, and one that no longer matches fails so
// it is removed.
var killByNameAllowed = map[string]string{}

// killByNameHits lists each pkill, killall or `taskkill /IM` in the
// working folders under root, as rel:line: text. A comment line is not a
// command and is skipped; a binary file is not read.
func killByNameHits(root string) ([]string, error) {
	kills := []*regexp.Regexp{
		regexp.MustCompile(`\bpkill\b`),
		regexp.MustCompile(`\bkillall\b`),
		regexp.MustCompile(`(?i)\btaskkill\b[^\n]*/IM\b`),
	}
	var out []string
	for _, field := range killByNameFields {
		base := filepath.Join(root, filepath.FromSlash(field))
		st, err := os.Stat(base)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		if !st.IsDir() {
			if hits, err := killByNameIn(root, base, kills); err != nil {
				return nil, err
			} else {
				out = append(out, hits...)
			}
			continue
		}
		err = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			hits, err := killByNameIn(root, p, kills)
			if err != nil {
				return err
			}
			out = append(out, hits...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// killByNameIn reads one file and lists its matching lines, if it is text.
func killByNameIn(root, path string, kills []*regexp.Regexp) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return nil, nil // binary
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "<!--") || strings.HasPrefix(t, "*") {
			continue
		}
		for _, re := range kills {
			if re.MatchString(line) {
				out = append(out, filepath.ToSlash(rel)+":"+strconv.Itoa(i+1)+": "+strings.TrimSpace(line))
				break
			}
		}
	}
	return out, nil
}

// filterKillByName splits the hits into the ones the allowlist does not
// name and the allowlist entries that no longer match. Both fail the
// guard: a new kill by name is a bug, and an entry that outlived its hit
// is a hole nobody re-judged.
func filterKillByName(hits []string) (unexpected, stale []string) {
	seen := map[string]bool{}
	for _, hit := range hits {
		key := hit
		if i := strings.Index(hit, ": "); i >= 0 {
			key = hit[:i]
		}
		if _, ok := killByNameAllowed[key]; ok {
			seen[key] = true
			continue
		}
		unexpected = append(unexpected, hit)
	}
	for key, why := range killByNameAllowed {
		if !seen[key] {
			stale = append(stale, key+" ("+why+"): no longer matches; drop the entry")
		}
	}
	sort.Strings(unexpected)
	sort.Strings(stale)
	return unexpected, stale
}
