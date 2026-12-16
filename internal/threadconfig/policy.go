package threadconfig

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// creationPolicy resolves the values once for both encoding and verification.
// Resume has no sandbox or approval override.
type creationPolicy struct {
	sandbox  types.SandboxMode
	approval types.ApprovalPolicy
	strict   bool
}

func (p creationPolicy) apply(params map[string]any) error {
	if p.strict {
		if p.responseType() == "" {
			return errors.New("VerifyPolicy requires a supported sandbox mode")
		}
		switch p.approval {
		case types.ApprovalUntrusted, types.ApprovalOnRequest, types.ApprovalNever, types.ApprovalGranular:
		default:
			return errors.New("VerifyPolicy requires a supported approval policy")
		}
	}
	if p.sandbox != "" {
		params["sandbox"] = string(p.sandbox)
	}
	if p.approval != "" {
		params["approvalPolicy"] = EncodeApprovalPolicy(p.approval)
	}
	return nil
}

func (p creationPolicy) responseType() types.SandboxPolicyType {
	switch p.sandbox {
	case types.SandboxReadOnly:
		return types.SandboxPolicyReadOnly
	case types.SandboxWorkspaceWrite:
		return types.SandboxPolicyWorkspaceWrite
	case types.SandboxDangerFullAccess:
		return types.SandboxPolicyDangerFullAccess
	default:
		return ""
	}
}

func (p creationPolicy) verify(id string, reported Policy) error {
	if !p.strict {
		return nil
	}
	snapshot, valid := reported.decode()
	if !valid || snapshot.Sandbox.Type != p.responseType() {
		return &types.ThreadPolicyMismatchError{ThreadID: id, Field: "sandbox"}
	}
	if snapshot.ApprovalPolicy != p.approval || (p.approval == types.ApprovalGranular &&
		(snapshot.Granular == nil || *snapshot.Granular != types.DefaultGranularApprovalSettings())) {
		return &types.ThreadPolicyMismatchError{ThreadID: id, Field: "approvalPolicy"}
	}
	return nil
}

// Policy stores immutable wire fragments as strings so that Thread values
// remain comparable. Empty means omitted. Explicit null is the string "null".
type Policy struct {
	sandbox           string
	approval          string
	ambiguousSandbox  bool
	ambiguousApproval bool
}

// Snapshot gives each caller independent pointers, slices and raw bytes.
func (p Policy) Snapshot() types.ThreadPolicy {
	snapshot, _ := p.decode()
	return snapshot
}

func (p Policy) decode() (snapshot types.ThreadPolicy, comparableSandbox bool) {
	if p.sandbox != "" {
		snapshot.RawSandbox = json.RawMessage(p.sandbox)
		if !p.ambiguousSandbox {
			snapshot.Sandbox, comparableSandbox = decodeSandbox(snapshot.RawSandbox)
		}
	}
	if p.approval != "" {
		snapshot.RawApprovalPolicy = json.RawMessage(p.approval)
		if !p.ambiguousApproval {
			snapshot.ApprovalPolicy, snapshot.Granular = decodeApproval(snapshot.RawApprovalPolicy)
		}
	}
	return snapshot, comparableSandbox
}

// Completeness is required only for strict comparison. The ordinary
// projection retains unknown type names and any recognizable fields.
func decodeSandbox(raw json.RawMessage) (types.SandboxPolicy, bool) {
	var s types.SandboxPolicy
	fields, duplicates := objectFields(raw)
	if len(duplicates) != 0 || json.Unmarshal(fields["type"], &s.Type) != nil {
		return s, false
	}
	switch s.Type {
	case types.SandboxPolicyDangerFullAccess:
		return s, len(fields) == 1
	case types.SandboxPolicyReadOnly:
		s.NetworkAccess = reportedBool(fields["networkAccess"])
		return s, len(fields) == 2 && s.NetworkAccess != nil
	case types.SandboxPolicyWorkspaceWrite:
		return decodeWorkspacePolicy(fields)
	case types.SandboxPolicyExternal:
		if err := json.Unmarshal(fields["networkAccess"], &s.ExternalNetworkAccess); err != nil {
			s.ExternalNetworkAccess = ""
		}
	}
	// External and unknown sandboxes have no request counterpart.
	return s, false
}

func decodeWorkspacePolicy(fields map[string]json.RawMessage) (types.SandboxPolicy, bool) {
	s := types.SandboxPolicy{Type: types.SandboxPolicyWorkspaceWrite}
	s.NetworkAccess = reportedBool(fields["networkAccess"])
	s.ExcludeTmpdirEnvVar = reportedBool(fields["excludeTmpdirEnvVar"])
	s.ExcludeSlashTmp = reportedBool(fields["excludeSlashTmp"])
	if err := json.Unmarshal(fields["writableRoots"], &s.WritableRoots); err != nil {
		s.WritableRoots = nil
	}
	_, err := validateWritableRoots(s.WritableRoots)
	return s, len(fields) == 5 && err == nil && s.WritableRoots != nil &&
		s.NetworkAccess != nil && s.ExcludeTmpdirEnvVar != nil && s.ExcludeSlashTmp != nil
}

func reportedBool(raw json.RawMessage) *bool {
	var value *bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil
	}
	return value
}

func decodeApproval(raw json.RawMessage) (types.ApprovalPolicy, *types.GranularApprovalSettings) {
	var scalar types.ApprovalPolicy
	if json.Unmarshal(raw, &scalar) == nil {
		return scalar, nil
	}
	fields, duplicates := objectFields(raw)
	if len(fields) != 1 || len(duplicates) != 0 {
		return "", nil
	}
	granular := decodeGranular(fields["granular"])
	if granular == nil {
		return "", nil
	}
	return types.ApprovalGranular, granular
}

func decodeGranular(raw json.RawMessage) *types.GranularApprovalSettings {
	fields, duplicates := objectFields(raw)
	if len(duplicates) != 0 || fields["rules"] == nil || fields["sandbox_approval"] == nil || fields["mcp_elicitations"] == nil {
		return nil
	}
	// Codex defaults omitted skill_approval and request_permissions to
	// false. Explicit nulls, unknown fields and aliases are not defaults.
	var g types.GranularApprovalSettings
	flags := map[string]*bool{
		"rules": &g.Rules, "sandbox_approval": &g.SandboxApproval,
		"mcp_elicitations": &g.MCPElicitations, "skill_approval": &g.SkillApproval,
		"request_permissions": &g.RequestPermissions,
	}
	for key, rawValue := range fields {
		value := reportedBool(rawValue)
		if flags[key] == nil || value == nil {
			return nil
		}
		*flags[key] = *value
	}
	return &g
}

// objectFields keeps the last value for existing metadata readers. A map
// unmarshal alone would let a repeated key hide conflicting policy evidence.
func objectFields(raw json.RawMessage) (fields map[string]json.RawMessage, duplicates map[string]bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, nil
	}
	fields = make(map[string]json.RawMessage)
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return nil, nil
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil, nil
		}
		if _, exists := fields[name]; exists {
			if duplicates == nil {
				duplicates = make(map[string]bool)
			}
			duplicates[name] = true
		}
		fields[name] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') || len(bytes.TrimSpace(raw[dec.InputOffset():])) > 0 {
		return nil, nil
	}
	return fields, duplicates
}
