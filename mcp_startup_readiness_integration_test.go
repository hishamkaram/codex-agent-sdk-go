//go:build integration

package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const (
	mcpReadinessFixtureEnv = "CODEX_SDK_MCP_READINESS_FIXTURE"
	mcpReadinessServer     = "readiness-fixture"
	mcpReadinessTool       = "sdk_readiness_sentinel"
	mcpReadinessSentinel   = "sdk-readiness-call-ok"
)

type mcpReadinessRPCRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"params"`
}

// TestCodexMCPReadinessStdioFixture reexecutes the test binary as an inert MCP
// server. Mode changes on disk leave the transport cache key unchanged.
func TestCodexMCPReadinessStdioFixture(t *testing.T) {
	stateDir := os.Getenv(mcpReadinessFixtureEnv)
	if stateDir == "" {
		t.Skip("stdio subprocess entry point")
	}
	writeMCPReadinessMarker(filepath.Join(stateDir, fmt.Sprintf("spawn-%d", os.Getpid())))
	mode, err := os.ReadFile(filepath.Join(stateDir, "mode"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	scanner := bufio.NewScanner(os.Stdin)
	writer := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var req mcpReadinessRPCRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(req.ID) == 0 {
			continue
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			if string(mode) == "hold" {
				writeMCPReadinessMarker(filepath.Join(stateDir, "handshake-held"))
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				err := waitForMCPReadinessMarker(ctx, filepath.Join(stateDir, "release"))
				cancel()
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
			}
			if len(mode) != 0 {
				resp["error"] = map[string]any{"code": -32603, "message": "fixture rejected initialize"}
				break
			}
			resp["result"] = map[string]any{
				"protocolVersion": req.Params.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]string{"name": mcpReadinessServer, "version": "1"},
			}
		case "tools/list":
			resp["result"] = map[string]any{"tools": []map[string]any{{
				"name":        mcpReadinessTool,
				"description": "Returns an inert test marker.",
				"inputSchema": map[string]string{"type": "object"},
			}}}
		case "tools/call":
			resp["result"] = map[string]any{
				"content": []map[string]string{{"type": "text", "text": mcpReadinessSentinel}},
				"isError": false,
			}
		case "ping":
			resp["result"] = map[string]any{}
		default:
			resp["error"] = map[string]any{"code": -32601, "message": "unsupported fixture method"}
		}
		if err := writer.Encode(resp); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func writeMCPReadinessMarker(path string) {
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func waitForMCPReadinessMarker(ctx context.Context, path string) error {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func mcpReadinessFixture(t *testing.T, dir string, required bool, readiness types.MCPStartupReadiness) types.McpStdioConfig {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return types.McpStdioConfig{
		Command:          binary,
		Args:             []string{"-test.run=^TestCodexMCPReadinessStdioFixture$"},
		Required:         &required,
		StartupReadiness: readiness,
		StartupTimeoutMs: 12000,
		EnvironmentVariables: map[string]string{
			mcpReadinessFixtureEnv: dir,
			"GORACE":               "atexit_sleep_ms=0",
		},
	}
}

func assertMCPReadinessSpawns(t *testing.T, dir string, want int) {
	t.Helper()
	spawns, err := filepath.Glob(filepath.Join(dir, "spawn-*"))
	if err != nil || len(spawns) != want {
		t.Fatalf("fixture spawns = %v, want %d distinct processes, glob error %v", spawns, want, err)
	}
}

func connectMCPReadinessClient(t *testing.T, ctx context.Context, envVar, version string) *Client {
	t.Helper()
	cli := os.Getenv(envVar)
	if cli == "" {
		t.Skipf("set %s to a native Codex %s executable", envVar, version)
	}
	if !filepath.IsAbs(cli) {
		t.Fatalf("%s must be an absolute path", envVar)
	}
	home, workspace := t.TempDir(), t.TempDir()
	env := []string{"CODEX_HOME=" + home, "HOME=" + home, "PATH=" + os.Getenv("PATH")}
	probe := exec.CommandContext(ctx, cli, "--version")
	probe.Env, probe.Dir = env, workspace
	got, err := probe.Output()
	if err != nil || strings.TrimSpace(string(got)) != "codex-cli "+version {
		t.Fatalf("need Codex %s, version output %q, error %v", version, got, err)
	}

	client, err := NewClient(ctx, types.NewCodexOptions().WithCLIPath(cli).WithCwd(workspace).
		WithEnvReplacement(env...).WithSandbox(types.SandboxReadOnly).WithApprovalPolicy(types.ApprovalNever))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Close(closeCtx); err != nil {
			t.Errorf("close client: %v", err)
		}
	})
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("native CLI: %s", version)
	return client
}

func assertMCPReadinessCheckpoint(t *testing.T, ctx context.Context, events <-chan ThreadEventEnvelope, threadID string) {
	t.Helper()
	started := false
	for {
		select {
		case envelope, ok := <-events:
			if !ok || envelope.Err != nil {
				t.Fatalf("MCP startup events unavailable: %v", envelope.Err)
			}
			update, ok := envelope.Event.(*types.MCPServerStartupStatusUpdated)
			if !ok || envelope.ThreadID != threadID {
				continue
			}
			if update.Name == mcpReadinessServer && string(update.Status) == `"starting"` {
				t.Fatal("warm fixture was included in the initial eager startup batch")
			}
			if update.Name == "checkpoint" {
				switch string(update.Status) {
				case `"starting"`:
					started = true
				case `"ready"`:
					if !started {
						t.Fatal("checkpoint became ready without its starting notification")
					}
					return
				case `"failed"`, `"cancelled"`:
					t.Fatalf("eager checkpoint failed with status %s", update.Status)
				}
			}
		case <-ctx.Done():
			t.Fatalf("waiting for eager MCP startup checkpoint: %v", ctx.Err())
		}
	}
}

func assertMCPReadinessProviderFailure(t *testing.T, err error) {
	t.Helper()
	var rpcErr *types.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != -32603 || !strings.Contains(rpcErr.Message, "required MCP servers failed") {
		t.Fatalf("StartThread error = %v, want required MCP startup RPC failure", err)
	}
}

func TestCodex0172MCPStartupReadiness(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	client := connectMCPReadinessClient(t, ctx, "CODEX_SDK_0172_CLI", "0.172.0")
	events, err := client.SubscribeThreadEvents(ctx, 128)
	if err != nil {
		t.Fatal(err)
	}

	stateDir := t.TempDir()
	options := func(required bool, readiness types.MCPStartupReadiness, withCheckpoint bool) *types.ThreadOptions {
		servers := map[string]types.McpServerConfig{
			mcpReadinessServer: mcpReadinessFixture(t, stateDir, required, readiness),
		}
		if withCheckpoint {
			servers["checkpoint"] = mcpReadinessFixture(t, t.TempDir(), true, types.MCPStartupReadinessConnection)
		}
		return &types.ThreadOptions{MCPServers: servers}
	}
	start := func(opts *types.ThreadOptions) *Thread {
		t.Helper()
		thread, err := client.StartThread(ctx, opts)
		if err != nil {
			t.Fatalf("StartThread: %v", err)
		}
		return thread
	}
	unsubscribe := func(thread *Thread) {
		t.Helper()
		// There is no public unsubscribe API. Keep the provider's process-scoped
		// cache alive while releasing this thread's connection.
		raw, err := client.sendRaw(ctx, "testThreadUnsubscribe", "thread/unsubscribe", map[string]string{"threadId": thread.ID()})
		if err != nil {
			t.Fatal(err)
		}
		var response struct {
			Status string `json:"status"`
		}
		if err := json.Unmarshal(raw, &response); err != nil || response.Status != "unsubscribed" {
			t.Fatalf("unsubscribe returned status %q, decode error %v", response.Status, err)
		}
	}

	prime := start(options(true, types.MCPStartupReadinessConnection, false))
	page, err := client.ListMCPServerStatusPage(ctx, &types.MCPServerStatusListOptions{
		ThreadID: prime.ID(), ServerName: mcpReadinessServer, Detail: types.MCPServerStatusDetailToolsAndAuthOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 {
		t.Fatalf("expected one MCP status row, got %d", len(page.Data))
	}
	row := page.Data[0]
	if row.RuntimeStatus == nil || *row.RuntimeStatus != types.MCPServerRuntimeStatusConnected ||
		row.Tools[mcpReadinessTool] == nil || row.ToolsError != nil {
		t.Fatal("cold required startup did not publish the connected fixture catalog")
	}
	assertMCPReadinessSpawns(t, stateDir, 1)
	unsubscribe(prime)

	// The provider emits all eager startup announcements before any eager server
	// reports ready. A named inventory query can trigger a dormant stdio launch.
	optional := start(options(false, types.MCPStartupReadinessConnection, true))
	assertMCPReadinessCheckpoint(t, ctx, events, optional.ID())
	assertMCPReadinessSpawns(t, stateDir, 1)
	raw, err := client.sendRaw(ctx, "testMCPToolCall", "mcpServer/tool/call", map[string]string{
		"threadId": optional.ID(), "server": mcpReadinessServer, "tool": mcpReadinessTool,
	})
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.IsError || len(reply.Content) != 1 ||
		reply.Content[0].Type != "text" || reply.Content[0].Text != mcpReadinessSentinel {
		t.Fatalf("first tool call did not return the fixture sentinel (decode error %v)", err)
	}
	assertMCPReadinessSpawns(t, stateDir, 2)
	unsubscribe(optional)
	t.Log("optional fixture deferred through eager startup and its first tool call launched a fresh process")

	if err := os.WriteFile(filepath.Join(stateDir, "mode"), []byte("fail"), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog := start(options(true, types.MCPStartupReadinessCatalog, true))
	assertMCPReadinessCheckpoint(t, ctx, events, catalog.ID())
	assertMCPReadinessSpawns(t, stateDir, 2)
	unsubscribe(catalog)
	t.Log("warm required catalog satisfied startup without a fresh connection")

	if err := os.WriteFile(filepath.Join(stateDir, "mode"), []byte("hold"), 0o600); err != nil {
		t.Fatal(err)
	}
	requiredOptions := options(true, types.MCPStartupReadinessConnection, false)
	startCtx, stopStart := context.WithCancel(ctx)
	outcome := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		_, err := client.StartThread(startCtx, requiredOptions)
		outcome <- err
	}()
	defer func() {
		stopStart()
		<-exited
	}()
	markerCtx, stopMarker := context.WithTimeout(ctx, 10*time.Second)
	defer stopMarker()
	if err := waitForMCPReadinessMarker(markerCtx, filepath.Join(stateDir, "handshake-held")); err != nil {
		t.Fatalf("required connection did not reach a fresh handshake: %v", err)
	}
	assertMCPReadinessSpawns(t, stateDir, 3)
	select {
	case err := <-outcome:
		t.Fatalf("StartThread returned during a held handshake: %v", err)
	default:
	}
	if err := os.WriteFile(filepath.Join(stateDir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-outcome:
		assertMCPReadinessProviderFailure(t, err)
	case <-ctx.Done():
		t.Fatalf("required startup did not return after handshake failed: %v", ctx.Err())
	}
	t.Log("warm required connection started a fresh handshake and rejected the thread on failure")
}

func TestCodexMCPStartupReadinessEpochs(t *testing.T) {
	for _, tc := range []struct {
		version, envVar string
		supports        bool
	}{
		{"0.144.1", "CODEX_SDK_0144_CLI", false},
		{"0.157.1", "CODEX_SDK_0157_CLI", false},
		{"0.158.0", "CODEX_SDK_0158_CLI", true},
		{"0.171.0", "CODEX_SDK_0171_CLI", true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			client := connectMCPReadinessClient(t, ctx, tc.envVar, tc.version)
			dir := t.TempDir()
			config := mcpReadinessFixture(t, dir, true, types.MCPStartupReadinessConnection)
			start := func() (*Thread, error) {
				return client.StartThread(ctx, &types.ThreadOptions{
					MCPServers: map[string]types.McpServerConfig{mcpReadinessServer: config},
				})
			}

			thread, err := start()
			wantSpawns := 1
			if tc.supports {
				if err != nil || thread == nil || thread.ID() == "" {
					t.Fatalf("explicit readiness did not start a healthy thread: %v", err)
				}
				wantSpawns++
			} else {
				if !types.IsUnsupportedMCPStartupReadinessError(err) {
					t.Fatalf("older peer error = %v, want UnsupportedMCPStartupReadinessError", err)
				}
				assertMCPReadinessSpawns(t, dir, 0)
				config.StartupReadiness = ""
			}
			if err := os.WriteFile(filepath.Join(dir, "mode"), []byte("fail"), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = start()
			assertMCPReadinessProviderFailure(t, err)
			assertMCPReadinessSpawns(t, dir, wantSpawns)
		})
	}
}
