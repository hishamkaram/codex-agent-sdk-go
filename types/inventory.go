package types

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// MCPServerStatusDetail controls how much data a status page fetches.
type MCPServerStatusDetail string

const (
	MCPServerStatusDetailFull             MCPServerStatusDetail = "full"
	MCPServerStatusDetailToolsAndAuthOnly MCPServerStatusDetail = "toolsAndAuthOnly"
)

// MCPServerStatusListOptions selects one page for Client.ListMCPServerStatusPage.
// EnvironmentID requires both ThreadID and ServerName. Omitting Detail uses
// the provider's full-detail default.
type MCPServerStatusListOptions struct {
	Cursor        *string               `json:"cursor,omitempty"`
	Limit         *uint32               `json:"limit,omitempty"`
	ThreadID      string                `json:"threadId,omitempty"`
	ServerName    string                `json:"serverName,omitempty"`
	EnvironmentID string                `json:"environmentId,omitempty"`
	Detail        MCPServerStatusDetail `json:"detail,omitempty"`
	// ConnectorID keeps tools with this exact _meta.connector_id or
	// _meta.connectorId. Nil leaves tools unfiltered. Repeat it on every page.
	// This limits discovery only and grants no authority to invoke a tool.
	ConnectorID *string `json:"connectorId,omitempty"`
}

// MCPServerStatusListResult is one page of mcpServerStatus/list. A nil
// NextCursor marks the last page. Otherwise, pass the exact cursor and the
// same filters to continue.
type MCPServerStatusListResult struct {
	Data       []MCPServerStatus `json:"data"`
	NextCursor *string           `json:"nextCursor,omitempty"`
}

// MCPServerRuntimeStatus reports the peer-owned thread-runtime connection state
// for one MCP server registration. Unrecognized future values are preserved.
type MCPServerRuntimeStatus string

const (
	MCPServerRuntimeStatusNotStarted             MCPServerRuntimeStatus = "notStarted"
	MCPServerRuntimeStatusStarting               MCPServerRuntimeStatus = "starting"
	MCPServerRuntimeStatusConnected              MCPServerRuntimeStatus = "connected"
	MCPServerRuntimeStatusAuthenticationRequired MCPServerRuntimeStatus = "authenticationRequired"
	MCPServerRuntimeStatusFailed                 MCPServerRuntimeStatus = "failed"
	MCPServerRuntimeStatusCancelled              MCPServerRuntimeStatus = "cancelled" //nolint:misspell // Exact spelling from the Codex McpServerConnectionStatus schema.
	MCPServerRuntimeStatusDisabled               MCPServerRuntimeStatus = "disabled"
)

// MCPServerStatus describes one configured MCP server's runtime state.
// Distinct from McpServerStatusInfo (the config-side type in mcp.go) —
// this one is reported by the server, not requested.
type MCPServerStatus struct {
	// Name is the server identifier from config.toml.
	Name string `json:"name"`
	// EnvironmentID identifies the environment of this registration. Nil
	// denotes a thread-wide registration or an older server that omitted it.
	EnvironmentID *string `json:"environmentId,omitempty"`
	// PluginID is the provider-reported plugin association, if any.
	PluginID *string `json:"pluginId,omitempty"`
	// HTTPOrigin is the reported origin without credentials, path, query or
	// fragment. It is descriptive metadata, never an authentication identity.
	HTTPOrigin *string `json:"httpOrigin,omitempty"`
	// HTTPURL is the optional full endpoint, including potentially sensitive
	// path and query data. Read it explicitly and do not log it.
	HTTPURL *string `json:"-"`
	// ServerInfo holds the initialized server's presentation metadata.
	// For all three raw fields, nil means omitted and JSON null means unavailable.
	// The row owns these bytes and excludes them and HTTPURL from JSON output.
	ServerInfo json.RawMessage `json:"-"`
	// ServerCapabilities preserves the initialized server's advertised capabilities,
	// including extensions. An empty object is distinct from unavailable metadata.
	ServerCapabilities json.RawMessage `json:"-"`
	// ToolListMeta is opaque _meta from the first page of the corresponding catalog.
	ToolListMeta json.RawMessage `json:"-"`
	// AuthStatus describes how the SDK is authenticating to the
	// server. Observed: "bearerToken", "oauth", "none".
	AuthStatus string `json:"authStatus,omitempty"`
	// RuntimeStatus is the peer-reported thread-runtime connection state.
	// Nil when unavailable, omitted by an older peer, or after config changes.
	// Never infer connected from nonempty Tools or a nil ToolsError.
	RuntimeStatus *MCPServerRuntimeStatus `json:"runtimeStatus,omitempty"`
	// Tools is a MAP from tool-name to tool-metadata, NOT an array.
	// Keys are tool identifiers; values vary by server type.
	Tools map[string]json.RawMessage `json:"tools,omitempty"`
	// ToolsError is the peer-reported tool-discovery error when no catalog was
	// returned. Nil when a catalog (including a cached or empty catalog) is
	// returned or when omitted by an older peer. Avoid logging raw text.
	ToolsError *string `json:"toolsError,omitempty"`
	// Resources is the list of MCP resources the server exposes.
	Resources []json.RawMessage `json:"resources,omitempty"`
	// ResourceTemplates is the list of MCP resource templates.
	ResourceTemplates []json.RawMessage `json:"resourceTemplates,omitempty"`
}

