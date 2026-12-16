package codex

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestThreadPolicyActualAndStrict(t *testing.T) {
	t.Parallel()
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		result := `{"thread":{"id":"original"},"sandbox":{"type":"dangerFullAccess"},"approvalPolicy":"never"}`
		if req.Method == "thread/fork" {
			result = `{"thread":{"id":"child"},"sandbox":{"type":"readOnly","networkAccess":false},"approvalPolicy":"never"}`
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	ctx := t.Context()
	original, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := original.Policy(); p.Sandbox.Type != types.SandboxPolicyDangerFullAccess || p.ApprovalPolicy != types.ApprovalNever {
		t.Error("ordinary start did not expose the actual provider override")
	}
	child, _, err := c.ForkThread(ctx, original.ID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := child.Policy(); p.Sandbox.Type != types.SandboxPolicyReadOnly || p.Sandbox.NetworkAccess == nil || *p.Sandbox.NetworkAccess || p.ApprovalPolicy != types.ApprovalNever {
		t.Error("ordinary fork lost the explicit false network flag or actual approval policy")
	}
	opts := &types.ThreadOptions{VerifyPolicy: true}
	if started, startErr := c.StartThread(ctx, opts); started != nil || startErr == nil {
		t.Error("strict start published a mismatched provider policy")
	} else {
		assertThreadPolicyMismatch(t, startErr, "original", "sandbox")
	}
	fork, info, err := c.ForkThread(ctx, original.ID(), opts)
	if fork != nil || info != nil || err == nil {
		t.Error("strict fork published a mismatched provider policy")
	} else {
		assertThreadPolicyMismatch(t, err, "child", "approvalPolicy")
	}
	if c.SessionID() != child.ID() {
		t.Fatal("rejected reply replaced the registered thread")
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/start", "thread/fork", "thread/start", "thread/fork")
	for _, i := range []int{0, 2} {
		assertThreadConfigJSON(t, wire[i].Params, `{"sandbox":"read-only","approvalPolicy":"on-request"}`)
		assertThreadConfigJSON(t, wire[i+1].Params, `{"threadId":"original","sandbox":"read-only","approvalPolicy":"on-request"}`)
	}
}

func TestThreadPolicyResume(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"saved","status":{"type":"active"}},"sandbox":{"type":"externalSandbox","networkAccess":"restricted"},"approvalPolicy":"future-policy"}`)}
	})
	th, err := c.ResumeThread(ctx, "saved", nil)
	if err != nil {
		t.Fatal(err)
	}
	p := th.Policy()
	if p.Sandbox.Type != types.SandboxPolicyExternal || p.Sandbox.ExternalNetworkAccess != "restricted" || p.Sandbox.NetworkAccess != nil || p.ApprovalPolicy != "future-policy" {
		t.Fatal("lost saved policy")
	}
	if _, runErr := th.RunStreamed(ctx, "test", nil); !errors.Is(runErr, ErrThreadExecutionUnconfirmed) {
		t.Fatalf("lost resumed activity: %v", runErr)
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/resume")
	assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"saved"}`)
}

