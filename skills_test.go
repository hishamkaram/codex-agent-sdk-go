package codex

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListSkillsPreservesDefaultCwdAndProviderDefaultOptions(t *testing.T) {
	t.Parallel()
	client, peer := setupMockClient(t, types.NewCodexOptions().WithCwd("/default/project"), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[]}`)}
	})
	if _, err := client.ListSkills(t.Context()); err != nil {
		t.Fatal(err)
	}

	cwds := []string{"/work/beta", "/work/alpha"}
	disabled, enabled := false, true
	cases := []struct {
		opts *types.SkillsListOptions
		want string
	}{
		{nil, `{}`},
		{&types.SkillsListOptions{}, `{}`},
		{&types.SkillsListOptions{Cwds: []string{}}, `{}`},
		{&types.SkillsListOptions{Cwds: cwds}, `{"cwds":["/work/beta","/work/alpha"]}`},
		{&types.SkillsListOptions{Cwds: cwds, ForceReload: &disabled}, `{"cwds":["/work/beta","/work/alpha"],"forceReload":false}`},
		{&types.SkillsListOptions{Cwds: cwds, ForceReload: &enabled}, `{"cwds":["/work/beta","/work/alpha"],"forceReload":true}`},
	}
	for i, tc := range cases {
		if _, err := client.ListSkillsWithOptions(t.Context(), tc.opts); err != nil {
			t.Fatalf("options case %d: %v", i, err)
		}
	}

	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "skills/list", "skills/list", "skills/list", "skills/list", "skills/list", "skills/list", "skills/list")
	assertThreadConfigJSON(t, wire[0].Params, `{"cwds":["/default/project"]}`)
	for i, tc := range cases {
		assertThreadConfigJSON(t, wire[i+1].Params, tc.want)
	}
}

func TestListSkillsPreservesProviderMetadata(t *testing.T) {
	t.Parallel()
	// The modern group supplies plugin metadata and explicit nulls. The
	// second group has a legacy row with the same skill name.
	const reply = `{"data":[
		{"cwd":"/work/beta","errors":[{"path":"/work/beta/broken/SKILL.md","message":"missing frontmatter"}],"skills":[
			{"name":"shared","description":"Plugin fixture","shortDescription":"Legacy beta","path":"/work/beta/SKILL.md","scope":"repo","enabled":true,
			 "pluginId":"plugin.beta@marketplace","interface":{"displayName":"Beta","shortDescription":"UI beta","defaultPrompt":"Fixture prompt","brandColor":"#0055ff","iconSmall":"/beta/small.svg","iconLarge":"/beta/large.png","iconSmallUrl":"https://cdn.example.test/small.svg","iconLargeUrl":"https://cdn.example.test/large.png"},
			 "dependencies":{"tools":[{"type":"mcp","value":"fixtureDocs","transport":"streamable_http","url":"https://mcp.example.test"}]}},
			{"name":"nulls","description":"Nullable fixture","path":"/work/beta/nulls/SKILL.md","scope":"user","enabled":false,
			 "pluginId":null,"shortDescription":null,"interface":{"iconSmallUrl":null,"iconLargeUrl":null},"dependencies":null}]},
		{"cwd":"/work/alpha","errors":[],"skills":[
			{"name":"shared","description":"Legacy fixture","path":"/work/alpha/SKILL.md","scope":"project","enabled":true,
			 "interface":{"iconSmall":"/alpha/small.svg","iconLarge":"/alpha/large.png"}}]}
	]}`
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(reply)}
	})
	legacy, err := client.ListSkills(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	assertSkillFixtureGroups(t, legacy)

	scoped, err := client.ListSkillsWithOptions(t.Context(), &types.SkillsListOptions{Cwds: []string{"/work/beta", "/work/alpha"}})
	if err != nil {
		t.Fatal(err)
	}
	assertSkillFixtureGroups(t, scoped)

	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "skills/list", "skills/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"cwds":["/work/beta","/work/alpha"]}`)
}

