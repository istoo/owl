package agent

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/istoo/owl/internal/testenv"
)

// An Info.plist written again, the same size, is read again; one that
// can't be read is no bundle, not the parse kept from before.
func TestBundleInfoReadAgainWhenItChanges(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "Read.app")
	contents := filepath.Join(bundle, "Contents")
	if err := os.MkdirAll(contents, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(contents, "Info.plist")
	write := func(id string) {
		t.Helper()
		b := []byte("<plist><dict><key>CFBundleIdentifier</key><string>" + id +
			"</string><key>CFBundleShortVersionString</key><string>1.2.3</string></dict></plist>")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("test.one")
	if info, ok := bundleInfo(bundle); !ok || info.id != "test.one" {
		t.Fatalf("first read: %+v, %v", info, ok)
	}
	write("test.two") // the same size
	if info, ok := bundleInfo(bundle); !ok || info.id != "test.two" {
		t.Fatalf("a plist written again: %+v, %v", info, ok)
	}
	// a folder at the plist's name reads as nothing there, not as the id
	// it held before
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if info, ok := bundleInfo(bundle); ok {
		t.Fatalf("an unreadable Info.plist read as %+v", info)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	write("test.three")
	if info, ok := bundleInfo(bundle); !ok || info.id != "test.three" {
		t.Fatalf("after it was readable again: %+v, %v", info, ok)
	}
}

// The Agents page asks every desktop app whether it is installed on each
// poll. An app folder of many entries is listed again only when it
// changed, and an Info.plist is read again only when it changed.
func TestAppFoldersReadAgainOnlyWhenChanged(t *testing.T) {
	apps := t.TempDir()
	wasFolders, wasSpot := appFolders, spotlightApps
	appFolders = func() []string { return []string{apps} }
	spotlightApps = func(string) []string { return nil }
	t.Cleanup(func() { appFolders, spotlightApps = wasFolders, wasSpot })

	plist := func(id string) []byte {
		return []byte("<plist><dict><key>CFBundleIdentifier</key><string>" + id +
			"</string><key>CFBundleShortVersionString</key><string>1.2.3</string></dict></plist>")
	}
	write := func(bundle, id string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(bundle, "Contents"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), plist(id), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 300 {
		if err := os.Mkdir(filepath.Join(apps, "Other "+strconv.Itoa(i)+".app"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(apps, "Kept.app"), "test.kept")
	old := time.Now().Add(-time.Hour)
	age := func(paths ...string) {
		t.Helper()
		for _, p := range paths {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	keptPlist := filepath.Join(apps, "Kept.app", "Contents", "Info.plist")
	age(apps, keptPlist)

	app := desktopApp{id: "test.kept", names: []string{"Kept.app"}}
	if !macBundle(app) || app.version() != "1.2.3" {
		t.Fatalf("Kept.app not found: bundle %v version %q", macBundle(app), app.version())
	}
	if n := testenv.Allocs(20, func() { macBundle(app); app.version() }); n > 40 {
		t.Errorf("an unchanged app folder and Info.plist cost %v allocations a look; they are listed and read again", n)
	}

	// A folder added one level down is looked in at once (#2325).
	moved := desktopApp{id: "test.moved", names: []string{"Moved.app"}}
	if macBundle(moved) {
		t.Fatal("Moved.app found before it was installed")
	}
	write(filepath.Join(apps, "AI", "Moved.app"), "test.moved")
	if !macBundle(moved) {
		t.Error("Moved.app in a folder added since isn't found: the folder's old list was kept")
	}
	// So is an Info.plist written since, of the same size and an old time
	// the folder list was kept at.
	age(apps, filepath.Join(apps, "AI"))
	macBundle(moved)
	if err := os.WriteFile(keptPlist, plist("test.kxpt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if macBundle(app) {
		t.Error("Kept.app's Info.plist says another id now, and the old one was kept")
	}
}
