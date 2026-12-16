package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/istoo/owl/internal/agent"
	"github.com/istoo/owl/internal/provider"
)

func isolatedCLIHome(t *testing.T) {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("OWL_DATA_DIR", filepath.Join(h, ".owl"))
}

func TestListJSONCommands(t *testing.T) {
	isolatedCLIHome(t)

	const secretKey = "sk-super-secret-must-never-appear-in-json"
	if err := provider.Save(provider.Provider{
		ID:     "demo",
		Name:   "Demo",
		Key:    secretKey,
		Chat:   "http://127.0.0.1:1/v1",
		Models: []string{"m-fast", "m-smart"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := provider.SaveGroup(provider.Group{
		ID:      "g1",
		Name:    "Default Group",
		Routing: provider.Ordered,
		Members: []string{"demo/m-fast", "demo/m-smart"},
	}); err != nil {
		t.Fatal(err)
	}

	// agents JSON
	var ab bytes.Buffer
	if err := writeAgentsJSON(&ab, agent.All(), false, -1); err != nil {
		t.Fatal(err)
	}
	var agents []agentListItem
	if err := json.Unmarshal(ab.Bytes(), &agents); err != nil {
		t.Fatalf("agents json invalid: %v\n%s", err, ab.String())
	}
	if len(agents) == 0 {
		t.Fatal("expected at least one supported agent")
	}

	// providers JSON must omit API key secrets
	var pb bytes.Buffer
	if err := writeProvidersJSON(&pb); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pb.String(), secretKey) {
		t.Fatalf("providers --json leaked secret key: %s", pb.String())
	}
	var provs []providerListItem
	if err := json.Unmarshal(pb.Bytes(), &provs); err != nil {
		t.Fatalf("providers json invalid: %v\n%s", err, pb.String())
	}
	if len(provs) != 1 || provs[0].ID != "demo" || !provs[0].HasKey || provs[0].Models != 2 {
		t.Fatalf("unexpected providers json: %+v", provs)
	}

	// groups JSON
	var gb bytes.Buffer
	if err := writeGroupsJSON(&gb); err != nil {
		t.Fatal(err)
	}
	var grps []groupListItem
	if err := json.Unmarshal(gb.Bytes(), &grps); err != nil {
		t.Fatalf("groups json invalid: %v\n%s", err, gb.String())
	}
	foundG1 := false
	for _, g := range grps {
		if g.ID == "g1" && len(g.Members) == 2 {
			foundG1 = true
		}
	}
	if !foundG1 {
		t.Fatalf("expected group g1 in groups json: %+v", grps)
	}

	// models JSON
	var mb bytes.Buffer
	if err := writeModelsJSON(&mb, "", provider.Catalog(), nil); err != nil {
		t.Fatal(err)
	}
	var mresp modelsListResponse
	if err := json.Unmarshal(mb.Bytes(), &mresp); err != nil {
		t.Fatalf("models json invalid: %v\n%s", err, mb.String())
	}
	if len(mresp.Models) < 2 {
		t.Fatalf("expected at least 2 models in json, got %+v", mresp.Models)
	}

	// usage JSON & mutual exclusion with --csv
	var ub bytes.Buffer
	if err := usageTo(&ub, []string{"usage", "7d", "--json"}); err != nil {
		t.Fatal(err)
	}
	var uresp usageJSONResponse
	if err := json.Unmarshal(ub.Bytes(), &uresp); err != nil {
		t.Fatalf("usage json invalid: %v\n%s", err, ub.String())
	}
	if uresp.Period != "7d" || uresp.Path == "" {
		t.Fatalf("unexpected usage json: %+v", uresp)
	}
	if err := usageTo(&ub, []string{"usage", "--json", "--csv"}); err == nil {
		t.Fatal("expected error when both --json and --csv are passed")
	}
}