func assertSkillFixtureGroups(t *testing.T, groups []types.SkillsCwdGroup) {
	t.Helper()
	if len(groups) != 2 || groups[0].Cwd != "/work/beta" || groups[1].Cwd != "/work/alpha" {
		t.Fatalf("group order = %#v", groups)
	}
	beta, alpha := groups[0], groups[1]
	if len(beta.Errors) != 1 || len(alpha.Errors) != 0 || len(beta.Skills) != 2 || len(alpha.Skills) != 1 {
		t.Fatalf("skill or parse error counts = %#v", groups)
	}
	assertThreadConfigJSON(t, beta.Errors[0], `{"path":"/work/beta/broken/SKILL.md","message":"missing frontmatter"}`)
	plugin, nullable, legacy := beta.Skills[0], beta.Skills[1], alpha.Skills[0]
	if plugin.Name != legacy.Name || plugin.Name != "shared" ||
		plugin.Path != "/work/beta/SKILL.md" || legacy.Path != "/work/alpha/SKILL.md" ||
		plugin.Scope != "repo" || legacy.Scope != "project" || !plugin.Enabled || nullable.Enabled {
		t.Fatalf("skill identity did not stay with its group: %#v", groups)
	}
	if plugin.PluginID == nil || *plugin.PluginID != "plugin.beta@marketplace" ||
		plugin.ShortDescription == nil || *plugin.ShortDescription != "Legacy beta" {
		t.Fatalf("plugin metadata = %#v", plugin)
	}
	ui := plugin.Interface
	if ui == nil || ui.DisplayName != "Beta" || ui.ShortDescription != "UI beta" || ui.DefaultPrompt != "Fixture prompt" ||
		ui.BrandColor == nil || *ui.BrandColor != "#0055ff" || ui.IconSmall != "/beta/small.svg" || ui.IconLarge != "/beta/large.png" ||
		ui.IconSmallURL == nil || *ui.IconSmallURL != "https://cdn.example.test/small.svg" ||
		ui.IconLargeURL == nil || *ui.IconLargeURL != "https://cdn.example.test/large.png" {
		t.Fatalf("interface metadata = %#v", ui)
	}
	if plugin.Dependencies == nil || len(plugin.Dependencies.Tools) != 1 {
		t.Fatalf("dependencies = %#v", plugin.Dependencies)
	}
	assertThreadConfigJSON(t, plugin.Dependencies.Tools[0], `{"type":"mcp","value":"fixtureDocs","transport":"streamable_http","url":"https://mcp.example.test"}`)
	for _, skill := range []types.Skill{nullable, legacy} {
		if skill.PluginID != nil || skill.ShortDescription != nil || skill.Dependencies != nil || skill.Interface == nil ||
			skill.Interface.IconSmallURL != nil || skill.Interface.IconLargeURL != nil {
			t.Fatalf("optional metadata was populated for %q", skill.Name)
		}
	}
	if legacy.Interface.IconSmall != "/alpha/small.svg" || legacy.Interface.IconLarge != "/alpha/large.png" {
		t.Fatalf("legacy icon paths = %#v", legacy.Interface)
	}
}

func TestListSkillsWithOptionsFailurePaths(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"canceled", "provider", "decode"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				switch name {
				case "canceled":
					cancel()
					return jsonrpc.Response{}
				case "provider":
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "fixture scan failed"}}
				default:
					return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":"invalid"}`)}
				}
			})
			groups, err := client.ListSkillsWithOptions(ctx, nil)
			if groups != nil || err == nil {
				t.Fatalf("ListSkillsWithOptions = %#v, %v, want no groups and an error", groups, err)
			}
			switch name {
			case "canceled":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("lost cancellation: %v", err)
				}
			case "provider":
				var rpcErr *types.RPCError
				if !errors.As(err, &rpcErr) || rpcErr.Code != -32603 {
					t.Fatalf("lost provider error: %v", err)
				}
			default:
				var decodeErr *json.UnmarshalTypeError
				if !errors.As(err, &decodeErr) || !strings.Contains(err.Error(), "ListSkillsWithOptions") {
					t.Fatalf("lost decode cause or operation: %v", err)
				}
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "skills/list")
		})
	}
}
