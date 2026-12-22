package threadconfig

import (
	"context"
	"errors"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func requireThreadStartParams(t *testing.T, defaults *types.CodexOptions, opts *types.ThreadOptions) map[string]any {
	t.Helper()
	request, err := BuildCreation(defaults, opts, "")
	if err != nil {
		t.Fatal(err)
	}
	return request.Params
}

func TestBuildThreadStartParams_DefaultsAndOverrides(t *testing.T) {
	t.Parallel()
	clientOpts := types.NewCodexOptions().
		WithModel("gpt-5.4").
		WithCwd("/default/cwd").
		WithSandbox(types.SandboxReadOnly).
		WithApprovalPolicy(types.ApprovalOnRequest)

	// No per-call overrides — should use client defaults.
	p1 := requireThreadStartParams(t, clientOpts, nil)
	if p1["model"] != "gpt-5.4" || p1["cwd"] != "/default/cwd" {
		t.Fatalf("defaults: %+v", p1)
	}
	if p1["sandbox"] != string(types.SandboxReadOnly) {
		t.Fatalf("sandbox default: %v", p1["sandbox"])
	}

	// Per-call overrides — should win.
	p2 := requireThreadStartParams(t, clientOpts, &types.ThreadOptions{
		Model:          "gpt-5.3-codex",
		Cwd:            "/override",
		Sandbox:        types.SandboxWorkspaceWrite,
		ApprovalPolicy: types.ApprovalUntrusted,
	})
	if p2["model"] != "gpt-5.3-codex" || p2["cwd"] != "/override" {
		t.Fatalf("override: %+v", p2)
	}
	if p2["sandbox"] != string(types.SandboxWorkspaceWrite) {
		t.Fatalf("sandbox override: %v", p2["sandbox"])
	}
	if p2["approvalPolicy"] != string(types.ApprovalUntrusted) {
		t.Fatalf("policy override: %v", p2["approvalPolicy"])
	}
}

func TestBuildThreadStartParams_DefaultMCPServers(t *testing.T) {
	t.Parallel()

	defaultServers := map[string]types.McpServerConfig{
		"local": types.McpStdioConfig{Command: "mcp-local", Args: []string{"--stdio"}},
	}
	p := requireThreadStartParams(t,
		types.NewCodexOptions().
			WithModel("gpt-5.4").
			WithCwd("/repo").
			WithSandbox(types.SandboxReadOnly).
			WithApprovalPolicy(types.ApprovalOnRequest).
			WithMCPServers(defaultServers),
		nil,
	)
	if p["model"] != "gpt-5.4" || p["cwd"] != "/repo" {
		t.Fatalf("model/cwd changed while adding MCP config: %+v", p)
	}
	if p["sandbox"] != string(types.SandboxReadOnly) || p["approvalPolicy"] != string(types.ApprovalOnRequest) {
		t.Fatalf("sandbox/approval changed while adding MCP config: %+v", p)
	}

	assertThreadConfigJSON(t, p["config"], `{"mcp_servers":{"local":{"command":"mcp-local","args":["--stdio"]}}}`)
}

func TestBuildThreadStartParams_PerThreadMCPServersOverrideDefaults(t *testing.T) {
	t.Parallel()

	defaultServers := map[string]types.McpServerConfig{
		"default": types.McpStdioConfig{Command: "default-mcp"},
	}
	threadServers := map[string]types.McpServerConfig{
		"thread": types.McpStreamableHTTPConfig{URL: "http://127.0.0.1:8080/mcp"},
	}
	p := requireThreadStartParams(t,
		types.NewCodexOptions().WithMCPServers(defaultServers),
		&types.ThreadOptions{MCPServers: threadServers},
	)

	assertThreadConfigJSON(t, p["config"], `{"mcp_servers":{"thread":{"url":"http://127.0.0.1:8080/mcp"}}}`)
}

func TestBuildThreadStartParams_EmptyThreadMCPServersPreserveDefaults(t *testing.T) {
	t.Parallel()

	defaultServers := map[string]types.McpServerConfig{
		"default": types.McpStdioConfig{Command: "default-mcp"},
	}
	p := requireThreadStartParams(t,
		types.NewCodexOptions().WithMCPServers(defaultServers),
		&types.ThreadOptions{MCPServers: map[string]types.McpServerConfig{}},
	)

	assertThreadConfigJSON(t, p["config"], `{"mcp_servers":{"default":{"command":"default-mcp"}}}`)
}

func TestBuildThreadStartParams_GranularApprovalPolicyUsesStructuredObject(t *testing.T) {
	t.Parallel()

	p1 := requireThreadStartParams(t, &types.CodexOptions{DefaultApprovalPolicy: types.ApprovalGranular}, nil)
	assertGranularApprovalPolicyValue(t, p1["approvalPolicy"])

	p2 := requireThreadStartParams(t,
		&types.CodexOptions{DefaultApprovalPolicy: types.ApprovalOnRequest},
		&types.ThreadOptions{ApprovalPolicy: types.ApprovalGranular},
	)
	assertGranularApprovalPolicyValue(t, p2["approvalPolicy"])
}

func TestBuildThreadStartParams_EmptyClientOptsNoKeys(t *testing.T) {
	t.Parallel()
	clientOpts := &types.CodexOptions{} // no defaults
	p := requireThreadStartParams(t, clientOpts, nil)
	if len(p) != 0 {
		t.Fatalf("expected empty params, got %+v", p)
	}
}

func TestBuildIsolatedReviewer(t *testing.T) {
	t.Parallel()
	cb := func(context.Context, types.ReviewerCall) (types.ReviewerResult, error) {
		return types.ReviewerResult{Text: "fixture"}, nil
	}
	fn := types.ReviewerFunction{Name: "get_evidence", Description: "Return fixture evidence", Call: cb}
	opts := types.IsolatedReviewerOptions{BaseInstructions: "Review only supplied evidence.", DeveloperInstructions: "No external actions.", Functions: []types.ReviewerFunction{fn}}
	defaults := types.NewCodexOptions().WithCwd("/launch")
	request, err := BuildReviewer(defaults, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.Functions[0].Call = nil
	if request.Functions["get_evidence"] == nil {
		t.Fatal("caller mutated registered callback")
	}
	assertThreadConfigJSON(t, request.Params, `{
 "isolatedDynamicTools":true,"ephemeral":true,"environments":[],
 "sandbox":"read-only","approvalPolicy":"on-request",
 "baseInstructions":"Review only supplied evidence.","developerInstructions":"No external actions.",
 "dynamicTools":[{"type":"function","name":"get_evidence","description":"Return fixture evidence","inputSchema":{"type":"object","properties":{},"additionalProperties":false}}]}`)
	ordinary := requireThreadStartParams(t, defaults, nil)
	assertThreadConfigJSON(t, ordinary, `{"sandbox":"read-only","approvalPolicy":"on-request","cwd":"/launch"}`)
	opts.Functions[0] = fn
	for name, client := range map[string]*types.CodexOptions{
		"mcp":           types.NewCodexOptions().WithMCPServers(map[string]types.McpServerConfig{"server": types.McpStdioConfig{Command: "example"}}),
		"config":        types.NewCodexOptions().WithReasoningEffort("low"),
		"search":        types.NewCodexOptions().WithWebSearchMode("live"),
		"workspace":     types.NewCodexOptions().WithSandbox(types.SandboxWorkspaceWrite),
		"policy":        types.NewCodexOptions().WithApprovalPolicy(types.ApprovalNever),
		"hook":          types.NewCodexOptions().WithHooks(true),
		"feature":       types.NewCodexOptions().WithFeatureEnabled("extra"),
		"notifications": types.NewCodexOptions().WithOptOutNotificationMethods("turn/started"),
	} {
		if _, buildErr := BuildReviewer(client, opts); buildErr == nil {
			t.Errorf("accepted incompatible %s", name)
		}
	}
	for name, change := range map[string]func(*types.IsolatedReviewerOptions){
		"blank base":      func(o *types.IsolatedReviewerOptions) { o.BaseInstructions = " " },
		"blank developer": func(o *types.IsolatedReviewerOptions) { o.DeveloperInstructions = "" },
		"empty":           func(o *types.IsolatedReviewerOptions) { o.Functions = nil },
		"duplicate":       func(o *types.IsolatedReviewerOptions) { o.Functions = []types.ReviewerFunction{fn, fn} },
		"namespace":       func(o *types.IsolatedReviewerOptions) { o.Functions[0].Name = "name.tool" },
		"description":     func(o *types.IsolatedReviewerOptions) { o.Functions[0].Description = "\t" },
		"callback":        func(o *types.IsolatedReviewerOptions) { o.Functions[0].Call = nil },
	} {
		candidate := opts
		candidate.Functions = []types.ReviewerFunction{fn}
		change(&candidate)
		if _, buildErr := BuildReviewer(defaults, candidate); buildErr == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestIsolatedReviewerReadbackRejectsAmbiguousKeysAndInheritedSources(t *testing.T) {
	t.Parallel()
	const thread = `"thread":{"id":"r","ephemeral":true}`
	for _, raw := range []string{
		`{` + thread + `,"IsolatedDynamicTools":true}`,
		`{` + thread + `,"isolatedDynamicTools":false,"isolatedDynamicTools":true}`,
		`{` + thread + `,"isolatedDynamicTools":true,"instructionSources":["private"]}`,
		`{` + thread + `,"isolatedDynamicTools":true,"instructionSources":null}`,
		`{"thread":{"id":"other","id":"r","ephemeral":true},"isolatedDynamicTools":true}`,
		`{"thread":{"id":"  ","ephemeral":true},"isolatedDynamicTools":true}`,
		`{"thread":{"id":"r"},"isolatedDynamicTools":true}`,
	} {
		if _, err := ReviewerReadback([]byte(raw)); !errors.Is(err, types.ErrReviewerUnverified) {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestBuildThreadStartParamsProjectTrust(t *testing.T) {
	t.Parallel()
	opts := &types.ThreadOptions{Cwd: "/fixture", DisableImplicitProjectTrust: true}
	assertThreadConfigJSON(t, requireThreadStartParams(t, nil, opts),
		`{"cwd":"/fixture","disableImplicitProjectTrust":true}`)
	opts.DisableImplicitProjectTrust = false
	assertThreadConfigJSON(t, requireThreadStartParams(t, nil, opts), `{"cwd":"/fixture"}`)
}
