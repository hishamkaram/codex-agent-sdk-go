package threadconfig

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

type threadConfigOverrides struct {
	webSearchMode   types.WebSearchMode
	reasoningEffort string
	mcpServers      map[string]mcpServerRequest
	workspaceWrite  *workspaceWriteSettings
}

func (opts threadConfigOverrides) withDefaults(defaults *types.CodexOptions) threadConfigOverrides {
	if defaults != nil {
		opts.webSearchMode = cmp.Or(opts.webSearchMode, defaults.DefaultWebSearchMode)
		opts.reasoningEffort = cmp.Or(opts.reasoningEffort, defaults.DefaultReasoningEffort)
	}
	return opts
}

// buildThreadConfig returns a fresh request config. Callers supply MCP and
// workspace settings only on the methods that already own those overrides.
func buildThreadConfig(opts threadConfigOverrides) map[string]any {
	config := make(map[string]any)
	if opts.webSearchMode != "" {
		config["web_search"] = opts.webSearchMode
	}
	if opts.reasoningEffort != "" {
		config["model_reasoning_effort"] = opts.reasoningEffort
	}
	if len(opts.mcpServers) > 0 {
		config["mcp_servers"] = opts.mcpServers
	}
	if opts.workspaceWrite != nil {
		config["sandbox_workspace_write"] = opts.workspaceWrite
	}
	if len(config) == 0 {
		return nil
	}
	return config
}

// CreationRequest couples the wire settings with the evidence required
// before the Client can register the returned thread.
type CreationRequest struct {
	Params              map[string]any
	requested           Settings
	policy              creationPolicy
	workspaceWrite      *workspaceWriteSettings
	WebSearchMode       types.WebSearchMode
	MCPStartupReadiness types.MCPStartupReadiness
}

const projectTrustGuard = "disableImplicitProjectTrust"

// DisablesImplicitProjectTrust reads the requested guard from the actual
// payload, so the decision to require proof cannot drift from what is sent.
func (r CreationRequest) DisablesImplicitProjectTrust() bool {
	_, present := r.Params[projectTrustGuard]
	return present
}

// BuildCreation builds the start and fork request fields. Only a fresh start
// can use the project trust guard.
func BuildCreation(defaults *types.CodexOptions, opts *types.ThreadOptions, appServerCwd string) (CreationRequest, error) {
	if defaults == nil {
		defaults = &types.CodexOptions{}
	}
	if opts == nil {
		opts = &types.ThreadOptions{}
	}
	cwd := opts.Cwd
	if defaults.DefaultCwd != "" {
		// The default already positioned the app-server. Sending the
		// relative spelling again would resolve it a second time.
		cwd = cmp.Or(cwd, appServerCwd, defaults.DefaultCwd)
	}
	policy := creationPolicy{
		sandbox:  cmp.Or(opts.Sandbox, defaults.DefaultSandbox),
		approval: cmp.Or(opts.ApprovalPolicy, defaults.DefaultApprovalPolicy),
		strict:   opts.VerifyPolicy,
	}
	workspaceWrite, err := resolveWorkspaceWrite(policy.sandbox, opts)
	if err != nil {
		return CreationRequest{}, err
	}

	requested := Settings{Cwd: cwd, ApprovalsReviewer: opts.ApprovalsReviewer, ServiceTier: opts.ServiceTier}
	params, err := requested.params()
	if err != nil {
		return CreationRequest{}, err
	}
	if model := cmp.Or(opts.Model, defaults.DefaultModel); model != "" {
		params["model"] = model
	}
	if policyErr := policy.apply(params); policyErr != nil {
		return CreationRequest{}, policyErr
	}
	if opts.DisableImplicitProjectTrust {
		params[projectTrustGuard] = true
	}
	if opts.ThreadSource != "" {
		params["threadSource"] = opts.ThreadSource
	}
	servers, err := buildMCPServerOverrides(defaults.DefaultMCPServers, opts.MCPServers)
	if err != nil {
		return CreationRequest{}, err
	}
	overrides := (threadConfigOverrides{
		webSearchMode:   opts.WebSearchMode,
		reasoningEffort: opts.ReasoningEffort,
		mcpServers:      servers,
		workspaceWrite:  workspaceWrite,
	}).withDefaults(defaults)
	if config := buildThreadConfig(overrides); config != nil {
		params["config"] = config
	}
	if workspaceWrite != nil {
		requested.Cwd, err = expectedThreadCwd(appServerCwd, cwd)
		if err != nil {
			return CreationRequest{}, err
		}
	}
	return CreationRequest{
		Params:              params,
		requested:           requested,
		policy:              policy,
		workspaceWrite:      workspaceWrite,
		WebSearchMode:       overrides.webSearchMode,
		MCPStartupReadiness: firstMCPStartupReadiness(servers),
	}, nil
}

