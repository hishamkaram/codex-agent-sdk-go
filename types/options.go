package types

import (
	"encoding/json"
	"time"

	"go.uber.org/zap"
)

// CodexOptions configures the Codex client. Construct with NewCodexOptions
// and chain With* methods.
//
// The With* methods mutate the receiver and return it (they do NOT clone).
// This matches Go's builder convention and avoids allocation during
// chain-building.
type CodexOptions struct {
	// --- Transport / subprocess knobs ---

	// CLIPath overrides CLI discovery. If empty, the SDK searches PATH +
	// ~/.codex/bin + brew + npm install paths.
	CLIPath string

	// ExtraArgs are appended to the `codex app-server` argv. Rarely needed.
	ExtraArgs []string

	// Env contains KEY=VALUE entries for the app-server and CLI probes.
	// Overlay is the default mode and treats KEY= as deletion. Replacement
	// uses only these entries and preserves explicitly empty values.
	Env     []string
	EnvMode EnvMode

	// Logger is the injected zap logger. If nil, a no-op logger is used.
	Logger *zap.Logger

	// ReadBufferSize overrides the demux read-buffer ceiling. 0 uses the
	// 8 MiB default. Nonzero sizes below the 2 MiB minimum are
	// raised.
	ReadBufferSize int

	// Verbose enables Info+Debug logging when Logger is nil.
	Verbose bool

	// --- Client identity (sent in `initialize` clientInfo) ---

	ClientName    string
	ClientVersion string
	ClientTitle   string

	// --- Defaults applied to new threads ---
	// Individual start and fork requests can override these via ThreadOptions.

	DefaultModel          string
	DefaultCwd            string
	DefaultSandbox        SandboxMode
	DefaultApprovalPolicy ApprovalPolicy
	DefaultMCPServers     map[string]McpServerConfig

	// These defaults also apply to resume requests. The zero values let the
	// app-server use its configured or persisted settings.
	DefaultWebSearchMode   WebSearchMode
	DefaultReasoningEffort string

	// --- Approval handling ---

	// ApprovalCallback is invoked when the server sends a server-initiated
	// approval request. If nil, DefaultDenyApprovalCallback is used — all
	// approval prompts are denied.
	ApprovalCallback ApprovalCallback

	// --- Hook bridge (v0.3.0) ---

	// HookCallback is invoked by the SDK when codex fires a hook handler.
	// Setting it causes Connect to generate hooks.json in an isolated
	// CODEX_HOME by default so codex routes hooks through the SDK shim.
	// User-home mutation is available only via HookConfigModeUserHome. Nil
	// means no bridge is set up — the hooks feature alone only
	// delivers HookStarted/HookCompleted observer events. See docs/hooks.md.
	HookCallback HookHandler

	// HooksEnabled records a WithHooks request. Connect resolves the feature
	// name against the installed CLI because older peers use codex_hooks while
	// current peers use hooks. Never serialized.
	HooksEnabled bool `json:"-"`

	// ShimPath overrides auto-discovery of the codex-sdk-hook-shim binary.
	// When empty, the SDK searches PATH, $GOPATH/bin, $HOME/go/bin, and
	// the project's .bin/ directory. Set this when the shim lives in a
	// non-standard location.
	ShimPath string

	// HookTimeout bounds how long the SDK waits for HookCallback to
	// return before defaulting to HookAllow{}. 0 uses the 30s default.
	// MUST be shorter than the timeout baked into the generated
	// hooks.json — otherwise codex kills the shim before the SDK
	// responds.
	HookTimeout time.Duration

	// HookConfigMode controls where WithHookCallback writes generated
	// hooks.json. Empty means HookConfigModeIsolated.
	HookConfigMode HookConfigMode

	// --- Capability negotiation (v0.4.0) ---

	// ExperimentalAPI opts the connection into experimental codex
	// methods that require the `experimentalApi` capability flag in
	// the initialize handshake. Defaults to false to preserve v0.3.x
	// behavior.
	//
	// Methods that require this flag (verified live against codex
	// 0.144.1):
	//   - thread/backgroundTerminals/clean
	//
	// Calling such methods without this option set returns a
	// *types.FeatureNotEnabledError.
	ExperimentalAPI bool

	// OptOutNotificationMethods asks codex app-server not to emit exact
	// notification methods listed here. This is a transport-volume knob only;
	// callers must not rely on it for correctness.
	OptOutNotificationMethods []string

	// --- Observability + reliability ---

	// Observer receives SDK lifecycle and health telemetry (connect, first
	// message, subprocess exit, decode errors, give-up, backpressure, unknown
	// frames). A nil Observer drops all telemetry (NopObserver semantics) and is
	// fully backwards-compatible. Never serialized.
	Observer Observer `json:"-"`

	// MaxConsecutiveParseErrors caps how many consecutive inbound JSON-RPC decode
	// failures the demux tolerates before it authoritatively terminates the
	// subprocess (rather than looping on garbage forever and leaking a zombie).
	// nil or 0 uses the demux default. Pointer so the zero value is
	// distinguishable from "explicitly set to default". Never serialized.
	MaxConsecutiveParseErrors *uint `json:"-"`
}

