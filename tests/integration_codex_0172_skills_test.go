//go:build integration

package tests

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	codex "github.com/hishamkaram/codex-agent-sdk-go"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestCodex0172SkillInventoryAndReload(t *testing.T) {
	cli := os.Getenv("CODEX_SDK_0172_CLI")
	if cli == "" {
		t.Skip("set CODEX_SDK_0172_CLI to a native Codex 0.172.0 executable")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("CODEX_SDK_0172_CLI must be absolute")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	home, workspace := t.TempDir(), skillFixturePath(t, t.TempDir())
	env := []string{"CODEX_HOME=" + home, "HOME=" + home, "PATH=" + os.Getenv("PATH")}
	version := exec.CommandContext(ctx, cli, "--version")
	version.Env, version.Dir = env, workspace
	output, err := version.Output()
	if err != nil {
		t.Fatalf("check native Codex version: %v", err)
	}
	if version := strings.TrimSpace(string(output)); version != "codex-cli 0.172.0" {
		t.Fatalf("need Codex 0.172.0, received %q", version)
	}
	t.Log(strings.TrimSpace(string(output)))

	alpha := newSkillFixture(t, ctx, "sdk-fixture-alpha", "Inert fixture skill alpha v1.")
	beta := newSkillFixture(t, ctx, "sdk-fixture-beta", "Inert fixture skill beta v1.")
	opts := types.NewCodexOptions().WithCLIPath(cli).WithCwd(workspace).
		WithEnvReplacement(env...).WithApprovalPolicy(types.ApprovalNever)
	client, err := codex.NewClient(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Close(cleanup); err != nil {
			t.Errorf("close client: %v", err)
		}
	})
	if err := client.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	listOpts := &types.SkillsListOptions{Cwds: []string{alpha.cwd, beta.cwd}}
	list := func() {
		t.Helper()
		groups, err := client.ListSkillsWithOptions(ctx, listOpts)
		if err != nil {
			t.Fatalf("scoped skills/list: %v", err)
		}
		if len(groups) != 2 {
			t.Fatalf("scoped group count = %d, want two", len(groups))
		}
		assertSkillFixture(t, groups[0], alpha, beta.name)
		assertSkillFixture(t, groups[1], beta, alpha.name)
	}
	list()

	// The provider may already have noticed the file edit before reload.
	alpha.description = "Inert fixture skill alpha v2."
	alpha.write(t)
	reload := true
	listOpts.ForceReload = &reload
	list()

	legacyGroups, err := client.ListSkills(ctx)
	if err != nil {
		t.Fatalf("legacy skills/list: %v", err)
	}
	if len(legacyGroups) != 1 || skillFixturePath(t, legacyGroups[0].Cwd) != workspace {
		t.Fatalf("legacy group did not use the configured default cwd: %#v", legacyGroups)
	}
	t.Log("verified group association, updated content after forceReload, and the legacy default cwd")
}

type skillFixture struct {
	cwd         string
	name        string
	description string
}

func newSkillFixture(t *testing.T, ctx context.Context, name, description string) skillFixture {
	t.Helper()
	f := skillFixture{cwd: skillFixturePath(t, t.TempDir()), name: name, description: description}
	if output, err := exec.CommandContext(ctx, "git", "init", "--quiet", f.cwd).CombinedOutput(); err != nil {
		t.Fatalf("initialize isolated skill project: %v: %s", err, output)
	}
	f.write(t)
	return f
}

func (f skillFixture) path() string {
	return filepath.Join(f.cwd, ".agents", "skills", f.name, "SKILL.md")
}

func (f skillFixture) write(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path()), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\nInert SDK integration fixture.\n", f.name, f.description)
	if err := os.WriteFile(f.path(), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func skillFixturePath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve fixture path %q: %v", path, err)
	}
	return resolved
}

func assertSkillFixture(t *testing.T, group types.SkillsCwdGroup, fixture skillFixture, foreignSkill string) {
	t.Helper()
	if skillFixturePath(t, group.Cwd) != fixture.cwd {
		t.Fatalf("group cwd = %q, want %q", group.Cwd, fixture.cwd)
	}
	found := false
	for _, skill := range group.Skills {
		switch skill.Name {
		case foreignSkill:
			t.Errorf("group %q contains %q from the other project", group.Cwd, foreignSkill)
		case fixture.name:
			found = true
			if skill.Description != fixture.description || skillFixturePath(t, skill.Path) != fixture.path() {
				t.Errorf("skill %q has wrong content or path", skill.Name)
			}
		}
	}
	if !found {
		t.Errorf("group %q is missing %q", group.Cwd, fixture.name)
	}
}
