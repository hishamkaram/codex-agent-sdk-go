package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const maxInventoryPages = 100

func collectInventoryPages[T any](callerName string, paginationError error, listPage func(*string) ([]T, *string, error)) ([]T, error) {
	var cursor *string
	items := []T{}
	seenCursors := make(map[string]struct{})
	for range maxInventoryPages {
		data, nextCursor, err := listPage(cursor)
		if err != nil {
			return nil, err
		}
		if data == nil {
			// Older providers may omit data on a single terminal page.
			if cursor == nil && nextCursor == nil {
				return nil, nil
			}
			return nil, fmt.Errorf("codex.Client.%s: response data must be a non-null array", callerName)
		}
		items = append(items, data...)
		if nextCursor == nil {
			return items, nil
		}
		if _, seen := seenCursors[*nextCursor]; seen {
			return nil, fmt.Errorf("codex.Client.%s: repeated cursor: %w", callerName, paginationError)
		}
		seenCursors[*nextCursor] = struct{}{}
		cursor = nextCursor
	}
	return nil, fmt.Errorf("codex.Client.%s: exceeded %d pages: %w", callerName, maxInventoryPages, paginationError)
}

func ListModels(ctx context.Context, send Send, paginationError error) ([]types.ModelInfo, error) {
	return collectInventoryPages("ListModels", paginationError, func(cursor *string) ([]types.ModelInfo, *string, error) {
		page, err := listModelsPage(ctx, send, "ListModels", types.ModelListOptions{Cursor: cursor})
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func ListModelsPage(ctx context.Context, send Send, opts *types.ModelListOptions) (*types.ModelListResult, error) {
	var params types.ModelListOptions
	if opts != nil {
		params = *opts
	}
	page, err := listModelsPage(ctx, send, "ListModelsPage", params)
	if err != nil {
		return nil, err
	}
	if page.Data == nil {
		return nil, fmt.Errorf("codex.Client.ListModelsPage: response data must be a non-null array")
	}
	return page, nil
}

func listModelsPage(ctx context.Context, send Send, callerName string, params types.ModelListOptions) (*types.ModelListResult, error) {
	resp, err := send(ctx, callerName, "model/list", params)
	if err != nil {
		return nil, err
	}
	var result types.ModelListResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", callerName, err)
	}
	return &result, nil
}

func ListExperimentalFeatures(ctx context.Context, send Send, paginationError error) ([]types.ExperimentalFeature, error) {
	return collectInventoryPages("ListExperimentalFeatures", paginationError, func(cursor *string) ([]types.ExperimentalFeature, *string, error) {
		page, err := listExperimentalFeaturesPage(ctx, send, "ListExperimentalFeatures", types.ExperimentalFeatureListOptions{Cursor: cursor})
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func ListExperimentalFeaturesPage(ctx context.Context, send Send, opts *types.ExperimentalFeatureListOptions) (*types.ExperimentalFeatureListResult, error) {
	var params types.ExperimentalFeatureListOptions
	if opts != nil {
		params = *opts
	}
	page, err := listExperimentalFeaturesPage(ctx, send, "ListExperimentalFeaturesPage", params)
	if err != nil {
		return nil, err
	}
	if page.Data == nil {
		return nil, fmt.Errorf("codex.Client.ListExperimentalFeaturesPage: response data must be a non-null array")
	}
	return page, nil
}

func listExperimentalFeaturesPage(ctx context.Context, send Send, callerName string, params types.ExperimentalFeatureListOptions) (*types.ExperimentalFeatureListResult, error) {
	resp, err := send(ctx, callerName, "experimentalFeature/list", params)
	if err != nil {
		return nil, err
	}
	// A missing or null enablement value must not look like explicit false.
	var wire struct {
		Data []struct {
			types.ExperimentalFeature
			Enabled        *bool `json:"enabled"`
			DefaultEnabled *bool `json:"defaultEnabled"`
		} `json:"data"`
		NextCursor *string `json:"nextCursor"`
	}
	if err := json.Unmarshal(resp, &wire); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", callerName, err)
	}
	result := &types.ExperimentalFeatureListResult{NextCursor: wire.NextCursor}
	if wire.Data == nil {
		return result, nil
	}
	result.Data = make([]types.ExperimentalFeature, len(wire.Data))
	for i, row := range wire.Data {
		if row.Name == "" || row.Stage == "" || row.Enabled == nil || row.DefaultEnabled == nil {
			return nil, fmt.Errorf("codex.Client.%s: incomplete feature at data[%d]", callerName, i)
		}
		result.Data[i] = row.ExperimentalFeature
		result.Data[i].Enabled = *row.Enabled
		result.Data[i].DefaultEnabled = *row.DefaultEnabled
	}
	return result, nil
}

func ListMCPServerStatus(ctx context.Context, send Send) (*types.MCPServerStatusListResult, error) {
	return listMCPServerStatusPage(ctx, send, "ListMCPServerStatus", types.MCPServerStatusListOptions{})
}

func ListMCPServerStatusPage(ctx context.Context, send Send, opts *types.MCPServerStatusListOptions) (*types.MCPServerStatusListResult, error) {
	var params types.MCPServerStatusListOptions
	if opts != nil {
		params = *opts
	}
	if params.EnvironmentID != "" && (strings.TrimSpace(params.ThreadID) == "" || strings.TrimSpace(params.ServerName) == "") {
		return nil, fmt.Errorf("codex.Client.ListMCPServerStatusPage: environment ID requires a thread ID and server name")
	}
	switch params.Detail {
	case "", types.MCPServerStatusDetailFull, types.MCPServerStatusDetailToolsAndAuthOnly:
	default:
		return nil, fmt.Errorf("codex.Client.ListMCPServerStatusPage: invalid inventory detail")
	}
	if params.ConnectorID != nil {
		// Use one value for the wire request and the returned page. JSON encoding
		// would otherwise silently replace invalid UTF-8 in the requested ID.
		id := *params.ConnectorID
		if !utf8.ValidString(id) {
			return nil, fmt.Errorf("codex.Client.ListMCPServerStatusPage: connector ID must be valid UTF-8")
		}
		params.ConnectorID = &id
	}
	page, err := listMCPServerStatusPage(ctx, send, "ListMCPServerStatusPage", params)
	if err != nil {
		return nil, err
	}
	if page.Data == nil {
		return nil, fmt.Errorf("codex.Client.ListMCPServerStatusPage: response data must be a non-null array")
	}
	if params.ConnectorID != nil {
		// Older peers can silently ignore connectorId. Apply the same predicate
		// to each owned tool map without dropping registrations or moving cursors.
		for i := range page.Data {
			maps.DeleteFunc(page.Data[i].Tools, func(_ string, tool json.RawMessage) bool {
				return !mcpToolMatchesConnector(tool, *params.ConnectorID)
			})
		}
	}
	return page, nil
}

func mcpToolMatchesConnector(tool json.RawMessage, id string) bool {
	// Map keys preserve exact casing. Missing or non-object metadata and
	// non-string identifiers cannot establish a match, even for an empty ID.
	var fields, meta map[string]json.RawMessage
	if json.Unmarshal(tool, &fields) != nil || json.Unmarshal(fields["_meta"], &meta) != nil {
		return false
	}
	for _, key := range []string{"connector_id", "connectorId"} {
		var value *string
		if raw, ok := meta[key]; ok && json.Unmarshal(raw, &value) == nil && value != nil && *value == id {
			return true
		}
	}
	return false
}

func listMCPServerStatusPage(ctx context.Context, send Send, callerName string, params types.MCPServerStatusListOptions) (*types.MCPServerStatusListResult, error) {
	resp, err := send(ctx, callerName, "mcpServerStatus/list", params)
	if err != nil {
		return nil, err
	}
	var result types.MCPServerStatusListResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", callerName, err)
	}
	return &result, nil
}

func ListApps(ctx context.Context, send Send, paginationError error) ([]types.AppInfo, error) {
	return collectInventoryPages("ListApps", paginationError, func(cursor *string) ([]types.AppInfo, *string, error) {
		page, err := listAppsPage(ctx, send, "ListApps", types.AppListOptions{Cursor: cursor})
		if err != nil {
			return nil, nil, err
		}
		return page.Data, page.NextCursor, nil
	})
}

func ListAppsPage(ctx context.Context, send Send, opts *types.AppListOptions) (*types.AppListResult, error) {
	var params types.AppListOptions
	if opts != nil {
		params = *opts
	}
	page, err := listAppsPage(ctx, send, "ListAppsPage", params)
	if err != nil {
		return nil, err
	}
	if page.Data == nil {
		return nil, fmt.Errorf("codex.Client.ListAppsPage: response data must be a non-null array")
	}
	return page, nil
}

func listAppsPage(ctx context.Context, send Send, callerName string, params types.AppListOptions) (*types.AppListResult, error) {
	resp, err := send(ctx, callerName, "app/list", params)
	if err != nil {
		return nil, err
	}
	var result types.AppListResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", callerName, err)
	}
	return &result, nil
}

func ListSkills(ctx context.Context, send Send, defaultCwd string) ([]types.SkillsCwdGroup, error) {
	var opts types.SkillsListOptions
	if defaultCwd != "" {
		opts.Cwds = []string{defaultCwd}
	}
	return listSkills(ctx, send, "ListSkills", opts)
}

func ListSkillsWithOptions(ctx context.Context, send Send, opts *types.SkillsListOptions) ([]types.SkillsCwdGroup, error) {
	return listSkills(ctx, send, "ListSkillsWithOptions", snapshotSkillsListOptions(opts))
}

func listSkills(ctx context.Context, send Send, callerName string, params types.SkillsListOptions) ([]types.SkillsCwdGroup, error) {
	resp, err := send(ctx, callerName, "skills/list", params)
	if err != nil {
		return nil, err
	}
	var result types.SkillsListResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", callerName, err)
	}
	return result.Data, nil
}

func snapshotSkillsListOptions(opts *types.SkillsListOptions) types.SkillsListOptions {
	if opts == nil {
		return types.SkillsListOptions{}
	}
	snapshot := types.SkillsListOptions{Cwds: slices.Clone(opts.Cwds)}
	if opts.ForceReload != nil {
		forceReload := *opts.ForceReload
		snapshot.ForceReload = &forceReload
	}
	return snapshot
}