func TestThreadPolicyRejectsIncompleteEvidence(t *testing.T) {
	t.Parallel()
	const readOnly = `{"type":"readOnly","networkAccess":false}`
	for _, tc := range []struct {
		name, sandbox, approval, field string
		granular                       bool
	}{
		{"missing", "", "", "sandbox", false},
		{"null", "null", "null", "sandbox", false},
		{"malformed", `{"type":"readOnly","networkAccess":"false"}`, `"on-request"`, "sandbox", false},
		{"missing flag", `{"type":"readOnly"}`, `"on-request"`, "sandbox", false},
		{"duplicate type", `{"type":"dangerFullAccess","type":"readOnly","networkAccess":false}`, `"on-request"`, "sandbox", false},
		{"unknown field", `{"type":"readOnly","networkAccess":false,"future":true}`, `"on-request"`, "sandbox", false},
		{"wrong type", `{"type":"read-only","networkAccess":false}`, `"on-request"`, "sandbox", false},
		{"future", `{"type":"future","private":"sensitive"}`, `"on-request"`, "sandbox", false},
		{"external", `{"type":"externalSandbox","networkAccess":"enabled"}`, `"on-request"`, "sandbox", false},
		{"missing approval", readOnly, "", "approvalPolicy", false},
		{"null approval", readOnly, "null", "approvalPolicy", false},
		{"unknown approval", readOnly, `"sensitive"`, "approvalPolicy", false},
		{"malformed approval", readOnly, `{"future":{"private":"sensitive"}}`, "approvalPolicy", false},
		{"granular scalar", readOnly, `"granular"`, "approvalPolicy", true},
		{"granular missing", readOnly, `{"granular":{"rules":true,"mcp_elicitations":true}}`, "approvalPolicy", true},
		{"granular case", readOnly, `{"granular":{"Rules":true,"mcp_elicitations":true,"sandbox_approval":true}}`, "approvalPolicy", true},
		{"granular unknown", readOnly, `{"granular":{"rules":true,"mcp_elicitations":true,"sandbox_approval":true,"future":false}}`, "approvalPolicy", true},
		{"granular changed", readOnly, `{"granular":{"rules":false,"mcp_elicitations":true,"sandbox_approval":true}}`, "approvalPolicy", true},
		{"granular extra grant", readOnly, `{"granular":{"rules":true,"mcp_elicitations":true,"sandbox_approval":true,"skill_approval":true}}`, "approvalPolicy", true},
		{"permission requests changed", readOnly, `{"granular":{"rules":true,"mcp_elicitations":true,"sandbox_approval":true,"request_permissions":true}}`, "approvalPolicy", true},
		{"granular null", readOnly, `{"granular":{"rules":true,"mcp_elicitations":true,"sandbox_approval":true,"skill_approval":null}}`, "approvalPolicy", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reply := `{"thread":{"id":"created"}`
			if tc.sandbox != "" {
				reply += `,"sandbox":` + tc.sandbox
			}
			if tc.approval != "" {
				reply += `,"approvalPolicy":` + tc.approval
			}
			reply += "}"
			c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(reply)}
			})
			opts := &types.ThreadOptions{VerifyPolicy: true}
			if tc.granular {
				opts.ApprovalPolicy = types.ApprovalGranular
			}
			check := func(th *Thread, err error) {
				t.Helper()
				if th != nil || c.SessionID() != "" {
					t.Fatal("strict verification registered a thread")
				}
				assertThreadPolicyMismatch(t, err, "created", tc.field)
				if strings.Contains(err.Error(), "sensitive") {
					t.Fatal("error exposed provider data")
				}
			}
			check(c.StartThread(t.Context(), opts))
			fork, info, err := c.ForkThread(t.Context(), "original", opts)
			if info != nil {
				t.Fatal("rejected fork published its result")
			}
			check(fork, err)
			observed, err := c.StartThread(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			p := observed.Policy()
			if string(p.RawSandbox) != tc.sandbox || string(p.RawApprovalPolicy) != tc.approval {
				t.Fatal("ordinary start lost raw policy evidence")
			}
			if tc.name == "permission requests changed" && (p.Granular == nil || !p.Granular.RequestPermissions) {
				t.Fatal("ordinary snapshot discarded reported permission requests")
			}
			if tc.name == "future" && p.Sandbox.Type != "future" {
				t.Fatal("ordinary snapshot discarded unknown sandbox type")
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/start", "thread/fork", "thread/start")
		})
	}
}