// EnvMode controls how the SDK builds the Codex subprocess environment.
type EnvMode string

const (
	// EnvOverlay inherits the parent environment and applies caller entries.
	EnvOverlay EnvMode = ""
	// EnvReplacement builds a child environment from caller entries.
	EnvReplacement EnvMode = "replacement"
)

type HookConfigMode string

const (
	// HookConfigModeIsolated writes hooks.json into a temporary CODEX_HOME
	// owned by the SDK Client. This is the default and never mutates user
	// ~/.codex.
	HookConfigModeIsolated HookConfigMode = "isolated"
	// HookConfigModeUserHome writes ~/.codex/hooks.json for the Client
	// lifetime, backing up and restoring any user config on Close.
	HookConfigModeUserHome HookConfigMode = "user_home"
)

// NewCodexOptions returns a CodexOptions populated with sensible defaults:
// sandbox read-only, approval policy on-request (the server default), no
// CLI path override, no MCP servers.
func NewCodexOptions() *CodexOptions {
	return &CodexOptions{
		ClientName:            "codex-agent-sdk-go",
		ClientVersion:         "0.1.0",
		DefaultSandbox:        SandboxReadOnly,
		DefaultApprovalPolicy: ApprovalOnRequest,
	}
}

// WithCLIPath sets an explicit path to the codex binary.
func (o *CodexOptions) WithCLIPath(path string) *CodexOptions { o.CLIPath = path; return o }

// WithExtraArgs appends to `codex app-server` argv.
func (o *CodexOptions) WithExtraArgs(args ...string) *CodexOptions {
	o.ExtraArgs = append(o.ExtraArgs, args...)
	return o
}

// WithEnv appends KEY=VALUE entries in the selected EnvMode. By default it
// overlays os.Environ, with KEY= deleting an inherited key.
func (o *CodexOptions) WithEnv(entries ...string) *CodexOptions {
	o.Env = append(o.Env, entries...)
	return o
}

// WithEnvReplacement replaces any previous entries and selects an
// allowlisted child environment. With no entries it starts empty. Hook
// wiring and Windows SYSTEMROOT may add narrowly scoped variables.
func (o *CodexOptions) WithEnvReplacement(entries ...string) *CodexOptions {
	o.EnvMode = EnvReplacement
	o.Env = append([]string(nil), entries...)
	return o
}

// WithLogger injects a pre-configured zap logger. Passing nil silences
// the SDK.
func (o *CodexOptions) WithLogger(l *zap.Logger) *CodexOptions { o.Logger = l; return o }

// WithReadBufferSize overrides the demux read-buffer ceiling. Zero uses
// 8 MiB. Other sizes below the 2 MiB minimum are raised to the minimum.
func (o *CodexOptions) WithReadBufferSize(n int) *CodexOptions {
	o.ReadBufferSize = n
	return o
}

// WithVerbose toggles Info+Debug logging for the internal logger. No-op if
// a custom Logger is provided via WithLogger.
func (o *CodexOptions) WithVerbose(v bool) *CodexOptions { o.Verbose = v; return o }

// WithClientInfo sets the name/version/title reported in the `initialize`
// handshake.
func (o *CodexOptions) WithClientInfo(name, version, title string) *CodexOptions {
	o.ClientName = name
	o.ClientVersion = version
	o.ClientTitle = title
	return o
}

// WithModel sets the default model for new threads.
func (o *CodexOptions) WithModel(m string) *CodexOptions { o.DefaultModel = m; return o }

// WithCwd sets the app-server's initial working directory and the default
// working directory for new threads. Configure it before Connect when the
// subprocess must launch outside the caller's working directory.
func (o *CodexOptions) WithCwd(cwd string) *CodexOptions { o.DefaultCwd = cwd; return o }

