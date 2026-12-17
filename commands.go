package codex

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/commands"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/hookbridge"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/runtimeprobe"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// ReadConfig returns codex's effective merged configuration view —
// the result of system + user + project layers + session overrides.
//
// The returned Config exposes a curated subset of well-known fields
// (Model, ApprovalPolicy, Sandbox, Features, etc.) plus a Raw map
// holding every key codex serialized, for forward compatibility.
//
// Read-only — safe to call concurrently with running turns. Maps to
// the slash-command-equivalent of /status (config portion) and
// /debug-config.
func (c *Client) ReadConfig(ctx context.Context) (*types.Config, error) {
	return commands.ReadConfig(ctx, c.sendRaw)
}

// ReadConfigRequirements returns a read-only snapshot of provider-managed
// policy. A nil result means the provider reported no requirements. The
// snapshot may contain sensitive values. Only the provider enforces policy.
func (c *Client) ReadConfigRequirements(ctx context.Context) (*types.ConfigRequirements, error) {
	return commands.ReadConfigRequirements(ctx, c.sendRaw)
}

// ErrModelPagination indicates that the model inventory returned a repeated
// cursor or exceeded the SDK's pagination bound.
var ErrModelPagination = errors.New("codex model pagination invalid")

// ListModels returns the complete model inventory for the provider's default
// filters, in server order. It follows up to 100 pages and returns nil data
// if pagination fails. Use ListModelsPage to control pagination or filters.
// The provider enforces permissions and runtime capability checks.
func (c *Client) ListModels(ctx context.Context) ([]types.ModelInfo, error) {
	return commands.ListModels(ctx, c.sendRaw, ErrModelPagination)
}

// ListModelsPage requests one page of models. Pass the previous page's
// NextCursor and the same filter options to continue. The provider enforces
// permissions and runtime capability checks.
func (c *Client) ListModelsPage(ctx context.Context, opts *types.ModelListOptions) (*types.ModelListResult, error) {
	return commands.ListModelsPage(ctx, c.sendRaw, opts)
}

// ErrExperimentalFeaturePagination indicates a repeated cursor or a feature
// inventory that exceeds the SDK's pagination bound.
var ErrExperimentalFeaturePagination = errors.New("codex experimental feature pagination invalid")

// ListExperimentalFeatures returns the global feature inventory in server
// order. It follows up to 100 pages and returns nil data if any page fails.
// Use ListExperimentalFeaturesPage to request a loaded thread's configuration.
func (c *Client) ListExperimentalFeatures(ctx context.Context) ([]types.ExperimentalFeature, error) {
	return commands.ListExperimentalFeatures(ctx, c.sendRaw, ErrExperimentalFeaturePagination)
}

// ListExperimentalFeaturesPage requests one page. Pass the previous NextCursor
// and the same ThreadID and Limit to continue. Older providers may reject or
// ignore ThreadID. The response does not confirm which scope was applied.
func (c *Client) ListExperimentalFeaturesPage(ctx context.Context, opts *types.ExperimentalFeatureListOptions) (*types.ExperimentalFeatureListResult, error) {
	return commands.ListExperimentalFeaturesPage(ctx, c.sendRaw, opts)
}

// ListMCPServerStatus returns the first page of the runtime state of configured
// MCP servers. Use ListMCPServerStatusPage with its NextCursor to continue.
func (c *Client) ListMCPServerStatus(ctx context.Context) (*types.MCPServerStatusListResult, error) {
	return commands.ListMCPServerStatus(ctx, c.sendRaw)
}

// ListMCPServerStatusPage requests one page of MCP server statuses. Pass the
// previous page's NextCursor and the same filter options to continue.
func (c *Client) ListMCPServerStatusPage(ctx context.Context, opts *types.MCPServerStatusListOptions) (*types.MCPServerStatusListResult, error) {
	return commands.ListMCPServerStatusPage(ctx, c.sendRaw, opts)
}

// ErrAppPagination indicates that the app inventory returned a repeated
// cursor or exceeded the SDK's pagination bound.
var ErrAppPagination = errors.New("codex app pagination invalid")

// ListApps returns the complete experimental app inventory in server order
// for the provider's default filters. It follows up to 100 pages and returns
// nil data if any page fails. Use ListAppsPage to control pagination or filters.
// Provider authorization errors, including upstream HTTP 403, are returned
// as typed RPC errors.
func (c *Client) ListApps(ctx context.Context) ([]types.AppInfo, error) {
	return commands.ListApps(ctx, c.sendRaw, ErrAppPagination)
}