func TestThreadPolicyStrictWorkspaceAndCopies(t *testing.T) {
	t.Parallel()
	cwd, root := t.TempDir(), t.TempDir()
	reply := threadConfigFixture(t, map[string]any{
		"thread": map[string]string{"id": "child"}, "cwd": cwd,
		"sandbox": map[string]any{
			"type": "workspaceWrite", "networkAccess": false, "writableRoots": []string{root},
			"excludeSlashTmp": false, "excludeTmpdirEnvVar": true,
		},
		"approvalPolicy": map[string]any{"granular": map[string]bool{
			"sandbox_approval": true, "mcp_elicitations": true, "rules": true,
			"request_permissions": false, "skill_approval": false,
		}},
	})
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/start" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"parent"},"sandbox":{"type":"readOnly","networkAccess":true},"approvalPolicy":"on-request"}`)}
		}
		return jsonrpc.Response{ID: req.ID, Result: reply}
	})
	parent, err := c.StartThread(t.Context(), &types.ThreadOptions{VerifyPolicy: true})
	if err != nil {
		t.Fatal(err)
	}
	// A coarse comparison imposes no implicit network preference.
	if p := parent.Policy(); p.Sandbox.NetworkAccess == nil || !*p.Sandbox.NetworkAccess || p.ApprovalPolicy != types.ApprovalOnRequest {
		t.Fatal("lost reported read-only policy")
	}
	disabled := false
	opts := &types.ThreadOptions{
		VerifyPolicy: true, Cwd: cwd, Sandbox: types.SandboxWorkspaceWrite, ApprovalPolicy: types.ApprovalGranular,
		AdditionalDirectories: []string{root}, NetworkAccessEnabled: &disabled,
	}
	child, info, err := c.ForkThread(t.Context(), parent.ID(), opts)
	if err != nil || info == nil || child.ID() != "child" {
		t.Fatalf("fork failed: %v", err)
	}
	// Thread values were comparable before policy snapshots. A caller can
	// still use a copied handle as a key while editing its snapshot.
	handles := map[Thread]bool{*child: true}
	p := child.Policy()
	wantGranular := types.GranularApprovalSettings{Rules: true, SandboxApproval: true, MCPElicitations: true}
	if p.ApprovalPolicy != types.ApprovalGranular || p.Granular == nil || *p.Granular != wantGranular {
		t.Fatal("lost granular policy")
	}
	s := p.Sandbox
	if s.Type != types.SandboxPolicyWorkspaceWrite || s.NetworkAccess == nil || *s.NetworkAccess ||
		s.ExcludeSlashTmp == nil || *s.ExcludeSlashTmp || s.ExcludeTmpdirEnvVar == nil || !*s.ExcludeTmpdirEnvVar ||
		len(s.WritableRoots) != 1 || s.WritableRoots[0] != root || len(p.RawSandbox) == 0 || len(p.RawApprovalPolicy) == 0 {
		t.Fatal("lost workspace restrictions")
	}
	*s.NetworkAccess, *s.ExcludeSlashTmp, *s.ExcludeTmpdirEnvVar = true, true, false
	s.WritableRoots[0] = "changed"
	p.Granular.Rules = false
	p.RawSandbox[0], p.RawApprovalPolicy[0] = 'X', 'X'
	again := child.Policy()
	if !handles[*child] || !*again.Sandbox.ExcludeTmpdirEnvVar || *again.Sandbox.ExcludeSlashTmp || *again.Sandbox.NetworkAccess ||
		again.Sandbox.WritableRoots[0] != root || !again.Granular.Rules || again.RawSandbox[0] != '{' || again.RawApprovalPolicy[0] != '{' {
		t.Fatal("caller mutated thread policy")
	}
	disabled = true
	other, info, err := c.ForkThread(t.Context(), parent.ID(), opts)
	if other != nil || info != nil {
		t.Fatal("strict coarse policy bypassed mandatory network verification")
	}
	assertThreadPolicyMismatch(t, err, "child", "sandbox.networkAccess")
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/start", "thread/fork", "thread/fork")
	assertThreadConfigJSON(t, wire[1].Params, string(threadConfigFixture(t, map[string]any{
		"threadId": "parent", "cwd": cwd, "sandbox": "workspace-write",
		"approvalPolicy": map[string]any{"granular": map[string]bool{"sandbox_approval": true, "mcp_elicitations": true, "rules": true}},
		"config":         map[string]any{"sandbox_workspace_write": map[string]any{"network_access": false, "writable_roots": []string{root}}},
	})))
}