// WithSandbox sets the default sandbox mode for new threads.
func (o *CodexOptions) WithSandbox(s SandboxMode) *CodexOptions { o.DefaultSandbox = s; return o }

// WithApprovalPolicy sets the default approval policy for new threads.
func (o *CodexOptions) WithApprovalPolicy(p ApprovalPolicy) *CodexOptions {
	o.DefaultApprovalPolicy = p
	return o
}

// WithMCPServers sets the default MCP server configuration for new threads.
// Replaces any previously-set map.
func (o *CodexOptions) WithMCPServers(servers map[string]McpServerConfig) *CodexOptions {
	o.DefaultMCPServers = servers
	return o
}

// WithWebSearchMode sets the default for start, resume, and fork. The empty
// mode leaves web search to the app-server. The mode does not change command
// network access.
func (o *CodexOptions) WithWebSearchMode(mode WebSearchMode) *CodexOptions {
	o.DefaultWebSearchMode = mode
	return o
}

// WithReasoningEffort sets the default effort for start, resume, and fork.
// Use a model-supported value or leave it empty for the app-server default.
func (o *CodexOptions) WithReasoningEffort(effort string) *CodexOptions {
	o.DefaultReasoningEffort = effort
	return o
}

// WithApprovalCallback registers the approval handler. See
// ApprovalCallback doc for lifetime/panic rules.
func (o *CodexOptions) WithApprovalCallback(cb ApprovalCallback) *CodexOptions {
	o.ApprovalCallback = cb
	return o
}

// WithFeatureEnabled appends one or more `--enable <name>` flags to the
// `codex app-server` argv. Feature flags gate experimental codex
// subsystems; see `codex features list` for the current set.
//
// Repeat calls accumulate — WithFeatureEnabled("a").WithFeatureEnabled("b")
// enables both.
func (o *CodexOptions) WithFeatureEnabled(names ...string) *CodexOptions {
	for _, n := range names {
		if n == "" {
			continue
		}
		o.ExtraArgs = append(o.ExtraArgs, "--enable", n)
	}
	return o
}

// WithHooks is the convenience shortcut for enabling the hooks
// feature flag. When true, codex emits hook/started and hook/completed
// notifications for registered hook handlers (see
// ~/.codex/hooks.json or a CODEX_HOME override). The SDK observes them
// as *types.HookStarted and *types.HookCompleted events.
//
// When false or unset, hook wire methods are never emitted.
func (o *CodexOptions) WithHooks(enabled bool) *CodexOptions {
	if enabled {
		o.HooksEnabled = true
	}
	return o
}

// WithHookCallback registers a Go function that codex invokes for every
// hook event (preToolUse, postToolUse, sessionStart, userPromptSubmit,
// stop). The SDK manages the full bridge lifecycle: spawns a Unix socket
// listener, generates a hooks.json pointing at the codex-sdk-hook-shim
// binary, sets CODEX_HOME to a tempdir, and passes
// CODEX_SDK_HOOK_SOCKET to the codex subprocess.
//
// This option implies WithHooks(true). Because the SDK generates and owns the
// exact ephemeral command hook definitions, supported app-servers can trust
// those declarations automatically for the threads the SDK opens.
//
// WARNING: the callback runs inside the SDK process on the bridge
// listener's goroutine. Do NOT call Thread.Run, Thread.RunStreamed, or
// any other SDK operation that would deadlock the dispatcher.
func (o *CodexOptions) WithHookCallback(h HookHandler) *CodexOptions {
	o.HookCallback = h
	return o.WithHooks(true)
}

// WithHookConfigMode sets where WithHookCallback installs generated hooks
// config. The default is HookConfigModeIsolated.
func (o *CodexOptions) WithHookConfigMode(mode HookConfigMode) *CodexOptions {
	o.HookConfigMode = mode
	return o
}

// WithShimPath overrides shim-binary auto-discovery. Set this when
// codex-sdk-hook-shim lives outside PATH / $GOPATH/bin / .bin/.
func (o *CodexOptions) WithShimPath(path string) *CodexOptions {
	o.ShimPath = path
	return o
}

// WithHookTimeout sets the per-callback timeout. If the callback doesn't
// return within this duration, the SDK defaults to HookAllow{} and logs
// a warning. Must be shorter than the hooks.json subprocess timeout
// (30s default).
func (o *CodexOptions) WithHookTimeout(d time.Duration) *CodexOptions {
	o.HookTimeout = d
	return o
}