// Readback checks workspace policy and thread settings before registration.
func (r CreationRequest) Readback(result json.RawMessage, id string) (Settings, error) {
	cwd, err := r.responseCwd(result, id)
	if err != nil {
		return Settings{}, err
	}
	reported, err := r.requested.readback(result, id, cwd)
	if err != nil {
		return Settings{}, err
	}
	if err := r.policy.verify(id, reported.Policy); err != nil {
		return Settings{}, err
	}
	return reported, nil
}

func (r CreationRequest) responseCwd(result json.RawMessage, id string) (string, error) {
	if r.workspaceWrite != nil {
		return verifyWorkspaceWrite(result, id, r.requested.Cwd, r.workspaceWrite)
	}
	return DecodeResponseCwd(result, r.requested.Cwd), nil
}

// DecodeResponseCwd projects the provider's top-level cwd for a thread handle.
// An omitted field permits a legacy fallback to the cwd sent in the request.
// An explicit empty, null, or non-string value leaves cwd unknown.
func DecodeResponseCwd(result json.RawMessage, requestedCwd string) string {
	var reply *struct {
		Cwd json.RawMessage `json:"cwd"`
	}
	if err := json.Unmarshal(result, &reply); err != nil || reply == nil {
		return ""
	}
	if reply.Cwd == nil {
		return requestedCwd
	}
	var cwd string
	if err := json.Unmarshal(reply.Cwd, &cwd); err != nil {
		return ""
	}
	return cwd
}

// ResumeRequest retains the settings to verify alongside the wire request.
type ResumeRequest struct {
	Params          map[string]any
	requested       Settings
	WebSearchMode   types.WebSearchMode
	ReasoningEffort string
}

// BuildResume preserves saved reviewers and service tiers unless explicitly overridden.
func BuildResume(defaults *types.CodexOptions, threadID string, opts *types.ResumeOptions) (ResumeRequest, error) {
	if opts == nil {
		opts = &types.ResumeOptions{}
	}
	requested := Settings{Cwd: opts.Cwd, ApprovalsReviewer: opts.ApprovalsReviewer, ServiceTier: opts.ServiceTier}
	params, err := requested.params()
	if err != nil {
		return ResumeRequest{}, err
	}
	params["threadId"] = threadID
	overrides := (threadConfigOverrides{
		webSearchMode:   opts.WebSearchMode,
		reasoningEffort: opts.ReasoningEffort,
	}).withDefaults(defaults)
	if config := buildThreadConfig(overrides); config != nil {
		params["config"] = config
	}
	return ResumeRequest{
		Params: params, requested: requested,
		WebSearchMode: overrides.webSearchMode, ReasoningEffort: overrides.reasoningEffort,
	}, nil
}

// Readback lets the session reconcile rejected resumes before returning an error.
func (r ResumeRequest) Readback(result json.RawMessage, id string) (Settings, error) {
	if err := VerifyResumeReasoningEffort(result, id, r.ReasoningEffort); err != nil {
		return Settings{}, err
	}
	return r.requested.readback(result, id, DecodeResponseCwd(result, r.requested.Cwd))
}

// ValidateWebSearchMode checks an explicit mode against managed requirements.
func ValidateWebSearchMode(mode types.WebSearchMode, requirements *types.ConfigRequirements) error {
	if requirements == nil || requirements.AllowedWebSearchModes == nil {
		return nil
	}
	if !slices.Contains(requirements.AllowedWebSearchModes, mode) {
		return &types.WebSearchModeDisallowedError{Mode: mode}
	}
	return nil
}

// DecodeResumeModel identifies the saved model in a thread/read reply.
func DecodeResumeModel(result json.RawMessage, threadID string) (string, error) {
	var reply struct {
		Thread struct {
			Model string `json:"model"`
		} `json:"thread"`
	}
	if json.Unmarshal(result, &reply) != nil || strings.TrimSpace(reply.Thread.Model) == "" {
		return "", &types.ThreadResumeModelUnavailableError{ThreadID: threadID}
	}
	return reply.Thread.Model, nil
}

// VerifyResumeReasoningEffort checks the provider's readback when available.
// Older peers may omit reasoningEffort. A reported null means no effective
// effort, so it also disagrees with a nonempty request.
func VerifyResumeReasoningEffort(result json.RawMessage, threadID, expected string) error {
	if expected == "" {
		return nil
	}
	var reply struct {
		ReasoningEffort json.RawMessage `json:"reasoningEffort"`
	}
	if json.Unmarshal(result, &reply) != nil {
		return &types.ThreadResumeSettingsMismatchError{ThreadID: threadID}
	}
	if len(reply.ReasoningEffort) == 0 {
		return nil
	}
	var actual string
	if json.Unmarshal(reply.ReasoningEffort, &actual) != nil || actual != expected {
		return &types.ThreadResumeSettingsMismatchError{ThreadID: threadID}
	}
	return nil
}