func TestThreadPolicyStrictMappings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		mode              types.SandboxMode
		approval          types.ApprovalPolicy
		sandbox, reported string
	}{
		{types.SandboxDangerFullAccess, types.ApprovalNever, `{"type":"dangerFullAccess"}`, `"never"`},
		{types.SandboxReadOnly, types.ApprovalUntrusted, `{"type":"readOnly","networkAccess":false}`, `"untrusted"`},
		{types.SandboxReadOnly, types.ApprovalGranular, `{"type":"readOnly","networkAccess":false}`, `{"granular":{"mcp_elicitations":true,"sandbox_approval":true,"rules":true}}`},
	} {
		t.Run(string(tc.approval), func(t *testing.T) {
			t.Parallel()
			reply := json.RawMessage(`{"thread":{"id":"created"},"sandbox":` + tc.sandbox + `,"approvalPolicy":` + tc.reported + `}`)
			c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: reply}
			})
			opts := &types.ThreadOptions{VerifyPolicy: true, Sandbox: tc.mode, ApprovalPolicy: tc.approval}
			started, err := c.StartThread(t.Context(), opts)
			if err != nil {
				t.Fatal(err)
			}
			forked, _, err := c.ForkThread(t.Context(), "parent", opts)
			if err != nil {
				t.Fatal(err)
			}
			if p := started.Policy(); p.ApprovalPolicy != tc.approval || string(p.RawSandbox) != tc.sandbox || !reflect.DeepEqual(p, forked.Policy()) {
				t.Fatal("matching start and fork did not preserve the policy")
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/start", "thread/fork")
		})
	}
}

func TestThreadPolicyStrictRequiresComparableSettings(t *testing.T) {
	t.Parallel()
	c, peer := setupMockClient(t, types.NewCodexOptions().WithSandbox("").WithApprovalPolicy(""), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"created"}}`)}
	})
	for _, opts := range []types.ThreadOptions{
		{VerifyPolicy: true},
		{VerifyPolicy: true, Sandbox: types.SandboxReadOnly},
		{VerifyPolicy: true, Sandbox: "future", ApprovalPolicy: types.ApprovalOnRequest},
		{VerifyPolicy: true, Sandbox: types.SandboxReadOnly, ApprovalPolicy: "future"},
	} {
		if th, err := c.StartThread(t.Context(), &opts); err == nil || th != nil {
			t.Fatal("accepted unverifiable request")
		}
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer))
}

func TestThreadPolicyAmbiguousFields(t *testing.T) {
	t.Parallel()
	const readOnly = `"sandbox":{"type":"readOnly","networkAccess":false}`
	for _, tc := range []struct{ name, fields, want string }{
		{"duplicate sandbox", `"sandbox":{"type":"dangerFullAccess"},` + readOnly + `,"approvalPolicy":"on-request"`, "sandbox"},
		{"duplicate approval", readOnly + `,"approvalPolicy":"never","approvalPolicy":"on-request"`, "approvalPolicy"},
		{"case conflict", readOnly + `,"Sandbox":{"type":"dangerFullAccess"},"approvalPolicy":"on-request"`, "sandbox"},
		{"wrong approval key", readOnly + `,"ApprovalPolicy":"on-request"`, "approvalPolicy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reply := json.RawMessage(`{"thread":{"id":"created"},` + tc.fields + `}`)
			c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: reply}
			})
			th, err := c.StartThread(t.Context(), &types.ThreadOptions{VerifyPolicy: true})
			if th != nil || c.SessionID() != "" {
				t.Fatal("published conflicting policy")
			}
			assertThreadPolicyMismatch(t, err, "created", tc.want)
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/start")
		})
	}
}