// WithExperimentalAPI opts the connection into experimental codex
// methods. See CodexOptions.ExperimentalAPI for the current list.
func (o *CodexOptions) WithExperimentalAPI(enabled bool) *CodexOptions {
	o.ExperimentalAPI = enabled
	return o
}

// WithOptOutNotificationMethods sets exact app-server notification methods to
// suppress during initialize capability negotiation.
func (o *CodexOptions) WithOptOutNotificationMethods(methods ...string) *CodexOptions {
	o.OptOutNotificationMethods = append([]string(nil), methods...)
	return o
}

// WithObserver sets the telemetry Observer for SDK lifecycle and health events.
// Passing nil restores NopObserver semantics (telemetry dropped).
func (o *CodexOptions) WithObserver(obs Observer) *CodexOptions {
	o.Observer = obs
	return o
}

// ObserverOrNop returns the configured Observer, or NopObserver{} when none is
// set (or the receiver is nil). This is the single nil-guard owner: every
// emission site calls ObserverOrNop so individual sites never repeat the nil
// check.
func (o *CodexOptions) ObserverOrNop() Observer {
	if o == nil || o.Observer == nil {
		return NopObserver{}
	}
	return o.Observer
}

// WithMaxConsecutiveParseErrors sets how many consecutive inbound decode
// failures the demux tolerates before terminating the subprocess as
// unrecoverable. A value of 0 is ignored (the demux default applies).
func (o *CodexOptions) WithMaxConsecutiveParseErrors(n uint) *CodexOptions {
	o.MaxConsecutiveParseErrors = &n
	return o
}

// WebSearchMode configures the app-server's web search for a thread. The
// empty value inherits the SDK default or leaves the value to the server.
type WebSearchMode string

const (
	WebSearchDisabled WebSearchMode = "disabled"
	WebSearchCached   WebSearchMode = "cached"
	WebSearchIndexed  WebSearchMode = "indexed"
	WebSearchLive     WebSearchMode = "live"
)

// ThreadOptions overrides per-thread defaults for StartThread and ForkThread.
type ThreadOptions struct {
	// VerifyPolicy requires start or fork to confirm the sent sandbox mode
	// and approval policy before returning a handle. Explicit workspace
	// roots and network access are always checked.
	VerifyPolicy bool

	// ServiceTier selects a persistent tier on start or fork. Omit it to
	// leave selection to the provider.
	ServiceTier ServiceTier

	Model          string
	Cwd            string
	Sandbox        SandboxMode
	ApprovalPolicy ApprovalPolicy
	MCPServers     map[string]McpServerConfig

	// WebSearchMode and ReasoningEffort override nonempty client defaults.
	// Leave them empty to inherit those defaults.
	WebSearchMode   WebSearchMode
	ReasoningEffort string

	// ApprovalsReviewer requests a reviewer for this start or fork only.
	// Empty leaves selection to the provider.
	ApprovalsReviewer ApprovalsReviewer

	// ThreadSource classifies this new conversation. The empty string omits
	// classification and leaves the server's default in effect.
	ThreadSource string

	// NetworkAccessEnabled applies to workspace-write sandboxes only.
	// Nil inherits server configuration. A non-nil value requests that
	// command network access be enabled or disabled explicitly.
	NetworkAccessEnabled *bool

	// AdditionalDirectories adds writable roots to a workspace-write thread
	// without changing its working directory. Use absolute native paths
	// without parent traversal components. Nil inherits server configuration.
	// A non-nil empty slice requests no additional roots.
	AdditionalDirectories []string

	// DisableImplicitProjectTrust asks StartThread to reject a start that
	// would implicitly trust the project. Requires WithExperimentalAPI(true)
	// and a provable native CLI. ForkThread rejects true. Accepted starts
	// can still load instructions and run hooks.
	DisableImplicitProjectTrust bool
}

// ResumeOptions supplies overrides when resuming a persisted thread. To
// apply web-search or reasoning overrides, use a connection where the thread
// has not been loaded. Codex may retain the settings of a thread it rejoins.
// Omitted options use the configured SDK defaults or saved server settings.
type ResumeOptions struct {
	// ServiceTier overrides the saved tier. Omit it to preserve server settings.
	ServiceTier ServiceTier

	// ApprovalsReviewer explicitly overrides the reviewer on resume.
	// Empty leaves the saved settings to the provider.
	ApprovalsReviewer ApprovalsReviewer
	Cwd               string
	WebSearchMode     WebSearchMode
	ReasoningEffort   string
}

