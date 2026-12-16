package types

import "encoding/json"

// ModelListOptions selects one page for Client.ListModelsPage. Nil cursor and
// limit use the provider defaults. An explicit IncludeHidden overrides the
// provider's default filter, including when it is false.
type ModelListOptions struct {
	Cursor        *string `json:"cursor,omitempty"`
	Limit         *uint32 `json:"limit,omitempty"`
	IncludeHidden *bool   `json:"includeHidden,omitempty"`
	ModelProvider string  `json:"modelProvider,omitempty"`
}

// ModelListResult is one page of model/list. A nil NextCursor marks the last
// page. Otherwise, pass the exact cursor and the same filters to continue.
type ModelListResult struct {
	Data       []ModelInfo `json:"data"`
	NextCursor *string     `json:"nextCursor,omitempty"`
}

// MultiAgentVersion identifies the multi-agent runtime declared by a model in
// provider discovery metadata. Unknown future provider values are preserved as
// their wire string.
type MultiAgentVersion string

const (
	MultiAgentVersionDisabled MultiAgentVersion = "disabled"
	MultiAgentVersionV1       MultiAgentVersion = "v1"
	MultiAgentVersionV2       MultiAgentVersion = "v2"
)

// DaybreakAvailability describes the server-resolved Daybreak availability
// advertised by model discovery for a caller and model. Unknown future
// provider values are preserved as their wire string.
type DaybreakAvailability string

const (
	DaybreakAvailabilityAvailable           DaybreakAvailability = "available"
	DaybreakAvailabilityEnrollmentRequired  DaybreakAvailability = "enrollmentRequired"
	DaybreakAvailabilityUnavailableForModel DaybreakAvailability = "unavailableForModel"
	DaybreakAvailabilityDefault             DaybreakAvailability = "default"
)

// ModelServiceTier describes one provider-advertised service tier for a model.
type ModelServiceTier struct {
	// ID is the canonical provider service-tier identifier.
	ID string `json:"id"`
	// Name is the user-facing tier name.
	Name string `json:"name"`
	// Description explains the tier's characteristics.
	Description string `json:"description"`
}

// ModelAccessPrograms carries caller-specific access-program metadata
// advertised by model discovery. The provider enforces authorization and
// runtime capability checks separately.
type ModelAccessPrograms struct {
	// Cyber lists explicit CyberAccessProgram values advertised by the
	// provider for this caller and model. Unknown future values are retained
	// as their wire string. Nil indicates an omitted or null field. An
	// explicit [] decodes as a non-nil empty slice.
	Cyber []CyberAccessProgram `json:"cyber,omitempty"`
	// DaybreakAvailability is the server-resolved Daybreak availability for
	// this caller and model when reported. Nil distinguishes
	// an omitted field (for example, Codex 0.171.0) or null from an explicit
	// DaybreakAvailabilityDefault ("default") value.
	DaybreakAvailability *DaybreakAvailability `json:"daybreakAvailability,omitempty"`
}

// ModelInfo describes one model the codex app-server is willing to
// route turns to. The provider owns catalog metadata and enforces runtime
// turn-selection rules and capability checks.
type ModelInfo struct {
	// ID is the canonical model identifier reported by the app server.
	// Use this when calling SetModel or WriteConfigValue("model", id).
	ID string `json:"id"`
	// Model is a duplicate of ID in codex 0.121.0; preserved for
	// forward-compat in case codex de-duplicates them.
	Model string `json:"model,omitempty"`
	// DisplayName is the user-facing name shown in the TUI's /model
	// picker (often equals ID).
	DisplayName string `json:"displayName,omitempty"`
	// Description is the one-liner shown next to the model name.
	Description string `json:"description,omitempty"`
	// ModelSpecialty identifies an optional provider-defined specialty tag
	// for the model, or nil when omitted or null.
	ModelSpecialty *string `json:"modelSpecialty,omitempty"`
	// Hidden means the model is not exposed in the default /model
	// picker but can still be selected programmatically.
	Hidden bool `json:"hidden"`
	// IsDefault marks the model the server uses when no override is
	// in effect. Exactly one model has IsDefault=true per response.
	IsDefault bool `json:"isDefault,omitempty"`
	// InputModalities lists the input types the model accepts.
	// Observed: ["text"], ["text", "image"].
	InputModalities []string `json:"inputModalities,omitempty"`
	// SupportedReasoningEfforts lists every reasoning depth the user
	// can pick. Empty for non-reasoning models.
	SupportedReasoningEfforts []ReasoningEffortInfo `json:"supportedReasoningEfforts,omitempty"`
	// DefaultReasoningEffort is one of the SupportedReasoningEfforts
	// values. Empty for non-reasoning models.
	DefaultReasoningEffort string `json:"defaultReasoningEffort,omitempty"`
	// SupportsPersonality reports whether the provider advertised personality
	// support for this model. The Codex 0.171.0 and 0.172.0 schemas describe
	// this legacy field as always false. The SDK preserves the wire value.
	//
	// Deprecated: This field is kept for compatibility with older providers.
	SupportsPersonality bool `json:"supportsPersonality,omitempty"`
	// MultiAgentVersion is the multi-agent runtime declared by this model,
	// when available. Nil distinguishes an omitted or null provider field
	// from an explicit MultiAgentVersionDisabled ("disabled") value.
	MultiAgentVersion *MultiAgentVersion `json:"multiAgentVersion,omitempty"`
	// AdditionalSpeedTiers lists legacy speed modes (such as "fast") when
	// reported by the provider. The SDK preserves the wire value as reported
	// without synthesizing it from ServiceTiers.
	//
	// Deprecated: Use ServiceTiers instead.
	AdditionalSpeedTiers []string `json:"additionalSpeedTiers,omitempty"`
	// ServiceTiers lists the model's provider-advertised service tiers in
	// server order. Nil indicates an omitted or null field, as with older
	// providers. An explicit [] decodes as a non-nil empty slice.
	ServiceTiers []ModelServiceTier `json:"serviceTiers,omitempty"`
	// DefaultServiceTier is the catalog default service tier ID for this
	// model when configured, or nil when omitted or null.
	DefaultServiceTier *string `json:"defaultServiceTier,omitempty"`
	// AvailableAccessPrograms reports caller-specific access-program metadata
	// when provided by the catalog, or nil when omitted or null.
	AvailableAccessPrograms *ModelAccessPrograms `json:"availableAccessPrograms,omitempty"`
	// Upgrade names the model codex will redirect to when this model
	// is being deprecated. nil if no upgrade is pending.
	Upgrade *string `json:"upgrade,omitempty"`
	// UpgradeInfo carries the migration markdown shown in the TUI's
	// upgrade banner.
	UpgradeInfo *ModelUpgradeInfo `json:"upgradeInfo,omitempty"`
	// AvailabilityNux is reserved for future client-side onboarding
	// flows; opaque JSON in v0.121.0.
	AvailabilityNux json.RawMessage `json:"availabilityNux,omitempty"`
}

