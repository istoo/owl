package agentplug

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/istoo/owl/internal/lograte"
)

// An agent plugin that calls console.log on every event writes
// lograte.LinesAMinute lines a minute, each under the plugin's name, and the
// next minute's first line says how many were held back.
func TestConsoleHoldsALineAMinute(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, "loud.js")
		src := `export const agent = { id: "loud", config: "~/.loud.json", model: "model" };
export function connect() {
  for (let i = 0; i < 10000; i++) console.log("spam " + i);
  return { model: "m" };
}`
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		a, err := Compile(dir, file)
		if err != nil {
			t.Fatal(err)
		}

		var logs bytes.Buffer
		old := log.Writer()
		log.SetOutput(&logs)
		t.Cleanup(func() { log.SetOutput(old) })

		if _, err := a.Connect(map[string]any{}); err != nil {
			t.Fatalf("connect: %v", err)
		}
		lines := func() []string {
			return strings.Split(strings.TrimSpace(logs.String()), "\n")
		}
		if got := lines(); len(got) != lograte.LinesAMinute {
			t.Fatalf("10,000 console.log calls wrote %d lines, want %d:\n%.300s",
				len(got), lograte.LinesAMinute, logs.String())
		}
		if want := ": spam 0"; !strings.Contains(lines()[0], want) {
			t.Errorf("the first line is %q, want %q in it", lines()[0], want)
		}

		time.Sleep(time.Minute) // the next minute, at once under synctest
		if _, err := a.Connect(map[string]any{}); err != nil {
			t.Fatalf("the connect after the minute: %v", err)
		}
		got := lines()
		if len(got) != 2*lograte.LinesAMinute {
			t.Fatalf("a second minute's 10,000 calls wrote %d lines in all, want %d:\n%.300s",
				len(got), 2*lograte.LinesAMinute, logs.String())
		}
		if want := "and 9940 times more like it since the last line"; !strings.Contains(got[lograte.LinesAMinute], want) {
			t.Errorf("the first line of the next minute doesn't say %q: %q", want, got[lograte.LinesAMinute])
		}
	})
}
