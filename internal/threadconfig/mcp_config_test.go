package threadconfig

import (
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func boolPtr(v bool) *bool { return &v }

func TestEncodeMCPServerOptions(t *testing.T) {
	t.Parallel()

	const endpoint = "https://mcp.example.test"
	for _, tc := range []struct {
		name   string
		config types.McpServerConfig
		want   string
	}{
		{
			name:   "options omitted",
			config: &types.McpStdioConfig{Command: "local-mcp", EnvironmentVariables: map[string]string{}, Args: []string{}},
			want:   `{"command":"local-mcp"}`,
		},
		{
			name: "legacy bearer with env and typed approval",
			config: types.McpStreamableHTTPConfig{
				URL: endpoint, AuthType: "bearer", BearerTokenEnvVar: "SDK_MCP_TOKEN",
				ToolTimeoutMs: 1, ToolApprovalMode: types.MCPToolApprovalApprove,
				Headers: map[string]string{"X-MCP-Sentinel": "fixture"},
			},
			want: `{"url":"https://mcp.example.test","bearer_token_env_var":"SDK_MCP_TOKEN","tool_timeout_sec":0.001,"default_tools_approval_mode":"approve","http_headers":{"X-MCP-Sentinel":"fixture"}}`,
		},
		{
			name:   "typed OAuth",
			config: types.McpStreamableHTTPConfig{URL: endpoint, Auth: types.MCPHTTPAuthOAuth, ToolApprovalMode: types.MCPToolApprovalPrompt},
			want:   `{"url":"https://mcp.example.test","auth":"oauth","default_tools_approval_mode":"prompt"}`,
		},
		{
			name: "ChatGPT with explicit credential precedence and matching approval fields",
			config: types.McpStreamableHTTPConfig{
				URL: endpoint, Auth: types.MCPHTTPAuthChatGPT, BearerTokenEnvVar: "SDK_MCP_TOKEN",
				ToolApprovalMode: types.MCPToolApprovalAuto, DefaultApprovalMode: types.ApprovalPolicy("auto"),
			},
			want: `{"url":"https://mcp.example.test","auth":"chatgpt","bearer_token_env_var":"SDK_MCP_TOKEN","default_tools_approval_mode":"auto"}`,
		},
		{
			name:   "EMA",
			config: types.McpStreamableHTTPConfig{URL: endpoint, Auth: types.MCPHTTPAuthEMA, Headers: map[string]string{"X-Correlation-ID": "fixture"}},
			want:   `{"url":"https://mcp.example.test","auth":"ema_auth","http_headers":{"X-Correlation-ID":"fixture"}}`,
		},
		{
			name: "stdio explicit required false and catalog readiness",
			config: types.McpStdioConfig{
				Command:          "local-mcp",
				Required:         boolPtr(false),
				StartupReadiness: types.MCPStartupReadinessCatalog,
			},
			want: `{"command":"local-mcp","required":false,"startup_readiness":"catalog"}`,
		},
		{
			name: "stdio explicit required true and connection readiness",
			config: types.McpStdioConfig{
				Command:          "local-mcp",
				Required:         boolPtr(true),
				StartupReadiness: types.MCPStartupReadinessConnection,
			},
			want: `{"command":"local-mcp","required":true,"startup_readiness":"connection"}`,
		},
		{
			name: "stdio required only omits startup readiness",
			config: types.McpStdioConfig{
				Command:  "local-mcp",
				Required: boolPtr(true),
			},
			want: `{"command":"local-mcp","required":true}`,
		},
		{
			name: "http explicit required false and connection readiness",
			config: types.McpStreamableHTTPConfig{
				URL:              endpoint,
				Required:         boolPtr(false),
				StartupReadiness: types.MCPStartupReadinessConnection,
			},
			want: `{"url":"https://mcp.example.test","required":false,"startup_readiness":"connection"}`,
		},
		{
			name: "http explicit required true and catalog readiness",
			config: types.McpStreamableHTTPConfig{
				URL:              endpoint,
				Required:         boolPtr(true),
				StartupReadiness: types.MCPStartupReadinessCatalog,
			},
			want: `{"url":"https://mcp.example.test","required":true,"startup_readiness":"catalog"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := encodeMCPServer(tc.config)
			if err != nil {
				t.Fatal(err)
			}
			assertThreadConfigJSON(t, wire, tc.want)
		})
	}
}

func TestBuildMCPServerOverridesSnapshotsCallerSettings(t *testing.T) {
	t.Parallel()

	args := []string{"--stdio"}
	env := map[string]string{"SDK_MCP_SENTINEL": "original"}
	headers := map[string]string{"X-MCP-Sentinel": "original"}
	stdioRequired := true
	httpRequired := false
	defaults := map[string]types.McpServerConfig{
		"stdio": types.McpStdioConfig{
			Command:              "local-mcp",
			Args:                 args,
			EnvironmentVariables: env,
			Required:             &stdioRequired,
			StartupReadiness:     types.MCPStartupReadinessConnection,
		},
		"http": types.McpStreamableHTTPConfig{
			URL:              "https://mcp.example.test",
			Headers:          headers,
			Required:         &httpRequired,
			StartupReadiness: types.MCPStartupReadinessCatalog,
		},
	}

	wire, err := buildMCPServerOverrides(defaults, nil)
	if err != nil {
		t.Fatal(err)
	}
	args[0] = "--changed"
	env["SDK_MCP_SENTINEL"] = "changed"
	headers["X-MCP-Sentinel"] = "changed"
	stdioRequired = false
	httpRequired = true
	delete(defaults, "stdio")

	assertThreadConfigJSON(t, wire, `{
		"stdio":{"command":"local-mcp","args":["--stdio"],"env":{"SDK_MCP_SENTINEL":"original"},"required":true,"startup_readiness":"connection"},
		"http":{"url":"https://mcp.example.test","http_headers":{"X-MCP-Sentinel":"original"},"required":false,"startup_readiness":"catalog"}
	}`)
}

func TestEncodeMCPServerRejectsInvalidStartupReadinessWithoutLeakingValue(t *testing.T) {
	t.Parallel()

	const secret = "synthetic-private-readiness"
	for _, tc := range []struct {
		name   string
		config types.McpServerConfig
	}{
		{"stdio", types.McpStdioConfig{Command: "local-mcp", StartupReadiness: types.MCPStartupReadiness(secret)}},
		{"http", types.McpStreamableHTTPConfig{URL: "https://mcp.example.test", StartupReadiness: types.MCPStartupReadiness(secret)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := encodeMCPServer(tc.config); err == nil {
				t.Fatal("expected invalid StartupReadiness error")
			} else if !strings.Contains(err.Error(), "startup readiness") || strings.Contains(err.Error(), secret) {
				t.Fatalf("unexpected error = %v", err)
			}
		})
	}
}

func TestBuildCreationTracksEffectiveMCPStartupReadiness(t *testing.T) {
	t.Parallel()

	reqDefault := true
	defaults := types.NewCodexOptions().WithMCPServers(map[string]types.McpServerConfig{
		"default": types.McpStdioConfig{
			Command:          "default-mcp",
			Required:         &reqDefault,
			StartupReadiness: types.MCPStartupReadinessConnection,
		},
	})

	inherited, err := BuildCreation(defaults, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if inherited.MCPStartupReadiness != types.MCPStartupReadinessConnection {
		t.Fatalf("inherited MCPStartupReadiness = %q, want %q", inherited.MCPStartupReadiness, types.MCPStartupReadinessConnection)
	}

	// Mutating caller storage after BuildCreation must not change the built request.
	reqDefault = false
	assertThreadConfigJSON(t, inherited.Params["config"], `{"mcp_servers":{"default":{"command":"default-mcp","required":true,"startup_readiness":"connection"}}}`)

	// Per-thread override without readiness clears readiness requirement for compatibility checks.
	reqOverride := true
	overridden, err := BuildCreation(defaults, &types.ThreadOptions{
		MCPServers: map[string]types.McpServerConfig{
			"override": types.McpStdioConfig{Command: "override-mcp", Required: &reqOverride},
		},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if overridden.MCPStartupReadiness != "" {
		t.Fatalf("overridden MCPStartupReadiness = %q, want empty", overridden.MCPStartupReadiness)
	}
	assertThreadConfigJSON(t, overridden.Params["config"], `{"mcp_servers":{"override":{"command":"override-mcp","required":true}}}`)
}
