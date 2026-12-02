//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	codex "github.com/hishamkaram/codex-agent-sdk-go"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestIntCmd_WriteConfigValue_RoundTrip(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)

	// Read current model, write it back (semantic no-op, byte-protected).
	cfg, err := c.ReadConfig(context.Background())
	if err != nil {
		t.Fatalf("ReadConfig: %v", err)
	}
	model := "gpt-5.4"
	if cfg.Model != nil && *cfg.Model != "" {
		model = *cfg.Model
	}
	resp, err := c.WriteConfigValue(context.Background(), "model", model, types.MergeReplace)
	if err != nil {
		t.Fatalf("WriteConfigValue: %v", err)
	}
	if resp == nil || resp.Status == "" {
		t.Errorf("expected ConfigWriteResponse with Status populated, got %+v", resp)
	}
	t.Logf("round-tripped model=%q status=%q", model, resp.Status)
}

func TestCodex0172ConfigWriteOverride(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_0172_CLI")
	if cli == "" {
		t.Skip("set CODEX_SDK_0172_CLI to a native Codex 0.172.0 executable")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CODEX_SDK_0172_CLI must be absolute")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()

	home, workspace := t.TempDir(), t.TempDir()
	env := []string{"HOME=" + home, "CODEX_HOME=" + home, "PATH=" + os.Getenv("PATH")}
	version := exec.CommandContext(ctx, cli, "--version")
	version.Env = env
	version.Dir = workspace
	out, err := version.Output()
	if err != nil || strings.TrimSpace(string(out)) != "codex-cli 0.172.0" {
		t.Fatalf("need native Codex 0.172.0, version output %q, error %v", out, err)
	}

	const effectiveModel = "sdk-fixture-effective-model"
	opts := types.NewCodexOptions().WithCLIPath(cli).WithCwd(workspace).
		WithEnvReplacement(env...).WithExtraArgs("-c", `model="`+effectiveModel+`"`)
	client, err := codex.NewClient(ctx, opts)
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

	assertValues := func(savedModel string) {
		t.Helper()
		stored, err := os.ReadFile(filepath.Join(home, "config.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(stored), `model = "`+savedModel+`"`) {
			t.Fatalf("config.toml did not contain persisted model %q", savedModel)
		}
		config, err := client.ReadConfig(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if config.Model == nil || *config.Model != effectiveModel {
			t.Fatalf("effective model did not match session model %q", effectiveModel)
		}
	}

	const savedByWrite = "sdk-fixture-saved-by-write"
	result, err := client.WriteConfigValue(ctx, "model", savedByWrite, types.MergeReplace)
	if err != nil {
		t.Fatal(err)
	}
	if metadata := result.OverriddenMetadata; result.Status != "okOverridden" || metadata == nil || string(metadata.EffectiveValue) != `"`+effectiveModel+`"` {
		t.Fatalf("Codex did not report okOverridden and the session model")
	}
	var layer struct {
		Name struct {
			Type string `json:"type"`
		} `json:"name"`
	}
	if err := json.Unmarshal(result.OverriddenMetadata.OverridingLayer, &layer); err != nil || layer.Name.Type != "sessionFlags" {
		t.Fatalf("expected sessionFlags overriding layer, decode error = %v", err)
	}
	assertValues(savedByWrite)

	const savedBySetter = "sdk-fixture-saved-by-setter"
	err = client.SetModel(ctx, savedBySetter)
	var override *types.ConfigWriteOverriddenError
	if !errors.As(err, &override) || override.KeyPath != "model" {
		t.Fatalf("SetModel error = %v, want typed override for model", err)
	}
	assertValues(savedBySetter)
	t.Log("Codex 0.172.0 returned sessionFlags override metadata and persisted both writes while retaining the effective session model")
}

func TestIntCmd_WriteConfigValue_UnknownKey(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	// Codex 0.121.0 may either silently accept or reject unknown
	// top-level keys. The test asserts the behavior is deterministic
	// (no panic) — actual semantics are documented from the response.
	_, err := c.WriteConfigValue(context.Background(), "_v040_test_marker_does_not_exist", "x", types.MergeReplace)
	if err != nil {
		t.Logf("unknown-key write rejected (expected): %v", err)
		return
	}
	t.Logf("unknown-key write silently accepted by codex 0.121.0")
}

func TestIntCmd_WriteConfigValue_EmptyKeyPath(t *testing.T) {
	c := connectReadOnlyClient(t)
	_, err := c.WriteConfigValue(context.Background(), "", "x", types.MergeReplace)
	if err == nil {
		t.Fatal("expected error for empty keyPath")
	}
	if !strings.Contains(err.Error(), "keyPath must not be empty") {
		t.Errorf("err = %q, want 'keyPath must not be empty'", err)
	}
}

func TestIntCmd_SetModel_RoundTrip(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	cfg, _ := c.ReadConfig(context.Background())
	model := "gpt-5.4"
	if cfg != nil && cfg.Model != nil && *cfg.Model != "" {
		model = *cfg.Model
	}
	if err := c.SetModel(context.Background(), model); err != nil {
		t.Fatalf("SetModel: %v", err)
	}
}

func TestIntCmd_SetApprovalPolicy_RoundTrip(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	if err := c.SetApprovalPolicy(context.Background(), types.ApprovalOnRequest); err != nil {
		t.Fatalf("SetApprovalPolicy: %v", err)
	}
}

func TestIntCmd_SetSandbox_RoundTrip(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	if err := c.SetSandbox(context.Background(), types.SandboxReadOnly); err != nil {
		t.Fatalf("SetSandbox: %v", err)
	}
}

func TestIntCmd_WriteConfigBatch_Happy(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	cfg, _ := c.ReadConfig(context.Background())
	model := "gpt-5.4"
	if cfg != nil && cfg.Model != nil && *cfg.Model != "" {
		model = *cfg.Model
	}
	resp, err := c.WriteConfigBatch(context.Background(), []types.ConfigEntry{
		{KeyPath: "model", Value: model}, // mergeStrategy defaulted by SDK
		{KeyPath: "approval_policy", Value: "on-request", MergeStrategy: types.MergeReplace},
	})
	if err != nil {
		t.Fatalf("WriteConfigBatch: %v", err)
	}
	if resp == nil || resp.Status == "" {
		t.Errorf("expected ConfigWriteResponse with Status populated, got %+v", resp)
	}
}

func TestIntCmd_WriteConfigBatch_EmptyEdits(t *testing.T) {
	c := connectReadOnlyClient(t)
	_, err := c.WriteConfigBatch(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for empty edits")
	}
	if !strings.Contains(err.Error(), "edits must not be empty") {
		t.Errorf("err = %q", err)
	}
}

// ====================================================================
// SetExperimentalFeature (mutating — safety net)
// ====================================================================

func TestIntCmd_SetExperimentalFeature_ToggleOnOff(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	// codex 0.121.0 supports SetExperimentalFeature only for a small
	// set of "runtime-toggleable" features (the rest must be edited
	// in config.toml). Probed live error message:
	//   "currently supported features are apps, plugins, tool_search,
	//    tool_suggest, tool_call_mcp_elicitation"
	// Pick tool_search — defaults to false, can be toggled and
	// restored without disturbing user-visible behavior.
	feats, err := c.ListExperimentalFeatures(context.Background())
	if err != nil {
		t.Fatalf("ListExperimentalFeatures: %v", err)
	}
	var target *types.ExperimentalFeature
	for i, f := range feats {
		if f.Name == "tool_search" {
			target = &feats[i]
			break
		}
	}
	if target == nil {
		t.Skip("tool_search feature not present; codex schema may have changed")
	}
	original := target.Enabled
	if err := c.SetExperimentalFeature(context.Background(), target.Name, !original); err != nil {
		t.Fatalf("SetExperimentalFeature toggle: %v", err)
	}
	if err := c.SetExperimentalFeature(context.Background(), target.Name, original); err != nil {
		t.Fatalf("SetExperimentalFeature restore: %v", err)
	}
	t.Logf("toggled %q on/off cleanly", target.Name)
}

func TestIntCmd_SetExperimentalFeature_FormerlyUnsupportedFeature(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	// Codex 0.144.1 accepts shell_tool through the runtime enablement API;
	// older peers rejected this feature even though they listed it.
	features, err := c.ListExperimentalFeatures(context.Background())
	if err != nil {
		t.Fatalf("ListExperimentalFeatures: %v", err)
	}
	var target *types.ExperimentalFeature
	for i := range features {
		if features[i].Name == "shell_tool" {
			target = &features[i]
			break
		}
	}
	if target == nil {
		t.Skip("shell_tool feature not present")
	}
	if err := c.SetExperimentalFeature(context.Background(), target.Name, !target.Enabled); err != nil {
		t.Fatalf("toggle formerly unsupported feature: %v", err)
	}
	if err := c.SetExperimentalFeature(context.Background(), target.Name, target.Enabled); err != nil {
		t.Fatalf("restore formerly unsupported feature: %v", err)
	}
}

func TestIntCmd_SetExperimentalFeatures_Bulk(t *testing.T) {
	safetyNetCodexConfig(t)
	c := connectReadOnlyClient(t)
	// Toggle two features at once, then restore.
	feats, _ := c.ListExperimentalFeatures(context.Background())
	original := map[string]bool{}
	updates := map[string]bool{}
	for _, f := range feats {
		if f.Name == "tool_search" || f.Name == "tool_suggest" {
			original[f.Name] = f.Enabled
			updates[f.Name] = !f.Enabled
		}
	}
	if len(updates) < 2 {
		t.Skip("tool_search + tool_suggest not both present in this codex version")
	}
	if err := c.SetExperimentalFeatures(context.Background(), updates); err != nil {
		t.Fatalf("bulk toggle: %v", err)
	}
	if err := c.SetExperimentalFeatures(context.Background(), original); err != nil {
		t.Fatalf("bulk restore: %v", err)
	}
}

func TestIntCmd_SetExperimentalFeatures_EmptyMap(t *testing.T) {
	c := connectReadOnlyClient(t)
	// Empty map is documented as a no-op probe — must NOT error.
	if err := c.SetExperimentalFeatures(context.Background(), nil); err != nil {
		t.Fatalf("empty enablement should be a no-op, got: %v", err)
	}
}

func TestIntCmd_SetExperimentalFeature_EmptyName(t *testing.T) {
	c := connectReadOnlyClient(t)
	err := c.SetExperimentalFeature(context.Background(), "", true)
	if err == nil {
		t.Fatal("expected error")
	}
}

// ====================================================================
// UploadFeedback (sends to OpenAI servers — opt-in only)
// ====================================================================
