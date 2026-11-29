package access

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/istoo/owl/internal/settings"
)

func TestNamedKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Update("add-key", Change{Name: "   "}); err == nil {
		t.Fatal("accepted empty name")
	}
	keys, err := List()
	if err != nil || len(keys) != 0 {
		t.Fatal(keys, err)
	}
	secret, err := Update("add-key", Change{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	keys, err = List()
	if err != nil || len(keys) != 1 || keys[0].Name != "Laptop" || keys[0].Secret != "" || !strings.HasPrefix(keys[0].Masked, Prefix+"…") {
		t.Fatal(keys, err)
	}
	id := keys[0].ID
	if who, ok := Authenticate(secret); !ok || who.KeyID != id || who.KeyName != "Laptop" {
		t.Fatal(who, ok)
	}
	if _, ok := Authenticate(secret + "x"); ok {
		t.Fatal("accepted invalid key")
	}
	for _, step := range []struct {
		action, name string
		valid        bool
	}{
		{"rename-key", "Travel", true}, {"off-key", "", false}, {"on-key", "", true},
	} {
		if _, err := Update(step.action, Change{Key: id, Name: step.name}); err != nil {
			t.Fatal(err)
		}
		if who, ok := Authenticate(secret); ok != step.valid || (ok && who.KeyName != "Travel") {
			t.Fatal(step.action, who, ok)
		}
	}
	if got, err := Update("copy-key", Change{Key: id}); err != nil || got != secret {
		t.Fatal("copy", err)
	}
	st, err := os.Stat(Path())
	if err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatal("permissions", err)
	}
	var persisted []Key
	b, _ := os.ReadFile(Path())
	if err := json.Unmarshal(b, &persisted); err != nil || len(persisted) != 1 || persisted[0].ID != id || persisted[0].Secret != secret {
		t.Fatal("key was not persisted", err)
	}
	if _, err := Update("remove-key", Change{Key: id}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Authenticate(secret); ok {
		t.Fatal("removed key works")
	}
}

func TestConcurrentKeyCreationAndCorruptStore(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Update("add-key", Change{Name: "Key"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	keys, _ := List()
	if len(keys) != 12 {
		t.Fatal("lost concurrent changes")
	}
	secret, _ := Update("copy-key", Change{Key: keys[0].ID})
	os.WriteFile(Path(), []byte("broken"), 0o600)
	if _, ok := Authenticate(secret); ok {
		t.Fatal("corrupt store accepted a key")
	}
	if _, err := Update("add-key", Change{Name: "New"}); err == nil {
		t.Fatal("overwrote corrupt store")
	}
}

func TestLegacyLANKeyMigrationIsIdempotentAndRevocable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := settings.Load()
	s.LAN, s.LANKey = true, "sk-owl-legacy-lan-secret"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil || len(keys) != 1 || keys[0].Name != "Owl" || !strings.HasPrefix(keys[0].Masked, "sk-owl-…") {
		t.Fatal(keys, err)
	}
	if settings.Load().LANKey != s.LANKey || !settings.Load().LAN {
		t.Fatal("migration broke older Owl's sharing settings")
	}
	if who, ok := Authenticate(s.LANKey); !ok || who.KeyID != keys[0].ID {
		t.Fatal(who, ok)
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	keys, _ = List()
	if len(keys) != 1 {
		t.Fatal("duplicate migration", keys)
	}
	if _, err := Update("off-key", Change{Key: keys[0].ID}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Authenticate(s.LANKey); ok {
		t.Fatal("disabled LAN key still works")
	}
	if _, err := Update("remove-key", Change{Key: keys[0].ID}); err != nil {
		t.Fatal(err)
	}
	if _, ok := Authenticate(s.LANKey); ok {
		t.Fatal("removed LAN key still works")
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	if keys, _ := List(); len(keys) != 0 {
		t.Fatal("retained legacy credential resurrected a removed key", keys)
	}
}

func TestLegacyLANKeyMigrationPreservesNamedKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	secret, err := Update("add-key", Change{Name: "Client"})
	if err != nil {
		t.Fatal(err)
	}
	keys, _ := List()
	id := keys[0].ID
	s := settings.Load()
	s.LANKey = "sk-owl-legacy"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	keys, _ = List()
	if len(keys) != 2 || keys[0].ID != id || keys[1].Name != "Owl" {
		t.Fatal(keys)
	}
	if _, ok := Authenticate(secret); !ok {
		t.Fatal("lost named key")
	}
	if _, ok := Authenticate(s.LANKey); !ok {
		t.Fatal("lost LAN key")
	}
}

func TestLegacyLANKeyMigrationRetryAndFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := settings.Load()
	s.LANKey = "sk-owl-test-legacy-lan"
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	// The key write succeeded but saving the migration marker was interrupted.
	mu.Lock()
	err := save([]Key{{ID: "migrated", Name: "Remote", Off: true, Secret: s.LANKey}})
	mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil || len(keys) != 1 || keys[0].ID != "migrated" || !keys[0].Off || settings.Load().LANKeyID != "migrated" {
		t.Fatal("retry duplicated or re-enabled a key", keys, err)
	}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacyLANKey(); err == nil {
		t.Fatal("migration accepted a corrupt store")
	}
	if settings.Load().LANKey != s.LANKey {
		t.Fatal("failed migration cleared the old credential")
	}
}

func TestNamedLANKeyKeepsItsName(t *testing.T) {
	for _, name := range []string{"Local network", "Owl", "Desk"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			s := settings.Load()
			s.LANKeyID = "lan"
			if err := settings.Save(s); err != nil {
				t.Fatal(err)
			}
			original := []Key{{ID: "lan", Name: name, Off: true, Secret: Prefix + "original"},
				{ID: "other", Name: "Other", Secret: Prefix + "other"},
				{ID: "named", Name: "Local network", Secret: Prefix + "named"}}
			if err := save(original); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := MigrateLegacyLANKey(); err != nil {
					t.Fatal(err)
				}
			}
			keys, err := load()
			if err != nil || !reflect.DeepEqual(keys, original) {
				t.Fatal("migration changed an existing named key", keys, err)
			}
		})
	}
}

