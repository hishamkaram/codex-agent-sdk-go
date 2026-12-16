package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestReadConfigRequirementsRejectsMalformedPolicy(t *testing.T) {
	t.Parallel()
	for name, policy := range map[string]string{
		"hooks":      `{"allowManagedHooksOnly":"private-value"}`,
		"profiles":   `{"allowedPermissionProfiles":{"private-key":null}}`,
		"default":    `{"defaultPermissions":false}`,
		"feature":    `{"featureRequirements":{"private-key":"private-value"}}`,
		"local":      `{"allowLocal":1}`,
		"providers":  `{"allowedModelProviders":[null]}`,
		"approval":   `{"allowedApprovalPolicies":[{"unsupported":true}]}`,
		"sandbox":    `{"allowedSandboxModes":[false]}`,
		"web search": `{"allowedWebSearchModes":false}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, _ := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"requirements":` + policy + `}`)}
			})
			got, err := c.ReadConfigRequirements(t.Context())
			if got != nil || err == nil || !strings.Contains(err.Error(), "decode response") {
				t.Fatal("expected a decode error and no policy")
			}
			if strings.Contains(err.Error(), "private-") {
				t.Fatal("decode error exposed policy data")
			}
		})
	}
}

func TestReadConfigRequirementsPreservesManagedPolicy(t *testing.T) {
	t.Parallel()
	const policy = `{
		"allowedApprovalPolicies":["never",{"granular":{"rules":true,"mcp_elicitations":true,"sandbox_approval":false}}],
		"allowedSandboxModes":["read-only"],"allowedWebSearchModes":null,
		"allowManagedHooksOnly":true,"allowedPermissionProfiles":{"example":true,"other":false},
		"defaultPermissions":"example","featureRequirements":{"daemon_updates":false},
		"allowLocal":false,"allowedModelProviders":[],
		"autoReview":null,"future":{"items":[1,null,{"enabled":false}]}
	}`
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"supportsIndependentSpeedModes":true,"requirements":` + policy + `}`)}
	})
	got, err := c.ReadConfigRequirements(t.Context())
	if err != nil || got == nil {
		t.Fatalf("ReadConfigRequirements: expected policy, err = %v", err)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, server), "configRequirements/read")
	if got.AllowManagedHooksOnly == nil || !*got.AllowManagedHooksOnly || got.AllowLocal == nil || *got.AllowLocal {
		t.Fatal("lost managed hooks or local execution policy")
	}
	if got.DefaultPermissions == nil || *got.DefaultPermissions != "example" ||
		!maps.Equal(got.AllowedPermissionProfiles, map[string]bool{"example": true, "other": false}) ||
		!maps.Equal(got.FeatureRequirements, map[string]bool{"daemon_updates": false}) {
		t.Fatal("lost default, profile or feature policy")
	}
	if got.AllowedModelProviders == nil || len(got.AllowedModelProviders) != 0 {
		t.Fatal("explicitly empty provider list must stay non-nil")
	}
	approvals := got.AllowedApprovalPolicies
	if len(approvals) != 2 || approvals[0].ProviderValue != "never" ||
		approvals[1].Granular == nil || !approvals[1].Granular.Rules || approvals[1].Granular.SandboxApproval ||
		!slices.Equal(got.AllowedSandboxModes, []string{"read-only"}) || got.AllowedWebSearchModes != nil {
		t.Fatal("legacy allowlists changed")
	}

	// The snapshot includes only the nested policy and is independent of typed fields.
	got.FeatureRequirements["daemon_updates"] = true
	assertThreadConfigJSON(t, got.Raw, policy)
	visible, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(visible, []byte("future")) || !bytes.Contains(visible, []byte(`"allowedModelProviders":[]`)) {
		t.Fatal("marshaling exposed raw policy or dropped an empty allowlist")
	}
}

func TestReadConfigRequirementsDistinguishesMissingPolicy(t *testing.T) {
	t.Parallel()
	read := func(policy string) *types.ConfigRequirements {
		t.Helper()
		c, _ := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"supportsIndependentSpeedModes":true,"requirements":` + policy + `}`)}
		})
		got, err := c.ReadConfigRequirements(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if read("null") != nil {
		t.Fatal("null requirements must remain nil")
	}
	legacy := read(`{"allowedApprovalPolicies":[],"allowedSandboxModes":null,"allowedWebSearchModes":[]}`)
	if legacy == nil || legacy.AllowedApprovalPolicies == nil || legacy.AllowedSandboxModes != nil ||
		legacy.AllowedWebSearchModes == nil || legacy.Raw["allowedModelProviders"] != nil {
		t.Fatal("legacy omissions or list presence changed")
	}
	nulls := read(`{"allowManagedHooksOnly":null,"allowedPermissionProfiles":null,
		"featureRequirements":null,"defaultPermissions":null,"allowedModelProviders":null}`)
	if nulls == nil || string(nulls.Raw["allowedModelProviders"]) != "null" {
		t.Fatal("raw null must remain present")
	}
	for _, got := range []*types.ConfigRequirements{legacy, nulls} {
		if got.AllowManagedHooksOnly != nil || got.AllowLocal != nil || got.AllowedPermissionProfiles != nil ||
			got.DefaultPermissions != nil || got.FeatureRequirements != nil || got.AllowedModelProviders != nil {
			t.Fatal("unexpected defaults for absent or null fields")
		}
	}
	explicit := read(`{"allowManagedHooksOnly":false,"allowLocal":true,"allowedPermissionProfiles":{},
		"featureRequirements":{},"defaultPermissions":"","allowedModelProviders":["first","second"]}`)
	if explicit == nil || explicit.AllowManagedHooksOnly == nil || *explicit.AllowManagedHooksOnly || explicit.AllowLocal == nil || !*explicit.AllowLocal ||
		explicit.DefaultPermissions == nil || *explicit.DefaultPermissions != "" || explicit.AllowedPermissionProfiles == nil || explicit.FeatureRequirements == nil ||
		!slices.Equal(explicit.AllowedModelProviders, []string{"first", "second"}) {
		t.Fatal("explicit policy values lost")
	}
}

