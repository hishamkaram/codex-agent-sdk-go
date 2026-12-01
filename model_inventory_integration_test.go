//go:build integration

package codex

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Catalog wire fixtures use the tagged provider fields independently of the SDK
// JSON tags. The SDK and raw read share one disposable app-server connection.
type modelWireTier struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type modelWireAccess struct {
	Cyber                []string `json:"cyber"`
	DaybreakAvailability *string  `json:"daybreakAvailability"`
}

type modelWireRow struct {
	ID                      string           `json:"id"`
	MultiAgentVersion       *string          `json:"multiAgentVersion"`
	ServiceTiers            []modelWireTier  `json:"serviceTiers"`
	DefaultServiceTier      *string          `json:"defaultServiceTier"`
	ModelSpecialty          *string          `json:"modelSpecialty"`
	AvailableAccessPrograms *modelWireAccess `json:"availableAccessPrograms"`
}

func TestCodex0172ModelInventoryWireProjection(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_0172_CLI")
	if cli == "" {
		t.Skip("set CODEX_SDK_0172_CLI to a Codex 0.172.0 executable")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CODEX_SDK_0172_CLI must be absolute")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	home, workspace := t.TempDir(), t.TempDir()
	env := []string{"CODEX_HOME=" + home, "HOME=" + home, "PATH=" + os.Getenv("PATH")}
	versionCmd := exec.CommandContext(ctx, cli, "--version")
	versionCmd.Dir, versionCmd.Env = workspace, env
	observed, err := versionCmd.Output()
	if err != nil {
		t.Fatalf("check Codex version: %v", err)
	}
	version := strings.TrimSpace(string(observed))
	if version != "codex-cli 0.172.0" {
		t.Fatalf("need Codex 0.172.0, got %q", version)
	}
	t.Log(version)

	if file := os.Getenv("CODEX_SDK_0172_AUTH_FILE"); file != "" {
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal("cannot read the opt-in Codex auth file")
		}
		if err := os.WriteFile(filepath.Join(home, "auth.json"), content, 0o600); err != nil {
			t.Fatal("cannot stage the auth file in the disposable Codex home")
		}
	}

	opts := types.NewCodexOptions().WithCLIPath(cli).WithCwd(workspace).
		WithEnvReplacement(env...).WithApprovalPolicy(types.ApprovalNever)
	client, err := NewClient(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err := client.Close(cleanup); err != nil {
			t.Errorf("close client: %v", err)
		}
	})
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	raw, err := client.sendRaw(ctx, "ModelInventoryWire", "model/list", struct{}{})
	if err != nil {
		t.Fatalf("raw model/list: %v", err)
	}
	var reply struct {
		Data []modelWireRow `json:"data"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || len(reply.Data) == 0 {
		t.Fatalf("raw model/list decode did not yield any models: %v", err)
	}

	page, err := client.ListModelsPage(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != len(reply.Data) {
		t.Fatalf("SDK first page count = %d, raw count = %d", len(page.Data), len(reply.Data))
	}
	all, err := client.ListModels(ctx)
	if err != nil {
		t.Fatal(err)
	}
	assertWireModelInventory(t, "ListModelsPage", reply.Data, page.Data)
	assertWireModelInventory(t, "ListModels", reply.Data, all)
	logWireModelInventory(t, reply.Data)
}

func assertWireModelInventory(t *testing.T, api string, expected []modelWireRow, models []types.ModelInfo) {
	t.Helper()
	byID := make(map[string]modelWireRow, len(models))
	for _, model := range models {
		if _, exists := byID[model.ID]; model.ID == "" || exists {
			t.Fatalf("%s returned an empty or duplicate model ID: %q", api, model.ID)
		}
		projection := modelWireRow{
			ID:                 model.ID,
			MultiAgentVersion:  (*string)(model.MultiAgentVersion),
			DefaultServiceTier: model.DefaultServiceTier,
			ModelSpecialty:     model.ModelSpecialty,
		}
		if model.ServiceTiers != nil {
			projection.ServiceTiers = make([]modelWireTier, len(model.ServiceTiers))
			for i, tier := range model.ServiceTiers {
				projection.ServiceTiers[i] = modelWireTier(tier)
			}
		}
		if access := model.AvailableAccessPrograms; access != nil {
			projection.AvailableAccessPrograms = &modelWireAccess{
				DaybreakAvailability: (*string)(access.DaybreakAvailability),
			}
			if access.Cyber != nil {
				projection.AvailableAccessPrograms.Cyber = make([]string, len(access.Cyber))
				for i, program := range access.Cyber {
					projection.AvailableAccessPrograms.Cyber[i] = string(program)
				}
			}
		}
		byID[model.ID] = projection
	}
	for _, want := range expected {
		got, present := byID[want.ID]
		if !present || !reflect.DeepEqual(got, want) {
			t.Errorf("%s model %q differs from the raw capability metadata", api, want.ID)
		}
	}
}

func logWireModelInventory(t *testing.T, rows []modelWireRow) {
	t.Helper()
	checks := []struct {
		name     string
		observed func(modelWireRow) bool
	}{
		{"multiAgentVersion", func(row modelWireRow) bool { return row.MultiAgentVersion != nil }},
		{"serviceTiers", func(row modelWireRow) bool { return row.ServiceTiers != nil }},
		{"defaultServiceTier", func(row modelWireRow) bool { return row.DefaultServiceTier != nil }},
		{"modelSpecialty", func(row modelWireRow) bool { return row.ModelSpecialty != nil }},
		{"availableAccessPrograms", func(row modelWireRow) bool { return row.AvailableAccessPrograms != nil }},
		{"availableAccessPrograms.cyber", func(row modelWireRow) bool {
			return row.AvailableAccessPrograms != nil && row.AvailableAccessPrograms.Cyber != nil
		}},
		{"availableAccessPrograms.daybreakAvailability", func(row modelWireRow) bool {
			return row.AvailableAccessPrograms != nil && row.AvailableAccessPrograms.DaybreakAvailability != nil
		}},
	}
	for _, check := range checks {
		count := 0
		for _, row := range rows {
			if check.observed(row) {
				count++
			}
		}
		if count == 0 {
			t.Logf("%s unobserved", check.name)
		} else {
			t.Logf("%s observed on %d/%d models", check.name, count, len(rows))
		}
	}
}
