package codex

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestInitAgentsMD_FreshDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	c := &Client{} // no wire access needed — helper is pure local
	if err := c.InitAgentsMD(context.Background(), dir, nil); err != nil {
		t.Fatalf("InitAgentsMD: %v", err)
	}
	target := filepath.Join(dir, "AGENTS.md")
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if !strings.HasPrefix(string(content), "# AGENTS.md") {
		t.Errorf("template missing '# AGENTS.md' header: %q", string(content[:50]))
	}
	if !strings.Contains(string(content), "## Project Overview") {
		t.Error("template missing 'Project Overview' section")
	}
}

func TestGitDiffToRemote_NotConnected(t *testing.T) {
	t.Parallel()
	c, _ := NewClient(context.Background(), types.NewCodexOptions())
	_, err := c.GitDiffToRemote(context.Background(), "/some/path")
	if err == nil {
		t.Fatal("expected error on not-connected")
	}
	if !strings.Contains(err.Error(), "not connected") {
		t.Errorf("err = %q", err)
	}
}

func TestGitDiffToRemote_EmptyCwdErrors(t *testing.T) {
	t.Parallel()
	c, _ := NewClient(context.Background(), types.NewCodexOptions())
	_, err := c.GitDiffToRemote(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty cwd")
	}
	if !strings.Contains(err.Error(), "cwd must not be empty") {
		t.Errorf("err = %q", err)
	}
}

// threadWithCwd builds a Thread stub with just enough state for
// GitDiff's local-only path (no client, no dispatcher).
func threadWithCwd(cwd string) *Thread {
	th := newThread(nil, "test")
	th.cwd = cwd
	return th
}

func TestThread_GitDiff_NonGitCwd(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Plain tempdir, not a git repo.
	th := threadWithCwd(dir)

	_, err := th.GitDiff(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error in non-git cwd")
	}
	if !strings.Contains(err.Error(), "git exited") {
		t.Errorf("err = %q, want 'git exited N'", err)
	}
}

func TestThread_GitDiff_EmptyCwdErrors(t *testing.T) {
	t.Parallel()
	th := threadWithCwd("")
	_, err := th.GitDiff(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error for empty cwd")
	}
	if !strings.Contains(err.Error(), "thread cwd is empty") {
		t.Errorf("err = %q", err)
	}
}

func TestThread_GitDiff_ClosedThreadErrors(t *testing.T) {
	t.Parallel()
	th := threadWithCwd("/some/path")
	th.record.Close()
	_, err := th.GitDiff(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error on closed thread")
	}
	if !strings.Contains(err.Error(), "thread closed") {
		t.Errorf("err = %q", err)
	}
}

func TestThread_GitDiffUsesProviderCwd(t *testing.T) {
	t.Parallel()

	launch := gitDiffWorkspace(t, "launch-only")
	effective := gitDiffWorkspace(t, "provider-only")
	replies := make(map[string]json.RawMessage)
	for method, id := range map[string]string{"thread/resume": "saved", "thread/fork": "child"} {
		result, err := json.Marshal(map[string]any{
			"thread": map[string]string{"id": id},
			"cwd":    effective,
		})
		if err != nil {
			t.Fatal(err)
		}
		replies[method] = result
	}
	client, server := setupMockClient(t, types.NewCodexOptions().WithCwd(launch), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: replies[req.Method]}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	thread, err := client.ResumeThread(ctx, "saved", nil)
	if err != nil {
		t.Fatal(err)
	}
	child, _, err := client.ForkThread(ctx, thread.ID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, handle := range []*Thread{thread, child} {
		diff, err := handle.GitDiff(ctx, nil)
		if err != nil {
			t.Errorf("GitDiff on %s: %v", handle.ID(), err)
			continue
		}
		if !strings.Contains(diff.Stdout, "provider-only") || strings.Contains(diff.Stdout, "launch-only") {
			t.Errorf("GitDiff on %s used the wrong checkout: %s", handle.ID(), diff.Stdout)
		}
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "thread/resume", "thread/fork")
	assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"saved"}`)
}

func gitDiffWorkspace(t *testing.T, marker string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	dir := t.TempDir()
	path := filepath.Join(dir, "marker.txt")
	if err := os.WriteFile(path, []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"add", "--", "marker.txt"}} {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	if err := os.WriteFile(path, []byte(marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestThread_GitDiffRejectsUnusableCwdBeforeGit(t *testing.T) {
	// If Git is invoked, resolving its executable fails because PATH is empty.
	t.Setenv("PATH", t.TempDir())
	foreign := `C:\foreign\project`
	if runtime.GOOS == "windows" {
		foreign = "/foreign/project"
	}
	for _, cwd := range []string{"", "relative/project", foreign, filepath.Join(t.TempDir(), "nul\x00byte")} {
		diff, err := threadWithCwd(cwd).GitDiff(t.Context(), nil)
		if diff != nil || err == nil || !strings.Contains(err.Error(), "thread cwd") {
			t.Errorf("GitDiff with cwd %q = %+v, %v, want cwd validation before invoking Git", cwd, diff, err)
		}
	}
}