// ListAppsPage requests one page of the experimental app inventory. Pass the
// previous page's NextCursor and the same options to continue.
func (c *Client) ListAppsPage(ctx context.Context, opts *types.AppListOptions) (*types.AppListResult, error) {
	return commands.ListAppsPage(ctx, c.sendRaw, opts)
}

// ListSkills returns every skill discovered across system, user, and
// project scopes. Codex returns skills GROUPED BY discovery directory
// — each top-level entry covers one cwd's worth of skills, plus any
// parse errors encountered for SKILL.md files in that directory.
//
// When CodexOptions.DefaultCwd is set, ListSkills requests that single cwd;
// otherwise it sends an empty request and uses the provider's default working
// directory. Use ListSkillsWithOptions to select multiple cwds, rely on the
// provider default cwd independently of DefaultCwd, or force a cache reload.
//
// To get a flat list, concatenate Skills across every group. Most
// callers keep the grouping to display per-scope breakdowns matching
// the TUI.
//
// Read-only. Maps to data source for slash command /plugins.
func (c *Client) ListSkills(ctx context.Context) ([]types.SkillsCwdGroup, error) {
	var cwd string
	if c.opts != nil {
		cwd = c.opts.DefaultCwd
	}
	return commands.ListSkills(ctx, c.sendRaw, cwd)
}

// ListSkillsWithOptions queries `skills/list` with explicit discovery options.
//
// Unlike ListSkills, nil or zero options omit `cwds` so Codex uses the
// provider's default working directory rather than projecting
// CodexOptions.DefaultCwd. Explicit Cwds are forwarded in caller order, and
// an explicit ForceReload value (false or true) is forwarded verbatim.
//
// Codex owns discovery paths, cache invalidation, grouping, and plugin
// ownership metadata. Read-only.
func (c *Client) ListSkillsWithOptions(ctx context.Context, opts *types.SkillsListOptions) ([]types.SkillsCwdGroup, error) {
	return commands.ListSkillsWithOptions(ctx, c.sendRaw, opts)
}

// ReadAccount returns the authenticated principal's identity (auth
// type, email when applicable, plan tier).
//
// Read-only. Maps to the account portion of slash command /status.
func (c *Client) ReadAccount(ctx context.Context) (*types.AccountReadResult, error) {
	return commands.ReadAccount(ctx, c.sendRaw)
}

// ReadRateLimits returns a snapshot of the principal's API rate-limit
// usage. Codex returns BOTH a legacy single-bucket view
// (RateLimits) and a multi-bucket view keyed by limit ID
// (RateLimitsByLimitID). Prefer the per-limit map when present.
//
// Read-only. Maps to the usage portion of slash command /status.
func (c *Client) ReadRateLimits(ctx context.Context) (*types.RateLimitsReadResult, error) {
	return commands.ReadRateLimits(ctx, c.sendRaw)
}

// ReadRateLimitsForThread reads account-wide limits from the provider of a
// loaded thread. If the connected CLI cannot prove support for threadId,
// the call fails instead of requesting the default provider's limits.
func (c *Client) ReadRateLimitsForThread(ctx context.Context, threadID string) (*types.RateLimitsReadResult, error) {
	return commands.ReadRateLimitsForThread(ctx, c.sendRaw, threadID, func(ctx context.Context) error {
		// First use can generate the full stable schema while the loaded
		// thread is still starting its services. Bound that work separately
		// from standalone feature discovery, respecting shorter caller deadlines.
		const rateLimitSchemaTimeout = 30 * time.Second
		return c.session.RequireSchema(ctx, runtimeprobe.SchemaFeature{
			Method: commands.RateLimitsReadMethod, Name: "rate-limit threadId", Stable: true,
			Supported: runtimeprobe.SupportsThreadRateLimits,
		}, ErrRuntimeControlsUnsupported, rateLimitSchemaTimeout)
	})
}

// GetAuthStatus returns the SDK's view of the auth handshake — the
// auth method (chatgpt/apikey), the live token, and whether codex
// requires upstream OpenAI auth. Maps to the auth portion of slash
// command /status.
//
// SECURITY: AuthToken is a live JWT or API key. Do not log or
// transmit it. Callers should treat AuthStatus as a local-process
// secret and never persist it.
func (c *Client) GetAuthStatus(ctx context.Context) (*types.AuthStatus, error) {
	return commands.GetAuthStatus(ctx, c.sendRaw)
}

