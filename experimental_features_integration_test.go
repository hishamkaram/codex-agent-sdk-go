//go:build integration

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Opt in with an absolute path to Codex CLI 0.174.0 and an existing login.
// Use an ephemeral thread in a disposable workspace. No turns or flag writes.
func TestCodex0174ExperimentalFeatureInventory(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_0174_CLI")
	if cli == "" {
		t.Skip("set CODEX_SDK_0174_CLI to a Codex 0.174.0 executable")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CODEX_SDK_0174_CLI must be absolute")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	workspace := t.TempDir()
	t.Chdir(workspace)
	version, err := exec.CommandContext(ctx, cli, "--version").Output()
	if err != nil || strings.TrimSpace(string(version)) != "codex-cli 0.174.0" {
		t.Fatal("need Codex CLI 0.174.0")
	}

	client, err := NewClient(ctx, types.NewCodexOptions().WithCLIPath(cli).WithCwd(workspace))
	if err != nil {
		t.Fatalf("create client: %T", err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if closeErr := client.Close(cleanup); closeErr != nil {
			t.Errorf("close client: %T", closeErr)
		}
	})
	if connectErr := client.Connect(ctx); connectErr != nil {
		t.Fatalf("connect: %T", connectErr)
	}
	account, err := client.ReadAccount(ctx)
	if err != nil || account.Account.Type == "" {
		t.Fatal("account/read did not confirm authentication")
	}
	t.Log("codex-cli 0.174.0 account/read confirmed authentication")

	global := compareFeatureInventoryPages(t, ctx, client, "")
	all, err := client.ListExperimentalFeatures(ctx)
	if err != nil || !reflect.DeepEqual(all, global) {
		t.Fatalf("aggregate differs from native RPC inventory: rows=%d want=%d error=%T", len(all), len(global), err)
	}

	// ThreadOptions does not expose ephemeral. Request it directly and
	// require provider confirmation before using the returned thread ID.
	raw, err := client.sendRaw(ctx, "FeatureInventoryThread", "thread/start", map[string]any{
		"ephemeral": true, "cwd": workspace, "sandbox": "read-only",
	})
	if err != nil {
		t.Fatalf("start ephemeral thread: %T", err)
	}
	var started struct {
		Thread struct {
			ID        string `json:"id"`
			Ephemeral bool   `json:"ephemeral"`
		} `json:"thread"`
	}
	if json.Unmarshal(raw, &started) != nil || !started.Thread.Ephemeral || started.Thread.ID == "" {
		t.Fatal("thread/start did not confirm an ephemeral thread")
	}
	scoped := compareFeatureInventoryPages(t, ctx, client, started.Thread.ID)
	states := make(map[string]bool, len(global))
	for _, f := range global {
		states[f.Name] = f.Enabled
	}
	differences := 0
	for _, f := range scoped {
		if enabled, ok := states[f.Name]; ok && enabled != f.Enabled {
			differences++
		}
	}
	t.Logf("aggregate matched %d rows, ephemeral thread matched %d rows, differing enabled values=%d", len(all), len(scoped), differences)
	if differences == 0 {
		t.Log("Unverified: this thread has no observed enablement difference from global config")
	}

	// Equal inventories alone cannot show whether the provider sees threadId.
	// Use a thread that is not loaded on this disposable connection.
	const unloaded = "00000000-0000-0000-0000-000000000000"
	_, nativeErr := client.sendRaw(ctx, "FeatureInventoryWire", "experimentalFeature/list", map[string]any{"threadId": unloaded})
	page, sdkErr := client.ListExperimentalFeaturesPage(ctx, &types.ExperimentalFeatureListOptions{ThreadID: unloaded})
	var nativeRPC, sdkRPC *types.RPCError
	if page != nil || !errors.As(nativeErr, &nativeRPC) || !errors.As(sdkErr, &sdkRPC) || nativeRPC.Code != sdkRPC.Code {
		t.Fatalf("expected matching RPC rejection for unloaded thread: native=%T SDK=%T", nativeErr, sdkErr)
	}
	t.Logf("unloaded thread rejected by native RPC and SDK with code %d", sdkRPC.Code)
}

// The native request and row tags are independent of SDK options and JSON tags.
func compareFeatureInventoryPages(t *testing.T, ctx context.Context, client *Client, threadID string) []types.ExperimentalFeature {
	t.Helper()

	limit := uint32(3)
	opts := &types.ExperimentalFeatureListOptions{ThreadID: threadID, Limit: &limit}
	params := map[string]any{"limit": 3}
	if threadID != "" {
		params["threadId"] = threadID
	}
	var all []types.ExperimentalFeature
	for pageNumber := 1; pageNumber <= 100; pageNumber++ {
		raw, err := client.sendRaw(ctx, "FeatureInventoryWire", "experimentalFeature/list", params)
		if err != nil {
			t.Fatalf("native page %d: %T", pageNumber, err)
		}
		var wire struct {
			Data []struct {
				Name           string  `json:"name"`
				Stage          string  `json:"stage"`
				DisplayName    *string `json:"displayName"`
				Description    *string `json:"description"`
				Announcement   *string `json:"announcement"`
				Enabled        bool    `json:"enabled"`
				DefaultEnabled bool    `json:"defaultEnabled"`
			} `json:"data"`
			NextCursor *string `json:"nextCursor"`
		}
		if json.Unmarshal(raw, &wire) != nil || wire.Data == nil || len(wire.Data) > 3 {
			t.Fatalf("invalid native page %d for limit=3", pageNumber)
		}
		got, err := client.ListExperimentalFeaturesPage(ctx, opts)
		if err != nil || len(got.Data) != len(wire.Data) || !reflect.DeepEqual(got.NextCursor, wire.NextCursor) {
			t.Fatalf("SDK page %d count or cursor differs from native RPC, error=%T", pageNumber, err)
		}
		for i, row := range wire.Data {
			want := types.ExperimentalFeature(row)
			if !reflect.DeepEqual(got.Data[i], want) {
				t.Fatalf("SDK page %d row %d differs from native RPC", pageNumber, i)
			}
			all = append(all, want)
		}
		if wire.NextCursor == nil {
			if pageNumber < 2 || len(all) == 0 {
				t.Fatal("limit=3 did not exercise a nonempty, paginated inventory")
			}
			t.Logf("experimentalFeature/list scoped=%t limit=3 matched native RPC pages=%d rows=%d", threadID != "", pageNumber, len(all))
			return all
		}
		params["cursor"] = *wire.NextCursor
		opts.Cursor = got.NextCursor
	}
	t.Fatal("native inventory exceeded 100 pages")
	return nil
}
