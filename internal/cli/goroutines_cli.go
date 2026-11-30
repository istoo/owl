package cli

// owl goroutines: every goroutine of the running owl, with its stack
// and how long it has waited, for a report of owl stuck at something
// while it goes on running (#3362). Killing the app to see would end what
// was stuck, so the dump is asked of the process itself, through the
// gateway it serves on this computer (gateway.GoroutinesPath, loopback
// only, as owl heap's).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/istoo/owl/internal/gateway"
)

const goroutinesUsage = `usage: owl goroutines [<file>]
  every goroutine of the owl serving the gateway on this computer (the app, the menu
  bar, owl serve or owl web), with its stack and how long it has waited, for a
  report of owl stuck at something while it runs. owl keeps running; nothing is
  stopped. It is written to <file>, else to owl-goroutines-<date>-<time>.txt in this
  folder, and never over a file that is there. owl then prints the file and which
  process it is of: send both. The dump holds function names, source lines and the path of
  the owl program, with arguments as numbers only, not keys or messages.
  It asks the gateway at the port in Settings' Gateway address (or OWL_ADDR) over loopback.`

// goroutinesWait bounds the ask: a dump of thousands of goroutines is
// written in well under a second, so a owl that doesn't answer in this
// is stuck where its gateway answers too.
const goroutinesWait = 30 * time.Second

// goroutinesCmd: owl goroutines [<file>]
func goroutinesCmd(args []string) error {
	return dumpCmd(args, "goroutines", "owl-goroutines-", ".txt", fetchGoroutines, goroutinesSummary)
}

// fetchGoroutines asks the gateway at base for the dump: its text, checked
// to be one, and which process it is of.
func fetchGoroutines(base string) ([]byte, gateway.GoroutineStats, error) {
	var st gateway.GoroutineStats
	c := &http.Client{Timeout: goroutinesWait}
	res, err := c.Get(base + gateway.GoroutinesPath)
	if err != nil {
		return nil, st, fmt.Errorf("no owl answers at %s, so there is nothing to dump: is owl running? (%v)", base, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, st, fmt.Errorf("the dump from %s was cut off: %w", base, err)
	}
	if res.StatusCode == http.StatusNotFound {
		return nil, st, fmt.Errorf("the owl at %s is older than this one and has no goroutine dump: update it, then run owl goroutines again", base)
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		msg := strings.TrimSpace(string(body))
		if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		return nil, st, fmt.Errorf("the owl at %s answered %s: %s", base, res.Status, msg)
	}
	if !bytes.HasPrefix(body, []byte("goroutine ")) {
		return nil, st, fmt.Errorf("what %s answered is not a goroutine dump (%d bytes): is it owl?", base, len(body))
	}
	if err := json.Unmarshal([]byte(res.Header.Get(gateway.GoroutineStatsHeader)), &st); err != nil {
		return nil, st, fmt.Errorf("the owl at %s sent no process numbers with its dump: %v", base, err)
	}
	return body, st, nil
}

// goroutinesSummary is the lines owl goroutines prints of st.
func goroutinesSummary(st gateway.GoroutineStats) string {
	var b strings.Builder
	who := st.Program
	if st.Window {
		who += ", with a window"
	}
	fmt.Fprintf(&b, "  process     %d (%s) owl %s, up %s\n", st.PID, who, st.Version, st.Uptime)
	fmt.Fprintf(&b, "  goroutines  %d\n", st.Goroutines)
	return b.String()
}