// UnmarshalJSON captures the full endpoint and opaque metadata on input only.
// Decode a fresh registration so reused rows never retain another server's data.
func (s *MCPServerStatus) UnmarshalJSON(data []byte) error {
	type fields MCPServerStatus
	var wire struct {
		fields
		HTTPURL            *string         `json:"httpUrl"`
		ServerInfo         json.RawMessage `json:"serverInfo"`
		ServerCapabilities json.RawMessage `json:"serverCapabilities"`
		ToolListMeta       json.RawMessage `json:"toolListMeta"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode MCP server status: %w", err)
	}
	*s = MCPServerStatus(wire.fields)
	s.HTTPURL = wire.HTTPURL
	s.ServerInfo = wire.ServerInfo
	s.ServerCapabilities = wire.ServerCapabilities
	s.ToolListMeta = wire.ToolListMeta
	return nil
}

// AppListOptions selects one page of app/list. Nil options use provider
// defaults. A non-nil ForceRefetch sends its value, including explicit false.
type AppListOptions struct {
	Cursor       *string `json:"cursor,omitempty"`
	Limit        *uint32 `json:"limit,omitempty"`
	ThreadID     string  `json:"threadId,omitempty"`
	ForceRefetch *bool   `json:"forceRefetch,omitempty"`
}

// AppListResult is one page of app/list. A nil NextCursor marks the last
// page. Otherwise, pass the exact cursor and the same options to continue.
type AppListResult struct {
	Data       []AppInfo `json:"data"`
	NextCursor *string   `json:"nextCursor,omitempty"`
}

// AppInfo is one entry in the experimental app/list inventory.
type AppInfo struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source,omitempty"`  // legacy source
	Version     string `json:"version,omitempty"` // legacy version
	// Enabled reflects provider isEnabled, falling back to legacy enabled.
	// An unreported setting retains the legacy false value.
	Enabled bool `json:"enabled,omitempty"`
	// IsAccessible is the separately reported accessibility. Nil means unreported.
	IsAccessible        *bool        `json:"isAccessible,omitempty"`
	DistributionChannel *string      `json:"distributionChannel,omitempty"`
	AppMetadata         *AppMetadata `json:"appMetadata,omitempty"`
	// Raw owns a copy of the complete provider object, including unrecognized fields.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON prefers current provider enablement and preserves the legacy
// public JSON representation on marshal.
func (a *AppInfo) UnmarshalJSON(data []byte) error {
	type fields AppInfo
	var wire *struct {
		fields
		LegacyEnabled json.RawMessage `json:"enabled"`
		IsEnabled     *bool           `json:"isEnabled"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode app: %w", err)
	}
	if wire == nil {
		return fmt.Errorf("decode app: expected an object")
	}
	switch {
	case wire.IsEnabled != nil:
		wire.Enabled = *wire.IsEnabled
	case wire.LegacyEnabled != nil:
		if err := json.Unmarshal(wire.LegacyEnabled, &wire.Enabled); err != nil {
			return fmt.Errorf("decode legacy app enablement: %w", err)
		}
	}
	*a = AppInfo(wire.fields)
	a.Raw = bytes.Clone(data)
	return nil
}

// AppMetadata carries the provider's nested appMetadata descriptor.
type AppMetadata struct {
	Version                    *string         `json:"version,omitempty"`
	VersionID                  *string         `json:"versionId,omitempty"`
	VersionNotes               *string         `json:"versionNotes,omitempty"`
	Categories                 []string        `json:"categories,omitempty"`
	SubCategories              []string        `json:"subCategories,omitempty"`
	Developer                  *string         `json:"developer,omitempty"`
	FirstPartyRequiresInstall  *bool           `json:"firstPartyRequiresInstall,omitempty"`
	Review                     *AppReview      `json:"review,omitempty"`
	Screenshots                []AppScreenshot `json:"screenshots,omitempty"`
	SEODescription             *string         `json:"seoDescription,omitempty"`
	ShowInComposerWhenUnlinked *bool           `json:"showInComposerWhenUnlinked,omitempty"`
}

// AppReview reports the provider's review status.
type AppReview struct {
	Status string `json:"status"`
}

// AppScreenshot describes a screenshot in the provider's app catalog.
type AppScreenshot struct {
	FileID     *string `json:"fileId,omitempty"`
	URL        *string `json:"url,omitempty"`
	UserPrompt string  `json:"userPrompt"`
}

// SkillsListOptions configures Client.ListSkillsWithOptions.
//
// Nil or empty Cwds omits `cwds` so Codex discovers skills for the provider's
// default working directory. Explicit Cwds are sent in caller order. Nil
// ForceReload omits `forceReload`; an explicit false or true is forwarded
// verbatim.
type SkillsListOptions struct {
	Cwds        []string `json:"cwds,omitempty"`
	ForceReload *bool    `json:"forceReload,omitempty"`
}

// SkillsListResult is the response of `skills/list`. Codex returns
// skills GROUPED BY discovery directory — each top-level row covers
// one cwd's discovered skills. To get a flat list, iterate
// SkillsCwdGroup.Skills across every Data entry.
//
// Wire shape (verified live):
//
//	{"data": [{"cwd": "...", "errors": [...], "skills": [<Skill>, ...]}, ...]}
type SkillsListResult struct {
	Data []SkillsCwdGroup `json:"data"`
}

// SkillsCwdGroup is one cwd's worth of discovered skills. The errors
// field collects parse failures (e.g., a SKILL.md with malformed
// frontmatter); skills proceed for valid entries.
type SkillsCwdGroup struct {
	Cwd    string            `json:"cwd"`
	Errors []json.RawMessage `json:"errors,omitempty"`
	Skills []Skill           `json:"skills,omitempty"`
}

// Skill is one discovered skill. Mirrors what the TUI's `/plugins`
// (when scope is set) and `/mcp` show.
type Skill struct {
	// Name is the skill identifier (matches the directory name).
	Name string `json:"name"`
	// Path is the absolute path to the SKILL.md or SKILL.json file.
	Path string `json:"path,omitempty"`
	// Scope preserves the provider's discovery scope string. Codex 0.172.0
	// defines "user", "repo", "system", and "admin".
	Scope string `json:"scope,omitempty"`
	// Enabled is the merged config setting (defaults to true unless
	// the user has disabled the skill via skills/config/write).
	Enabled bool `json:"enabled"`
	// Description is the long-form description used by codex's
	// trigger logic to decide when to load the skill.
	Description string `json:"description,omitempty"`
	// ShortDescription is the legacy short_description from SKILL.md when
	// present. Prefer Interface.ShortDescription when both are populated.
	ShortDescription *string `json:"shortDescription,omitempty"`
	// PluginID identifies the owning plugin (matching PluginSummary.id) when
	// known. Nil when the skill is not plugin-owned or omitted by older
	// providers.
	PluginID *string `json:"pluginId,omitempty"`
	// Interface is the user-facing metadata (display name, icons,
	// short description, default prompt).
	Interface *SkillInterface `json:"interface,omitempty"`
	// Dependencies declares MCP servers / tools the skill needs to
	// function. Empty for self-contained skills.
	Dependencies *SkillDependencies `json:"dependencies,omitempty"`
}

// SkillInterface holds the UI-facing metadata for a skill.
type SkillInterface struct {
	DisplayName      string  `json:"displayName,omitempty"`
	ShortDescription string  `json:"shortDescription,omitempty"`
	DefaultPrompt    string  `json:"defaultPrompt,omitempty"`
	BrandColor       *string `json:"brandColor,omitempty"`
	IconLarge        string  `json:"iconLarge,omitempty"`
	IconSmall        string  `json:"iconSmall,omitempty"`
	// IconLargeURL is the remote large icon URL from the plugin catalog when
	// reported by the provider.
	IconLargeURL *string `json:"iconLargeUrl,omitempty"`
	// IconSmallURL is the remote small icon URL from the plugin catalog when
	// reported by the provider.
	IconSmallURL *string `json:"iconSmallUrl,omitempty"`
}

// SkillDependencies declares external dependencies. Currently only
// MCP-server tool dependencies are observed in the wild.
type SkillDependencies struct {
	Tools []json.RawMessage `json:"tools,omitempty"`
}
