package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/istoo/owl/internal/plugin"
)

// A withdrawn plugin (Antigravity's) is blocked across Adopt, Move, and
// keepMovedCurrent so owl never installs or updates a ToS-violating proxy.
func TestWithdrawnPluginBlockedEverywhere(t *testing.T) {
	claudeHome(t)
	fakeMover(t)
	const pkg = "@magpie-community/opencode-antigravity-auth"
	movers["fakeco"].pkg, movers["fakeco"].min = pkg, "0.2.1"
	var installed []string
	installPlugin = func(ctx context.Context, p, _ string) error {
		installed = append(installed, p)
		return plugin.RefuseWithdrawn(ctx, p)
	}
	oldProviders, oldRemove := pluginProviders, removePlugin
	pluginProviders = func(context.Context) ([]plugin.Provider, error) { return nil, errors.New("stop here") }
	removePlugin = func(context.Context, string) error { return nil }
	t.Cleanup(func() { pluginProviders, removePlugin = oldProviders, oldRemove })
	ctx := context.Background()

	if err := Adopt(ctx, "fakeco"); err == nil {
		t.Fatalf("Adopt(%q) = nil, want refusal", pkg)
	}

	loginsMu.Lock()
	if err := writeLogins([]savedLogin{fakeLogin("a@fake", "r-a", true, true)}); err != nil {
		loginsMu.Unlock()
		t.Fatal(err)
	}
	loginsMu.Unlock()
	installed = nil
	if err := Move(ctx, "fakeco"); err == nil {
		t.Fatalf("Move(%q) = nil, want refusal", pkg)
	}
	if len(installed) != 0 {
		t.Fatalf("Move attempted install of withdrawn package: %v", installed)
	}

	installed = nil
	_ = setMigration("fakeco", func(m *Migration) { m.State = MovePlugin })
	keepMovedCurrent(ctx)
	if len(installed) != 0 {
		t.Fatalf("keepMovedCurrent attempted update of withdrawn package: %v", installed)
	}
}
