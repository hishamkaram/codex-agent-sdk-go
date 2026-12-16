package types

import (
	"encoding/json"
	"testing"
)

func TestMCPConfigJSONPreservesLegacyAndReadinessFields(t *testing.T) {
	t.Parallel()

	boolPtr := func(v bool) *bool { return &v }
	tests := []struct {
		name string
		in   any
		want string
	}{
		{
			name: "stdio_omits_unset_readiness_fields",
			in:   McpStdioConfig{Command: "local-mcp", Args: []string{"--stdio"}},
			want: `{"command":"local-mcp","args":["--stdio"]}`,
		},
		{
			name: "stdio_explicit_false_and_catalog",
			in: McpStdioConfig{
				Command:          "local-mcp",
				Required:         boolPtr(false),
				StartupReadiness: MCPStartupReadinessCatalog,
			},
			want: `{"command":"local-mcp","required":false,"startup_readiness":"catalog"}`,
		},
		{
			name: "http_explicit_true_and_connection",
			in: McpStreamableHTTPConfig{
				URL:              "https://mcp.example.test",
				Required:         boolPtr(true),
				StartupReadiness: MCPStartupReadinessConnection,
			},
			want: `{"url":"https://mcp.example.test","required":true,"startup_readiness":"connection"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("json = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestMCPServerStatusDecodesRuntimeStatusAndToolsError(t *testing.T) {
	t.Parallel()

	raw := `{
		"data": [
			{
				"name": "dormant-cached",
				"authStatus": "unsupported",
				"runtimeStatus": "notStarted",
				"tools": {"sentinel": {"name": "sentinel", "inputSchema": {"type": "object"}}},
				"toolsError": null,
				"resources": [],
				"resourceTemplates": []
			},
			{
				"name": "failed-discovery",
				"authStatus": "unsupported",
				"runtimeStatus": "failed",
				"tools": {},
				"toolsError": "tool discovery failed",
				"resources": [],
				"resourceTemplates": []
			},
			{
				"name": "legacy-omitted",
				"authStatus": "unknown",
				"tools": {},
				"resources": [],
				"resourceTemplates": []
			},
			{
				"name": "explicit-nulls",
				"authStatus": "unknown",
				"runtimeStatus": null,
				"tools": {},
				"toolsError": null,
				"resources": [],
				"resourceTemplates": []
			},
			{
				"name": "future-status",
				"authStatus": "oAuth",
				"runtimeStatus": "warmingUp",
				"tools": {},
				"resources": [],
				"resourceTemplates": []
			}
		]
	}`

	var result MCPServerStatusListResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 5 {
		t.Fatalf("len(Data) = %d, want 5", len(result.Data))
	}

	dormant := result.Data[0]
	if dormant.RuntimeStatus == nil || *dormant.RuntimeStatus != MCPServerRuntimeStatusNotStarted {
		t.Fatalf("dormant RuntimeStatus = %v, want %q", dormant.RuntimeStatus, MCPServerRuntimeStatusNotStarted)
	}
	if dormant.Tools["sentinel"] == nil || dormant.ToolsError != nil {
		t.Fatalf("dormant tools/toolsError = %v / %v, want cached tool and nil error", dormant.Tools, dormant.ToolsError)
	}

	failed := result.Data[1]
	if failed.RuntimeStatus == nil || *failed.RuntimeStatus != MCPServerRuntimeStatusFailed {
		t.Fatalf("failed RuntimeStatus = %v, want %q", failed.RuntimeStatus, MCPServerRuntimeStatusFailed)
	}
	if failed.ToolsError == nil || *failed.ToolsError != "tool discovery failed" {
		t.Fatalf("failed ToolsError = %v, want %q", failed.ToolsError, "tool discovery failed")
	}

	for _, idx := range []int{2, 3} {
		if result.Data[idx].RuntimeStatus != nil || result.Data[idx].ToolsError != nil {
			t.Fatalf("row %d expected nil RuntimeStatus and ToolsError, got %+v", idx, result.Data[idx])
		}
	}

	future := result.Data[4]
	if future.RuntimeStatus == nil || *future.RuntimeStatus != MCPServerRuntimeStatus("warmingUp") {
		t.Fatalf("future RuntimeStatus = %v, want %q", future.RuntimeStatus, "warmingUp")
	}
}

func TestMCPServerStatusOwnsMetadata(t *testing.T) {
	t.Parallel()

	raw := []byte(`{"name":"stdio","httpUrl":null,"serverInfo":{"name":"fixture","version":"1","future":true},"serverCapabilities":{},"toolListMeta":[false,9007199254740993]}`)
	var row MCPServerStatus
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatal(err)
	}
	clear(raw)
	if row.HTTPURL != nil || string(row.ServerInfo) != `{"name":"fixture","version":"1","future":true}` ||
		string(row.ServerCapabilities) != "{}" || string(row.ToolListMeta) != "[false,9007199254740993]" {
		t.Fatal("lost owned metadata, empty capabilities or opaque catalog value")
	}

	if err := json.Unmarshal([]byte(`{"name":"legacy"}`), &row); err != nil {
		t.Fatal(err)
	}
	if row.ServerInfo != nil || row.ServerCapabilities != nil || row.ToolListMeta != nil {
		t.Fatal("old peer inherited another registration's metadata")
	}
}
