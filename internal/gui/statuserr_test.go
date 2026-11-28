package gui

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// An error caught by a page is shown on the status line through statusErr or
// statusTErr (assets/app.js), one way for every page. The two forms below are
// what those helpers are: the caught error's own message, kind "err", and no
// duration. A call that adds words or a duration isn't one of them and stays
// as it is.
var (
	inlineStatusErr  = regexp.MustCompile(`status\([A-Za-z_$][A-Za-z0-9_$]*\.message,\s*"err"\)`)
	inlineStatusTErr = regexp.MustCompile(`status\(t\([A-Za-z_$][A-Za-z0-9_$]*\.message\),\s*"err"\)`)
)

func TestErrorsGoThroughStatusErr(t *testing.T) {
	err := filepath.WalkDir("assets", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".js") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(b), "\n") {
			// the helpers themselves are the one place these forms are written
			if strings.Contains(line, "function statusErr(") || strings.Contains(line, "function statusTErr(") {
				continue
			}
			if inlineStatusErr.MatchString(line) || inlineStatusTErr.MatchString(line) {
				t.Errorf("%s:%d: an error is shown as status(e.message, \"err\"); use statusErr(e) or statusTErr(e)", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