func TestConfigRequirementsOwnsEachDecodedSnapshot(t *testing.T) {
	t.Parallel()
	data := []byte(`{"featureRequirements":{"flag":true},"other":[1]}`)
	var got types.ConfigRequirements
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	previous := got
	clear(data)
	if err := json.Unmarshal([]byte(`{"other":[2]}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.FeatureRequirements != nil || got.Raw["featureRequirements"] != nil || string(got.Raw["other"]) != "[2]" {
		t.Fatal("stale policy after decoding a new snapshot")
	}
	if string(previous.Raw["other"]) != "[1]" || !previous.FeatureRequirements["flag"] {
		t.Fatal("snapshot depended on input storage or later reads")
	}
}

func TestReadConfigRequirementsLeavesLocalSessionPolicyToProvider(t *testing.T) {
	t.Parallel()
	const refusal = "Local sessions are not allowed on this device."
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		switch req.Method {
		case "configRequirements/read":
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"requirements":{"allowLocal":false}}`)}
		case "thread/read":
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"saved","turns":[{"id":"t1","items":[]}]}}`)}
		case "thread/resume":
			var params struct {
				ThreadID string `json:"threadId"`
			}
			if json.Unmarshal(req.Params, &params) == nil && params.ThreadID == "loaded" {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"loaded"}}`)}
			}
		case "thread/start":
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected method"}}
		}
		return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32600, Message: refusal, Data: json.RawMessage(`{"source":"provider"}`)}}
	})
	ctx := t.Context()
	policy, err := c.ReadConfigRequirements(ctx)
	if err != nil || policy == nil || policy.AllowLocal == nil || *policy.AllowLocal {
		t.Fatalf("expected local session restriction, err = %v", err)
	}
	loaded, err := c.ResumeThread(ctx, "loaded", nil)
	if err != nil || loaded == nil || loaded.ID() != "loaded" {
		t.Fatalf("loaded resume: %v", err)
	}
	checkRefusal := func(thread *Thread, err error) {
		t.Helper()
		var rpc *types.RPCError
		if thread != nil || !errors.As(err, &rpc) || rpc.Code != -32600 || rpc.Message != refusal || string(rpc.Data) != `{"source":"provider"}` {
			t.Fatalf("expected original RPC refusal and no handle, err = %v", err)
		}
		if c.SessionID() != "loaded" {
			t.Fatal("refusal changed latest thread identity")
		}
	}
	checkRefusal(c.StartThread(ctx, nil))
	checkRefusal(c.ResumeThread(ctx, "saved", nil))
	saved, err := c.ReadThread(ctx, "saved", &types.ThreadReadOptions{IncludeTurns: true})
	if err != nil || saved == nil || saved.Thread.ID != "saved" || len(saved.Thread.Turns) != 1 {
		t.Fatalf("saved history unavailable: %v", err)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, server),
		"configRequirements/read", "thread/resume", "thread/start", "thread/resume", "thread/read")
}