// RunOptions overrides per-turn knobs when calling Thread.Run or
// Thread.RunStreamed.
type RunOptions struct {
	// ServiceTier requests a tier for this and subsequent turns.
	ServiceTier ServiceTier

	// ServiceTierForTurn overrides the tier for a new turn only. It does
	// not change a turn being steered or the persistent ServiceTier.
	ServiceTierForTurn ServiceTier

	// ParentTurnID identifies the turn that delegated this work. Leave nil
	// for direct user input. Use nonblank UTF-8 IDs exactly as supplied.
	ParentTurnID *string

	// RootTurnID is the first turn in the delegation chain. Pass the parent's
	// observed root when known. A fresh turn defaults to its own root.
	// Both IDs are advisory and ignored when steering an active turn.
	RootTurnID *string

	// OutputSchema constrains the model's final response to match a JSON
	// Schema. Nil means unconstrained text output.
	OutputSchema *OutputSchema

	// CollaborationMode asks Codex app-server to run the turn in an
	// explicit collaboration mode, such as plan mode.
	CollaborationMode *CollaborationMode

	// ReasoningEffort requests a model-supported effort for this and
	// subsequent turns. Empty leaves the server's current value in effect.
	// An explicit CollaborationMode takes precedence.
	ReasoningEffort string

	// CyberAccessProgram optionally selects an authorized program for this turn.
	// It requires experimental opt-in and runtime schema support.
	CyberAccessProgram *CyberAccessProgram

	// Skills are explicitly invoked Codex skills to attach to the turn.
	// Codex app-server expects both the prompt text and the structured
	// skill item so it can load the skill immediately instead of relying on
	// trigger inference from the raw text alone.
	Skills []SkillInput

	// Images are absolute paths to local image files to attach to the turn.
	// Codex streams them to the model as localImage input variants.
	Images []string
}

// CollaborationModeKind is the Codex app-server collaboration mode name.
type CollaborationModeKind string

const (
	// CollaborationModeDefault is Codex's normal execution mode.
	CollaborationModeDefault CollaborationModeKind = "default"
	// CollaborationModePlan asks Codex to ask clarifying questions and stop
	// for plan approval before implementation.
	CollaborationModePlan CollaborationModeKind = "plan"
)

// CollaborationMode is serialized into turn/start params as
// collaborationMode.
type CollaborationMode struct {
	Mode     CollaborationModeKind     `json:"mode"`
	Settings CollaborationModeSettings `json:"settings"`
}

// CollaborationModeSettings mirrors Codex app-server's current
// collaboration-mode settings payload.
type CollaborationModeSettings struct {
	Model                 string  `json:"model"`
	DeveloperInstructions *string `json:"developer_instructions,omitempty"`
	ReasoningEffort       *string `json:"reasoning_effort,omitempty"`
}

// SkillInput identifies one discovered skill to attach to a turn.
// Name is the skill identifier and Path is the absolute SKILL.md/SKILL.json
// path returned by Client.ListSkills.
type SkillInput struct {
	Name string
	Path string
}