// WriteConfigValue persists one key/value pair to the codex config
// file (defaults to ~/.codex/config.toml). The keyPath is dotted
// (e.g., "model", "approval_policy", "features.tool_search"); the
// value is JSON-marshaled directly. The strategy controls how the
// write blends with any existing value (defaults to MergeReplace).
//
// Wire shape (verified live + against codex 0.121.0 schema):
//
//	{"keyPath": "...", "mergeStrategy": "replace", "value": <any>}
//
// Returns the provider status, file path, content hash, and any override
// metadata. A status of "okOverridden" may indicate a persisted value that
// differs from the effective configuration.
//
// Maps to the data-side of slash commands /model, /permissions,
// /personality, /fast, /statusline, /title.
func (c *Client) WriteConfigValue(ctx context.Context, keyPath string, value any, strategy types.MergeStrategy) (*types.ConfigWriteResponse, error) {
	return commands.WriteConfigValue(ctx, c.sendRaw, keyPath, value, strategy, c.rejectHookConfigWrite)
}

// WriteConfigBatch applies multiple config edits atomically. Codex
// performs the writes as a single transaction — either all succeed
// or none do. Each edit may carry its own MergeStrategy; if zero,
// MergeReplace is substituted before sending. The response includes the
// provider's status and any override metadata.
//
// Wire shape (verified live + against codex 0.121.0 schema):
//
//	{"edits": [{"keyPath": "...", "mergeStrategy": "replace", "value": ...}, ...]}
func (c *Client) WriteConfigBatch(ctx context.Context, edits []types.ConfigEntry) (*types.ConfigWriteResponse, error) {
	return commands.WriteConfigBatch(ctx, c.sendRaw, edits, c.rejectHookConfigWrite)
}

func (c *Client) rejectHookConfigWrite(callerName, keyPath string) error {
	if !hookbridge.IsHooksConfigKeyPath(keyPath) {
		return nil
	}
	if c == nil || c.opts == nil || c.opts.HookCallback == nil {
		return nil
	}
	if !c.session.Connected() || c.session.Closed() {
		return nil
	}
	return fmt.Errorf("codex.Client.%s: refusing to write %q while WithHookCallback owns generated hooks.json; close this client or create one without WithHookCallback", callerName, keyPath)
}

// SetModel writes the configured model default. It returns a
// [*types.ConfigWriteOverriddenError] when the provider reports an override.
// The file may already contain the requested value. Use ReadConfig to check
// the effective configuration.
func (c *Client) SetModel(ctx context.Context, model string) error {
	return commands.SetModel(ctx, c.sendRaw, model, c.rejectHookConfigWrite)
}

// SetReasoningEffort is sugar for
// `WriteConfigValue("model_reasoning_effort", effort, MergeReplace)`.
// Discover model-specific effort values from ModelInfo.SupportedReasoningEfforts.
// SetReasoningEffort returns a [*types.ConfigWriteOverriddenError] when the
// provider reports an override, even if the file was saved.
func (c *Client) SetReasoningEffort(ctx context.Context, effort string) error {
	return commands.SetReasoningEffort(ctx, c.sendRaw, effort, c.rejectHookConfigWrite)
}

// SetApprovalPolicy is sugar for
// `WriteConfigValue("approval_policy", encodedPolicy, MergeReplace)`.
// This writes the configured approval default. Use ReadConfig to inspect the
// effective default and thread options to select policy for a new thread.
// Codex can retain an already-running thread's policy. If the provider reports
// an override, SetApprovalPolicy returns a [*types.ConfigWriteOverriddenError]
// even if the file was saved. The SDK encodes granular policy internally.
func (c *Client) SetApprovalPolicy(ctx context.Context, policy types.ApprovalPolicy) error {
	return commands.SetApprovalPolicy(ctx, c.sendRaw, policy, c.rejectHookConfigWrite, c.validateApprovalPolicy)
}

// ErrSandboxConfigOverridden means the provider reported that the configured
// sandbox default was overridden. The requested value may have been saved.
var ErrSandboxConfigOverridden = errors.New("codex overrode the requested sandbox mode, and the config may have been saved")

