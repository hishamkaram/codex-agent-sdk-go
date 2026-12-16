package types

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// RuntimeControlOption is one provider-native value advertised by the
// installed Codex CLI. Callers decide how, or whether, to map it into their UI.
type RuntimeControlOption struct {
	ProviderValue string `json:"provider_value"`
}

// RuntimeControlCapabilities contains runtime controls discovered from the
// installed CLI after managed requirements have been applied.
type RuntimeControlCapabilities struct {
	ApprovalPolicies []RuntimeControlOption `json:"approval_policies"`
	SandboxModes     []RuntimeControlOption `json:"sandbox_modes"`
	CLIVersion       string                 `json:"cli_version,omitempty"`
}

// RuntimeFeatureCapabilities contains provider surfaces proven from the
// installed app-server's generated JSON schemas. Callers must require the
// specific field they use; CLI version strings are informational only.
type RuntimeFeatureCapabilities struct {
	SubAgentActivity            bool   `json:"sub_agent_activity"`
	TurnInterrupt               bool   `json:"turn_interrupt"`
	BackgroundTerminalInventory bool   `json:"background_terminal_inventory"`
	BackgroundTerminalTerminate bool   `json:"background_terminal_terminate"`
	BackgroundTerminalsClean    bool   `json:"background_terminals_clean"`
	CLIVersion                  string `json:"cli_version,omitempty"`
}

// ConfigRequirementsReadResult is returned by configRequirements/read.
type ConfigRequirementsReadResult struct {
	Requirements *ConfigRequirements `json:"requirements"`
}

// ConfigRequirements is a snapshot of provider-managed policy. Nil fields
// are unreported or null. An empty allowlist is distinct from a nil one.
// The provider enforces policy, including restrictions outside this snapshot.
type ConfigRequirements struct {
	AllowedApprovalPolicies   []ApprovalPolicyRequirement `json:"allowedApprovalPolicies"`
	AllowedSandboxModes       []string                    `json:"allowedSandboxModes"`
	AllowedWebSearchModes     []WebSearchMode             `json:"allowedWebSearchModes"`
	AllowManagedHooksOnly     *bool                       `json:"allowManagedHooksOnly,omitempty"`
	AllowedPermissionProfiles map[string]bool             `json:"allowedPermissionProfiles,omitzero"`
	DefaultPermissions        *string                     `json:"defaultPermissions,omitempty"`
	FeatureRequirements       map[string]bool             `json:"featureRequirements,omitzero"`

	// AllowLocal reports the provider's local session policy. Codex defaults
	// to true when older servers omit the field. The SDK leaves it nil.
	AllowLocal *bool `json:"allowLocal,omitempty"`
	// An explicitly empty AllowedModelProviders permits no inference.
	AllowedModelProviders []string `json:"allowedModelProviders,omitzero"`

	// Raw owns the complete nested requirements object, including nulls and
	// unknown fields. Treat it as sensitive read-only evidence. Do not log it.
	Raw map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON replaces the snapshot only after the entire policy decodes.
func (r *ConfigRequirements) UnmarshalJSON(data []byte) error {
	// Use pointers for collection members so malformed nulls cannot silently
	// become explicit false flags or empty provider IDs.
	type fields ConfigRequirements
	var wire struct {
		fields
		Profiles  map[string]*bool `json:"allowedPermissionProfiles"`
		Features  map[string]*bool `json:"featureRequirements"`
		Providers []*string        `json:"allowedModelProviders"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode config requirements: %w", err)
	}
	next := ConfigRequirements(wire.fields)
	var err error
	next.AllowedPermissionProfiles, err = requirementFlags("allowedPermissionProfiles", wire.Profiles)
	if err != nil {
		return err
	}
	next.FeatureRequirements, err = requirementFlags("featureRequirements", wire.Features)
	if err != nil {
		return err
	}
	if wire.Providers != nil {
		next.AllowedModelProviders = make([]string, len(wire.Providers))
		for i, id := range wire.Providers {
			if id == nil {
				return fmt.Errorf("decode config requirements: null entry in allowedModelProviders")
			}
			next.AllowedModelProviders[i] = *id
		}
	}
	if err := json.Unmarshal(data, &next.Raw); err != nil {
		return fmt.Errorf("decode raw config requirements: %w", err)
	}
	*r = next
	return nil
}

func requirementFlags(field string, values map[string]*bool) (map[string]bool, error) {
	if values == nil {
		return nil, nil
	}
	flags := make(map[string]bool, len(values))
	for name, value := range values {
		if value == nil {
			return nil, fmt.Errorf("decode config requirements: null entry in %s", field)
		}
		flags[name] = *value
	}
	return flags, nil
}

// GranularApprovalSettings is Codex's structured granular approval policy.
// Optional false-valued fields are omitted on the wire and use provider
// defaults.
type GranularApprovalSettings struct {
	MCPElicitations    bool `json:"mcp_elicitations"`
	Rules              bool `json:"rules"`
	SandboxApproval    bool `json:"sandbox_approval"`
	SkillApproval      bool `json:"skill_approval,omitempty"`
	RequestPermissions bool `json:"request_permissions,omitempty"`
}

// DefaultGranularApprovalSettings returns the settings encoded by
// ApprovalGranular.
func DefaultGranularApprovalSettings() GranularApprovalSettings {
	return GranularApprovalSettings{
		MCPElicitations: true,
		Rules:           true,
		SandboxApproval: true,
	}
}

// ApprovalPolicyRequirement preserves both scalar policies and Codex's
// structured granular policy form.
type ApprovalPolicyRequirement struct {
	ProviderValue string
	Granular      *GranularApprovalSettings
}

// NewApprovalPolicyRequirement constructs a scalar provider requirement.
func NewApprovalPolicyRequirement(value string) ApprovalPolicyRequirement {
	return ApprovalPolicyRequirement{ProviderValue: value}
}

// MarshalJSON preserves the provider's scalar or structured requirement.
func (r ApprovalPolicyRequirement) MarshalJSON() ([]byte, error) {
	if r.Granular != nil {
		return json.Marshal(struct {
			Granular *GranularApprovalSettings `json:"granular"`
		}{Granular: r.Granular})
	}
	return json.Marshal(r.ProviderValue)
}

func (r *ApprovalPolicyRequirement) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	var value string
	if err := json.Unmarshal(trimmed, &value); err == nil {
		*r = NewApprovalPolicyRequirement(value)
		return nil
	}
	var object struct {
		Granular *GranularApprovalSettings `json:"granular"`
	}
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return fmt.Errorf("types.ApprovalPolicyRequirement: decode: %w", err)
	}
	if object.Granular == nil {
		return fmt.Errorf("types.ApprovalPolicyRequirement: unsupported object")
	}
	*r = ApprovalPolicyRequirement{
		ProviderValue: string(ApprovalGranular),
		Granular:      object.Granular,
	}
	return nil
}
