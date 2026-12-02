package provider

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// The corpus is one list of real error bodies, shared by every reader of a
// vendor's error body: provider's APIError and vendorSaid here, gateway's
// vendorMessage and errorSaid, catalog's errorMessage. The golden file
// pins what each one said before the readers were made one.
const (
	corpusPath = "../apierror/testdata/corpus.json"
	goldenPath = "testdata/error_bodies_golden.json"
)

var updateCorpus = flag.Bool("update-corpus", false, "rewrite testdata/error_bodies_golden.json")

type corpusCase struct {
	Name     string `json:"name"`
	Body     string `json:"body"`
	Fallback string `json:"fallback"`
	Status   string `json:"status"`
}

func loadCorpus(t *testing.T) []corpusCase {
	t.Helper()
	b, err := os.ReadFile(corpusPath)
	if err != nil {
		t.Fatal(err)
	}
	var cases []corpusCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the corpus is empty")
	}
	return cases
}

func readGolden(t *testing.T, want map[string]map[string]string) {
	t.Helper()
	b, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
}

func writeGolden(t *testing.T, got map[string]map[string]string) {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(got); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goldenPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestErrorBodyCorpusGolden holds APIError and vendorSaid to what they said
// of each real error body before the readers were unified. APIError is the
// fact standard: after the unification its every line stays byte for byte.
func TestErrorBodyCorpusGolden(t *testing.T) {
	cases := loadCorpus(t)
	got := map[string]map[string]string{"APIError": {}, "vendorSaid": {}}
	for _, c := range cases {
		got["APIError"][c.Name] = APIError([]byte(c.Body), c.Fallback)
		got["vendorSaid"][c.Name] = vendorSaid([]byte(c.Body), c.Status)
	}
	if *updateCorpus {
		writeGolden(t, got)
		return
	}
	want := map[string]map[string]string{}
	readGolden(t, want)
	for _, reader := range []string{"APIError", "vendorSaid"} {
		for _, c := range cases {
			if w, ok := want[reader][c.Name]; !ok || got[reader][c.Name] != w {
				t.Errorf("%s(%s) = %q, want %q", reader, c.Name, got[reader][c.Name], w)
			}
		}
	}
}