// SetSandbox writes the configured sandbox default (sandbox_mode). ReadConfig
// can inspect the effective configuration. Codex resolves a new thread's
// policy from the configured default and applicable overrides.
func (c *Client) SetSandbox(ctx context.Context, sandbox types.SandboxMode) error {
	return commands.SetSandbox(ctx, c.sendRaw, sandbox, c.rejectHookConfigWrite, ErrSandboxConfigOverridden)
}

// SetExperimentalFeature toggles one experimental feature flag.
// Sugar around SetExperimentalFeatures for the common single-feature
// case. Equivalent to TUI `/experimental` selecting a feature and
// pressing enter. To list available features, call
// ListExperimentalFeatures.
func (c *Client) SetExperimentalFeature(ctx context.Context, name string, enabled bool) error {
	return commands.SetExperimentalFeature(ctx, c.sendRaw, name, enabled)
}

// SetExperimentalFeatures toggles multiple experimental feature flags
// in a single RPC. Pass an empty map for a no-op probe.
//
// Wire shape (verified against codex 0.121.0 schema):
//
//	{"enablement": {"shell_tool": true, "tool_search": false}}
//
// Omitted features are left unchanged (codex semantics, NOT cleared).
func (c *Client) SetExperimentalFeatures(ctx context.Context, enablement map[string]bool) error {
	return commands.SetExperimentalFeatures(ctx, c.sendRaw, enablement)
}

// Logout signs out of the current authentication mode. For ChatGPT
// auth this invalidates ~/.codex/auth.json — a subsequent codex call
// will require interactive `codex login`. For OPENAI_API_KEY auth
// this is effectively a no-op (the env var is still set).
//
// CAVEAT (verified live): after Logout, the subprocess MAY remain
// alive but downstream RPCs that require auth will fail. Callers
// should call Close after Logout if they intend to switch auth modes.
//
// Maps to slash command /logout.
func (c *Client) Logout(ctx context.Context) error {
	return commands.Logout(ctx, c.sendRaw)
}

// UploadFeedback submits a feedback report to OpenAI. Maps to slash
// command /feedback.
//
// PRIVACY: when report.IncludeLogs is true, codex bundles recent
// transcript logs (user prompts + assistant responses) with the
// upload. The SDK logs a WARN-level entry when this flag is set so
// callers know the implication.
//
// Codex's response carries only the thread ID the report was scoped
// to.
func (c *Client) UploadFeedback(ctx context.Context, report types.FeedbackReport) (*types.FeedbackReceipt, error) {
	return commands.UploadFeedback(ctx, c.sendRaw, report, func(classification string) {
		c.logger.Warn("UploadFeedback: IncludeLogs=true — recent thread transcripts will be uploaded to OpenAI",
			zap.String("classification", classification))
	})
}

var (
	// ErrBackgroundTerminalPagination marks a cursor cycle or a response that
	// exceeds the SDK's finite pagination bound.
	ErrBackgroundTerminalPagination    = errors.New("codex background terminal pagination invalid")
	ErrBackgroundTerminalNotTerminated = errors.New("codex background terminal was not terminated")
)

// ListBackgroundTerminals returns a complete live inventory for one provider
// thread. Pagination is bounded and cursor cycles fail closed.
func (c *Client) ListBackgroundTerminals(ctx context.Context, threadID string) ([]types.BackgroundTerminal, error) {
	return commands.ListBackgroundTerminals(ctx, c.sendRaw, threadID, ErrBackgroundTerminalPagination)
}

// TerminateBackgroundTerminal asks the provider to terminate exactly one
// process in one thread. A nil error is an acknowledgement, not lifecycle
// evidence; callers that expose state must wait for a fresh inventory without
// the process or a correlated terminal event.
func (c *Client) TerminateBackgroundTerminal(ctx context.Context, threadID, processID string) error {
	return commands.TerminateBackgroundTerminal(ctx, c.sendRaw, threadID, processID, ErrBackgroundTerminalNotTerminated)
}

// CleanBackgroundTerminals asks the provider to stop every background terminal
// in one thread. A nil error is an acknowledgement; callers must observe a
// fresh empty inventory before reporting that the terminals stopped.
func (c *Client) CleanBackgroundTerminals(ctx context.Context, threadID string) error {
	return commands.CleanBackgroundTerminals(ctx, c.sendRaw, threadID)
}