// ReasoningEffortInfo describes one reasoning-effort tier on a model.
type ReasoningEffortInfo struct {
	// ReasoningEffort is the canonical value to set via
	// WriteConfigValue("model_reasoning_effort", ...). Observed:
	// "minimal", "low", "medium", "high", "xhigh".
	ReasoningEffort string `json:"reasoningEffort"`
	// Description is the user-facing label shown next to the value.
	Description string `json:"description,omitempty"`
}

// ModelUpgradeInfo carries the deprecation/migration message shown to
// users on a model that has a successor.
type ModelUpgradeInfo struct {
	Model             string  `json:"model"`
	UpgradeCopy       *string `json:"upgradeCopy,omitempty"`
	ModelLink         *string `json:"modelLink,omitempty"`
	MigrationMarkdown string  `json:"migrationMarkdown,omitempty"`
}

// ExperimentalFeatureListOptions requests one page of experimental features.
type ExperimentalFeatureListOptions struct {
	// Cursor is the previous NextCursor. Keep even an empty string unchanged.
	Cursor *string `json:"cursor,omitempty"`
	// Limit requests a page size. Nil leaves the size to the provider.
	Limit *uint32 `json:"limit,omitempty"`
	// ThreadID requests enablement from a loaded thread's refreshed config.
	// Empty requests the global inventory. Older providers may ignore this field.
	ThreadID string `json:"threadId,omitempty"`
}

// ExperimentalFeatureListResult is one page from experimentalFeature/list.
type ExperimentalFeatureListResult struct {
	Data []ExperimentalFeature `json:"data"`
	// NextCursor is nil on the last page.
	NextCursor *string `json:"nextCursor,omitempty"`
}

// ExperimentalFeature is one entry in experimentalFeature/list.
type ExperimentalFeature struct {
	// Name is the canonical feature key. Use this when calling
	// SetExperimentalFeature(name, enabled).
	Name string `json:"name"`
	// Stage is the feature's lifecycle. Observed: "stable",
	// "underDevelopment", "beta".
	Stage string `json:"stage"`
	// DisplayName / Description / Announcement may be null.
	DisplayName  *string `json:"displayName,omitempty"`
	Description  *string `json:"description,omitempty"`
	Announcement *string `json:"announcement,omitempty"`
	// Enabled is the configured value reported by the provider.
	// It does not grant permission to use the feature.
	Enabled bool `json:"enabled"`
	// DefaultEnabled is what the feature defaults to when the user
	// has not overridden it.
	DefaultEnabled bool `json:"defaultEnabled"`
}

// SetExperimentalFeatureParams is the request shape for
// `experimentalFeature/enablement/set`. Verified against codex
// 0.121.0 schema:
//
//	{"enablement": {"shell_tool": true, "tool_search": false}}
//
// The map key is the canonical feature name; values are the desired
// boolean state. Omitted features are left unchanged.
type SetExperimentalFeatureParams struct {
	Enablement map[string]bool `json:"enablement"`
}