func TestCallerKeyRotationPreservesIdentityAndState(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old, err := Update("add-key", Change{Name: "Desk"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := Update("add-key", Change{Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	keys, _ := List()
	id := keys[0].ID
	for _, off := range []bool{false, true} {
		if off {
			if _, err := Update("off-key", Change{Key: id}); err != nil {
				t.Fatal(err)
			}
		}
		secret, err := Update("rotate-key", Change{Key: id})
		if err != nil || secret == old || !strings.HasPrefix(secret, Prefix) {
			t.Fatal("key was not rotated", err)
		}
		if _, ok := Authenticate(old); ok {
			t.Fatal("old key still authenticates")
		}
		if who, ok := Authenticate(secret); ok == off || (!off && (who.KeyID != id || who.KeyName != "Desk")) {
			t.Fatal("rotation changed identity or enabled state", who, ok)
		}
		keys, _ = List()
		if keys[0].ID != id || keys[0].Name != "Desk" || keys[0].Off != off || keys[0].Secret != "" {
			t.Fatal(keys)
		}
		if _, ok := Authenticate(other); !ok {
			t.Fatal("rotation revoked another key")
		}
		old = secret
	}
	if _, err := Update("rotate-key", Change{Key: "missing"}); err == nil {
		t.Fatal("rotated a missing key")
	}
}

func TestLANRotationKeepsOlderOwlWorking(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := ConfigureLAN(true, false); err != nil {
		t.Fatal(err)
	}
	before := settings.Load()
	if before.LANKey == "" {
		t.Fatal("older Owl has no sharing key")
	}
	next, err := Update("rotate-key", Change{Key: before.LANKeyID})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Load().LANKey != next {
		t.Fatal("rotation left the old version with a stale key")
	}
	if err := MigrateLegacyLANKey(); err != nil {
		t.Fatal(err)
	}
	if keys, _ := List(); len(keys) != 1 || keys[0].ID != before.LANKeyID {
		t.Fatal("rotation duplicated the default key", keys)
	}
	if _, ok := Authenticate(before.LANKey); ok {
		t.Fatal("old key resurrected")
	}
}

// A key's value is always one owl makes, random: a value of the user's
// own, for a new key or a rotated one, is refused and writes nothing.
func TestKeyValueIsAlwaysOwls(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, own := range []string{"dddddddddddd", "family-easy-to-share", " padded-own-value \n"} {
		if got, err := Update("add-key", Change{Name: "Family", Secret: own}); err == nil {
			t.Fatalf("add-key took %q: %q", own, got)
		}
	}
	if keys, _ := List(); len(keys) != 0 {
		t.Fatal("a refused key was kept", keys)
	}
	random := regexp.MustCompile("^" + Prefix + "[0-9a-f]{48}$")
	made, err := Update("add-key", Change{Name: "Family"})
	if err != nil || !random.MatchString(made) {
		t.Fatal(made, err)
	}
	other, err := Update("add-key", Change{Name: "Other"})
	if err != nil || other == made {
		t.Fatal("two keys made alike", other, err)
	}
	keys, _ := List()
	id := keys[0].ID
	if _, err := Update("rotate-key", Change{Key: id, Secret: "family-easy-to-share"}); err == nil {
		t.Fatal("rotate-key took a value of the user's own")
	}
	if who, ok := Authenticate(made); !ok || who.KeyName != "Family" {
		t.Fatal("a refused value changed the key", who, ok)
	}
	again, err := Update("rotate-key", Change{Key: id})
	if err != nil || !random.MatchString(again) || again == made {
		t.Fatal(again, err)
	}
	if _, ok := Authenticate(made); ok {
		t.Fatal("the old value still works")
	}
}

// A key an older owl gave a value of the user's own keeps working, named
// and limited as any other, showing only its end, until it is rotated to
// one owl makes.
func TestOlderOwnValueKeepsWorking(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const own = "family-easy-to-share"
	if err := save([]Key{{ID: "family", Name: "Family", Secret: own}, {ID: "short", Name: "Short", Secret: "abcd1234"}}); err != nil {
		t.Fatal(err)
	}
	if who, ok := Authenticate(own); !ok || who.KeyName != "Family" {
		t.Fatal(who, ok)
	}
	if !Named(own) || Named(own+"x") || Named("") || !Named(Prefix+"abc") {
		t.Fatal("Named")
	}
	keys, err := List()
	if err != nil || keys[0].Masked != "…hare" || keys[0].Secret != "" || keys[1].Masked != "…" {
		t.Fatal(keys, err)
	}
	rotated, err := Update("rotate-key", Change{Key: "family"})
	if err != nil || !strings.HasPrefix(rotated, Prefix) {
		t.Fatal(rotated, err)
	}
	if _, ok := Authenticate(own); ok || Named(own) {
		t.Fatal("the old value still works")
	}
}

// Authenticate tells the sharing key owl made itself (the one it writes
// into this computer's own agents) from every other gateway key, so a
// plugin's ctx.origin can tell the owner's agents from a friend's key
// (plugins#526): marked LAN, named by LANKeyID only, or the older
// settings-only key the fallback takes.
func TestAuthenticateTellsTheDefaultKey(t *testing.T) {
	t.Run("made by ConfigureLAN", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		friend, err := Update("add-key", Change{Name: "Friend"})
		if err != nil {
			t.Fatal(err)
		}
		// a value of the user's own, from an older owl
		const brought = "a-much-longer-key-of-my-own"
		keys, _ := Export()
		if err := save(append(keys, Key{ID: "brought", Name: "Brought", Secret: brought})); err != nil {
			t.Fatal(err)
		}
		if err := ConfigureLAN(true, false); err != nil {
			t.Fatal(err)
		}
		if who, ok := Authenticate(LANSecret()); !ok || !who.Default {
			t.Fatal("the default sharing key isn't Default", who, ok)
		}
		for _, k := range []string{friend, brought} {
			if who, ok := Authenticate(k); !ok || who.Default {
				t.Fatal("a named key reads as the default one", who, ok)
			}
		}
	})
	t.Run("named by LANKeyID only", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		s := settings.Load()
		s.LANKeyID = "lan"
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		if err := save([]Key{{ID: "lan", Name: "Desk", Secret: Prefix + "lan"}, {ID: "other", Name: "Other", Secret: Prefix + "other"}}); err != nil {
			t.Fatal(err)
		}
		if who, ok := Authenticate(Prefix + "lan"); !ok || !who.Default {
			t.Fatal(who, ok)
		}
		if who, ok := Authenticate(Prefix + "other"); !ok || who.Default {
			t.Fatal(who, ok)
		}
	})
	t.Run("older owl's settings key", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		s := settings.Load()
		s.LAN, s.LANKey = true, "sk-owl-legacy-lan-secret"
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		if who, ok := Authenticate(s.LANKey); !ok || !who.Default {
			t.Fatal(who, ok)
		}
	})
}

// An unreadable store is unknown, not empty: every key is refused and no
// change writes over the file. A directory where the file should be is a
// read that fails on every system (a Windows sharing conflict is
// TestReadAFileHeldOpen in internal/steady).
func TestUnreadableKeyStoreRefusesAndIsKept(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	secret, err := Update("add-key", Change{Name: "Laptop"})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil {
		t.Fatal(err)
	}
	id := keys[0].ID
	if err := os.Remove(Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := Authenticate(secret); ok {
		t.Fatal("an unreadable store accepted a key")
	}
	if _, err := Update("add-key", Change{Name: "New"}); err == nil {
		t.Fatal("a change over an unreadable store reported as saved")
	}
	if _, err := Update("remove-key", Change{Key: id}); err == nil {
		t.Fatal("a revocation over an unreadable store reported as done")
	}
	if fi, err := os.Stat(Path()); err != nil || !fi.IsDir() {
		t.Fatalf("an unreadable store was replaced: %v", err)
	}
}

// A caller-keys.json rewritten within one mtime tick to the same size is
// read again on the next request: a value of the user's own added is named,
// and one taken away is not. The size+time cache Named went through missed
// exactly this rewrite; filememo.ReadNow keeps the bytes while the file is
// too recent to tell the two writes apart.
func TestOwnSecretsRereadSameSizeAndTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	when := time.Now()
	write := func(secret string) {
		t.Helper()
		if err := save([]Key{{ID: "one", Name: "One", Secret: secret}}); err != nil {
			t.Fatal(err)
		}
		// the same time and size twice: two writes inside one filesystem
		// clock tick, as a second owl can make
		if err := os.Chtimes(Path(), when, when); err != nil {
			t.Fatal(err)
		}
	}
	write("secret-one")
	if !Named("secret-one") {
		t.Fatal("a value of the user's own is not named")
	}
	write("secret-twy")
	if Named("secret-one") {
		t.Fatal("a value taken away is still named")
	}
	if !Named("secret-twy") {
		t.Fatal("a value added is not named at once")
	}

	// a file that can't be read names none, and one not there names none
	if err := os.WriteFile(Path(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Named("secret-twy") {
		t.Fatal("a corrupt store named a value")
	}
	if err := os.Remove(Path()); err != nil {
		t.Fatal(err)
	}
	if Named("secret-twy") {
		t.Fatal("a missing store named a value")
	}
}

// A caller-keys.json written to zeroes or cut short is unknown, not the
// keys its bytes happen to hold: every key is refused, a revocation and an
// addition both fail, and the file is left as it is. A .bak holding the
// generation from before the revocation is not read either, or the key
// removed in the last good write would come back with it
// (docs/subsystems/providers-accounts.md).
func TestCorruptKeyStoreRefusesAndIsNotOverwritten(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	goneSecret, err := Update("add-key", Change{Name: "Old"})
	if err != nil {
		t.Fatal(err)
	}
	keptSecret, err := Update("add-key", Change{Name: "Kept"})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := List()
	if err != nil {
		t.Fatal(err)
	}
	var goneID, keptID string
	for _, k := range keys {
		switch k.Name {
		case "Old":
			goneID = k.ID
		case "Kept":
			keptID = k.ID
		}
	}
	if goneID == "" || keptID == "" {
		t.Fatalf("keys missing: %v", keys)
	}
	before, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Update("remove-key", Change{Key: goneID}); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	// what lastgood would have kept: the generation before the revocation
	if err := os.WriteFile(Path()+".bak", before, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"zeroes":    bytes.Repeat([]byte{0}, len(good)),
		"truncated": good[:len(good)-2],
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(Path(), bad, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, ok := Authenticate(goneSecret); ok {
				t.Fatal("a revoked key came back through the bad store's .bak")
			}
			if _, ok := Authenticate(keptSecret); ok {
				t.Fatal("a corrupt store accepted the key it held")
			}
			if _, err := Update("remove-key", Change{Key: keptID}); err == nil {
				t.Fatal("a revocation over a corrupt store reported as done")
			}
			if _, err := Update("add-key", Change{Name: "New"}); err == nil {
				t.Fatal("a change over a corrupt store reported as saved")
			}
			if got, err := os.ReadFile(Path()); err != nil || !bytes.Equal(got, bad) {
				t.Fatalf("the corrupt store was overwritten: %v", err)
			}
		})
	}
}
