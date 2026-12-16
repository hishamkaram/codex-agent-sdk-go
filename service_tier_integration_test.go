//go:build integration

package codex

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

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// This opt-in check consumes two standard-speed turns. It compares the
// selectors on a standard thread without asking for a paid tier.
func TestCodex01773ServiceTier(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_0177_3_CLI")
	if cli == "" || os.Getenv("CODEX_SDK_LIVE_STANDARD_TURNS") != "1" {
		t.Skip("set CODEX_SDK_0177_3_CLI and opt in with CODEX_SDK_LIVE_STANDARD_TURNS=1")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CODEX_SDK_0177_3_CLI must be absolute")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancel()
	work := t.TempDir()
	version := exec.CommandContext(ctx, cli, "--version")
	version.Dir = work
	output, err := version.Output()
	if err != nil || strings.TrimSpace(string(output)) != "codex-cli 0.177.3" {
		t.Fatal("need Codex 0.177.3")
	}
	c, err := NewClient(ctx, types.NewCodexOptions().WithCLIPath(cli).WithCwd(work))
	if err != nil {
		t.Fatalf("new client: %T", err)
	}
	t.Cleanup(func() {
		closeCtx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if closeErr := c.Close(closeCtx); closeErr != nil {
			t.Errorf("close: %T", closeErr)
		}
	})
	if connectErr := c.Connect(ctx); connectErr != nil {
		t.Fatalf("connect: %T", connectErr)
	}
	account, err := c.ReadAccount(ctx)
	if err != nil {
		t.Fatalf("account/read: %T", err)
	}
	if account.Account.Type != "chatgpt" {
		t.Skip("requires ChatGPT authentication")
	}

	// Observe native reset normalization and check the active provider before
	// starting a persisted thread. The probe itself has no model turn.
	raw, err := c.sendRaw(ctx, "checkTier", "thread/start", map[string]any{
		"cwd": work, "ephemeral": true, "sandbox": "read-only", "approvalPolicy": "on-request", "serviceTier": nil,
	})
	if err != nil {
		t.Fatalf("thread/start probe: %T", err)
	}
	var probe struct {
		Provider string `json:"modelProvider"`
		Tier     string `json:"serviceTier"`
	}
	if json.Unmarshal(raw, &probe) != nil || probe.Tier != "default" {
		t.Fatal("expected standard readback for null serviceTier")
	}
	if probe.Provider != "openai" {
		t.Skip("requires the OpenAI provider")
	}
	page, err := c.ListModelsPage(ctx, &types.ModelListOptions{ModelProvider: probe.Provider})
	if err != nil || page == nil || len(page.Data) == 0 {
		t.Fatalf("model/list: no provider inventory, error %T", err)
	}

	standard := types.ServiceTierID("default")
	th, err := c.StartThread(ctx, &types.ThreadOptions{ServiceTier: standard})
	var mismatch *types.ThreadServiceTierMismatchError
	var id string
	if errors.As(err, &mismatch) {
		id = mismatch.ThreadID
	} else if err == nil {
		id = th.ID()
	}
	if id != "" {
		t.Cleanup(func() {
			clean, stop := context.WithTimeout(context.Background(), 30*time.Second)
			defer stop()
			if archiveErr := c.ArchiveThread(clean, id); archiveErr != nil {
				t.Errorf("archive probe thread: %T", archiveErr)
			}
		})
	}
	if err != nil || th.ServiceTier() != standard {
		t.Fatalf("standard start: %T", err)
	}
	for _, opts := range []types.RunOptions{{ServiceTierForTurn: standard}, {ServiceTier: standard}} {
		turn, runErr := th.Run(ctx, "Reply only OK. Do not use any tools.", &opts)
		if runErr != nil || turn.Status != "completed" {
			t.Fatalf("standard turn did not complete: %T", runErr)
		}
		resumed, resumeErr := c.ResumeThread(ctx, id, nil)
		if resumeErr != nil || resumed.ID() != id || resumed.ServiceTier() != standard || th.ServiceTier() != standard {
			t.Fatalf("unexpected tier on loaded resume: %T", resumeErr)
		}
	}
}
