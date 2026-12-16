package tui

import (
	"strings"
	"testing"

	"github.com/istoo/owl/internal/memory"
)

func TestLibraryShowsPinsAndForgetsSharedMemories(t *testing.T) {
	home(t)
	text := "always run go test before shipping"
	tags := []string{"workflow"}
	saved, _, err := memory.Save(memory.Input{
		Text: &text,
		Tags: &tags,
	}, memory.FromUser, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	m := newModel()
	m.w, m.h = 120, 40
	m.page = pageLibrary
	m.reloadLibrary()

	idx := -1
	for i, r := range m.lib {
		if r.kind == "memory" && r.memID == saved.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatalf("expected memory row for %s in %+v", saved.ID, m.lib)
	}
	m.lrow = idx
	v := m.viewLibrary()
	if !strings.Contains(v, "always run go test before") || !strings.Contains(v, "workflow") {
		t.Fatalf("memory row missing from library view:\n%s", v)
	}

	// Pressing Enter toggles pin on the selected memory.
	m = press(t, m, "enter")
	got, err := memory.Get(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Pinned {
		t.Fatalf("expected memory to be pinned after Enter")
	}

	// Pressing d twice forgets (archives) the memory.
	m.reloadLibrary()
	for i, r := range m.lib {
		if r.memID == saved.ID {
			m.lrow = i
		}
	}
	m = press(t, m, "d")
	if m.confirm == "" {
		t.Fatal("expected first d to ask for confirmation")
	}
	m = press(t, m, "d")
	got, err = memory.Get(saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != memory.Archived {
		t.Fatalf("expected memory to be archived after second d, got %q", got.Status)
	}

	// Pressing m opens the add-memory prompt.
	m = press(t, m, "m")
	if m.mode != modeAsk {
		t.Fatalf("expected modeAsk after pressing m, got %v", m.mode)
	}
}
