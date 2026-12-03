package gwaddr

import (
	"fmt"
	"os"
	"testing"

	"github.com/istoo/owl/internal/settings"
	"github.com/istoo/owl/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Run(m))
}

// TestContractGolden holds the values gateway's own URL, Port, SavedURL,
// Addr and TokenFor returned before they moved here. The expected strings
// were recorded on that code with a probe over the same inputs: OWL_ADDR
// unset and set, a saved port, every interface and IPv6, and a value with
// no port. A refactor that changes any of them changes what owl writes
// into other applications' configs.
func TestContractGolden(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	if got := Token; got != "owl" {
		t.Errorf("Token: %q", got)
	}
	if got := TokenFor("x"); got != "owl-x" {
		t.Errorf("TokenFor: %q", got)
	}
	if got := DefaultAddr; got != "127.0.0.1:3425" {
		t.Errorf("DefaultAddr: %q", got)
	}
	if got := CodexPath; got != "/backend-api/codex" {
		t.Errorf("CodexPath: %q", got)
	}
	if got := AgentPath; got != "/agent/" {
		t.Errorf("AgentPath: %q", got)
	}
	if got := AgentURL("http://127.0.0.1:3425/", "openbot"); got != "http://127.0.0.1:3425/agent/openbot" {
		t.Errorf("AgentURL: %q", got)
	}
	if got := Version; got != "dev" {
		t.Errorf("Version: %q", got)
	}

	for _, c := range []struct {
		port                         int
		addr                         string
		addrOut, saved, url, portOut string
	}{
		{0, "", "127.0.0.1:3425", "http://127.0.0.1:3425", "http://127.0.0.1:3425", "3425"},
		{3499, "", "127.0.0.1:3499", "http://127.0.0.1:3499", "http://127.0.0.1:3499", "3499"},
		{3425, "0.0.0.0:3499", "0.0.0.0:3499", "http://127.0.0.1:3425", "http://127.0.0.1:3499", "3499"},
		{0, "0.0.0.0:3499", "0.0.0.0:3499", "http://127.0.0.1:3425", "http://127.0.0.1:3499", "3499"},
		{3425, "[::]:3499", "[::]:3499", "http://127.0.0.1:3425", "http://127.0.0.1:3499", "3499"},
		{3425, "[::1]:3500", "[::1]:3500", "http://127.0.0.1:3425", "http://[::1]:3500", "3500"},
		{3425, "127.0.0.1:3501", "127.0.0.1:3501", "http://127.0.0.1:3425", "http://127.0.0.1:3501", "3501"},
		{3425, "10.0.0.5:3502", "10.0.0.5:3502", "http://127.0.0.1:3425", "http://10.0.0.5:3502", "3502"},
		{3425, "localhost:3503", "localhost:3503", "http://127.0.0.1:3425", "http://localhost:3503", "3503"},
		{3425, ":3504", ":3504", "http://127.0.0.1:3425", "http://127.0.0.1:3504", "3504"},
		{3425, "127.0.0.1", "127.0.0.1", "http://127.0.0.1:3425", "http://127.0.0.1", "3425"},
		{3425, "[::1]", "[::1]", "http://127.0.0.1:3425", "http://[::1]", "3425"},
		{3425, "garbage", "garbage", "http://127.0.0.1:3425", "http://garbage", "3425"},
		{0, "0.0.0.0", "0.0.0.0", "http://127.0.0.1:3425", "http://0.0.0.0", "3425"},
		{0, "::", "::", "http://127.0.0.1:3425", "http://::", "3425"},
		{0, "[::]:0", "[::]:0", "http://127.0.0.1:3425", "http://127.0.0.1:0", "0"},
	} {
		t.Run(fmt.Sprintf("port=%d addr=%q", c.port, c.addr), func(t *testing.T) {
			t.Setenv("OWL_ADDR", c.addr)
			if err := settings.Save(settings.Settings{Port: c.port}); err != nil {
				t.Fatal(err)
			}
			if got := Addr(); got != c.addrOut {
				t.Errorf("Addr: %q, want %q", got, c.addrOut)
			}
			if got := SavedURL(); got != c.saved {
				t.Errorf("SavedURL: %q, want %q", got, c.saved)
			}
			if got := URL(); got != c.url {
				t.Errorf("URL: %q, want %q", got, c.url)
			}
			if got := Port(); got != c.portOut {
				t.Errorf("Port: %q, want %q", got, c.portOut)
			}
		})
	}
}
