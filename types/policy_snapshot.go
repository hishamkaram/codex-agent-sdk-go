package types

import "encoding/json"

// SandboxPolicyType is the discriminator in a provider's legacy sandbox
// projection. Its wire spelling differs from the SandboxMode request.
type SandboxPolicyType string

const (
	SandboxPolicyReadOnly         SandboxPolicyType = "readOnly"
	SandboxPolicyWorkspaceWrite   SandboxPolicyType = "workspaceWrite"
	SandboxPolicyDangerFullAccess SandboxPolicyType = "dangerFullAccess"
	SandboxPolicyExternal         SandboxPolicyType = "externalSandbox"
)

// SandboxPolicy retains reported restrictions without filling in missing
// values. External sandboxes use a string ("enabled" or "restricted") in
// place of a boolean networkAccess. Unknown types retain their wire name.
type SandboxPolicy struct {
	Type                  SandboxPolicyType
	NetworkAccess         *bool
	ExternalNetworkAccess string
	WritableRoots         []string
	ExcludeTmpdirEnvVar   *bool
	ExcludeSlashTmp       *bool
}

// ThreadPolicy is a caller-owned copy of a start, fork or resume reply.
// Granular holds a recognized structured approval policy. The raw fields
// retain unknown or malformed values, distinguish omission (nil) from
// explicit null, and can contain sensitive paths. Do not log them.
type ThreadPolicy struct {
	Sandbox           SandboxPolicy
	ApprovalPolicy    ApprovalPolicy
	Granular          *GranularApprovalSettings
	RawSandbox        json.RawMessage `json:"-"`
	RawApprovalPolicy json.RawMessage `json:"-"`
}