// ThreadInfo is the metadata record returned by Codex.ListThreads.
type ThreadInfo struct {
	ThreadID     string          `json:"thread_id"`
	Summary      string          `json:"summary,omitempty"`
	LastModified string          `json:"last_modified,omitempty"` // ISO 8601 UTC
	Cwd          string          `json:"cwd,omitempty"`
	Model        string          `json:"model,omitempty"`
	Archived     bool            `json:"archived,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

// ForkResult is returned by Codex.ForkThread. The new thread ID points to
// the branched copy; the source thread is unchanged.
type ForkResult struct {
	SourceThreadID string `json:"source_thread_id"`
	NewThreadID    string `json:"new_thread_id"`
}

// ThreadListOptions configures Client.ListThreadsPage.
type ThreadListOptions struct {
	Limit          int
	Cursor         string
	Archived       *bool
	Cwd            []string
	SearchTerm     string
	SortKey        string
	SortDirection  string
	ModelProviders []string
	SourceKinds    []string
	UseStateDBOnly bool
}

// ThreadListPage is one page of thread/list results.
type ThreadListPage struct {
	Threads         []ThreadInfo
	NextCursor      string
	BackwardsCursor string
	Raw             json.RawMessage
}

// SortDirection orders turns or items on a history page.
type SortDirection string

const (
	SortDirectionAsc  SortDirection = "asc"
	SortDirectionDesc SortDirection = "desc"
)

// TurnItemsView describes how much item detail a history turn contains.
// An empty response value means the provider did not report the view.
type TurnItemsView string

const (
	TurnItemsViewNotLoaded TurnItemsView = "notLoaded"
	TurnItemsViewSummary   TurnItemsView = "summary"
	TurnItemsViewFull      TurnItemsView = "full"
)

// ThreadTurnsListOptions selects one page for Client.ListThreadTurnsPage.
// Nil pointers and empty enums use provider defaults (descending, summary).
type ThreadTurnsListOptions struct {
	Cursor        *string       `json:"cursor,omitempty"`
	Limit         *uint32       `json:"limit,omitempty"`
	SortDirection SortDirection `json:"sortDirection,omitempty"`
	ItemsView     TurnItemsView `json:"itemsView,omitempty"`
}

// ThreadTurnsPage is one provider-ordered page of turns. Pass NextCursor
// unchanged to continue, or BackwardsCursor with the opposite sort direction
// to include the anchor again. A nil cursor is unavailable.
type ThreadTurnsPage struct {
	Turns           []ThreadHistoryTurn
	NextCursor      *string
	BackwardsCursor *string
	Raw             json.RawMessage
}

// ThreadItemsListOptions selects one page of saved items. Leave TurnID nil
// to read across turns. Order defaults to ascending. Supply either the opaque
// Cursor or an exclusive AnchorItemID within a specific TurnID.
type ThreadItemsListOptions struct {
	TurnID        *string
	Cursor        *string
	AnchorItemID  *string
	Limit         *uint32
	SortDirection SortDirection
}

// ThreadItemsPage preserves provider order. Continue with NextCursor or use
// BackwardsCursor with the opposite sort direction. Nil means unavailable.
type ThreadItemsPage struct {
	Items           []ThreadItemEntry
	NextCursor      *string
	BackwardsCursor *string
	Raw             json.RawMessage
}

// ThreadItemEntry associates a saved item with its turn. Timestamps are
// Unix milliseconds, nil when unrecorded. Raw includes the entire entry.
type ThreadItemEntry struct {
	TurnID        string
	Item          ThreadHistoryItem
	StartedAtMS   *int64
	CompletedAtMS *int64
	Raw           json.RawMessage
}

// ThreadReadOptions configures Client.ReadThread.
type ThreadReadOptions struct {
	IncludeTurns bool
}

// ThreadReadResult is the parsed result of thread/read.
type ThreadReadResult struct {
	Thread ThreadRecord
	Raw    json.RawMessage
}

// ThreadRecord is persisted Codex thread metadata plus optional turns.
type ThreadRecord struct {
	ID        string
	SessionID string
	Name      string
	Preview   string
	Cwd       string
	Model     string
	Path      string
	Status    string
	CreatedAt string
	UpdatedAt string
	Turns     []ThreadHistoryTurn
	Raw       json.RawMessage
}

// ThreadHistoryTurn is one turn returned by thread/read or thread/turns/list.
// Check ItemsView before interpreting empty Items. Raw retains the provider's
// projection, including any additional error or metadata fields.
type ThreadHistoryTurn struct {
	ID           string
	RootTurnID   string // First turn in the chain, empty if unknown.
	ClientTurnID string // Optional provider correlation metadata, empty if unknown.
	Status       string
	Error        string // Provider-reported turn error message when available.
	ItemsView    TurnItemsView
	StartedAt    string
	CompletedAt  string
	Items        []ThreadHistoryItem
	Raw          json.RawMessage
}

// ThreadHistoryItem is a raw persisted item from a thread turn.
type ThreadHistoryItem struct {
	Type string
	ID   string
	Raw  json.RawMessage
}

// GetThreadMessagesOptions configures Client.GetThreadMessages.
type GetThreadMessagesOptions struct {
	Limit  int
	Offset int
}

// ThreadMessage is a read-only persisted user/assistant message extracted
// from thread/read turns.
type ThreadMessage struct {
	Role     string
	ID       string
	ThreadID string
	TurnID   string
	Text     string
	Raw      json.RawMessage
}
