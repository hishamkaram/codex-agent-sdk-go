package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListMCPServerStatusPreservesMetadata(t *testing.T) {
	t.Parallel()

	// Independent 0.174.0 status rows. A cached catalog can coexist with null capabilities.
	const payload = `{"data":[
		{"name":"fixture","environmentId":"env-a","pluginId":"fixture@market","httpOrigin":"https://example.invalid",
		"serverInfo":{"name":"fixture","version":"1.0"},"serverCapabilities":{"tools":{"listChanged":true},"extensions":{"fixture-extension":{}}},
		"toolListMeta":{"fixture":"catalog"},"authStatus":"unsupported","runtimeStatus":"connected","tools":{},"toolsError":null,
		"resources":[],"resourceTemplates":[]},
		{"name":"fixture","environmentId":"env-b","pluginId":null,"httpOrigin":null,"serverInfo":null,"serverCapabilities":null,
		"toolListMeta":null,"authStatus":"unsupported","runtimeStatus":"notStarted","tools":{"cached":{"name":"cached","inputSchema":{"type":"object"}}},
		"toolsError":null,"resources":[],"resourceTemplates":[]}
	],"nextCursor":null}`
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(payload)}
	})

	first, err := c.ListMCPServerStatus(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	page, err := c.ListMCPServerStatusPage(t.Context(), &types.MCPServerStatusListOptions{
		Detail: types.MCPServerStatusDetailToolsAndAuthOnly,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []*types.MCPServerStatusListResult{first, page} {
		if len(result.Data) != 2 || result.NextCursor != nil {
			t.Fatal("expected two registrations on one terminal page")
		}
		initialized, cached := result.Data[0], result.Data[1]
		if initialized.HTTPURL != nil || initialized.ToolsError != nil {
			t.Fatal("unexpected endpoint or discovery error from older peer")
		}
		assertThreadConfigJSON(t, initialized.ServerInfo, `{"name":"fixture","version":"1.0"}`)
		assertThreadConfigJSON(t, initialized.ServerCapabilities, `{"tools":{"listChanged":true},"extensions":{"fixture-extension":{}}}`)
		assertThreadConfigJSON(t, initialized.ToolListMeta, `{"fixture":"catalog"}`)
		if cached.Name != initialized.Name || cached.EnvironmentID == nil || *cached.EnvironmentID != "env-b" ||
			cached.PluginID != nil || cached.HTTPOrigin != nil || cached.Tools["cached"] == nil ||
			string(cached.ServerInfo) != "null" || string(cached.ServerCapabilities) != "null" || string(cached.ToolListMeta) != "null" {
			t.Fatal("cached registration lost its identity, catalog or explicit nulls")
		}
		assertThreadConfigJSON(t, initialized, `{"name":"fixture","environmentId":"env-a","pluginId":"fixture@market",
			"httpOrigin":"https://example.invalid","authStatus":"unsupported","runtimeStatus":"connected"}`)
	}

	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "mcpServerStatus/list", "mcpServerStatus/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"detail":"toolsAndAuthOnly"}`)
}

// The full endpoint added in 0.177.0 can include private path and query data.
func TestListMCPServerStatusEndpointDiagnostics(t *testing.T) {
	t.Parallel()

	const endpoint = "https://example.invalid/private?token=query-canary"
	for _, tc := range []struct {
		name    string
		urlJSON string
		invalid bool
	}{
		{"valid", `"` + endpoint + `"`, false},
		{"invalid", `{"url":"` + endpoint + `"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			core := zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), zapcore.Lock(zapcore.AddSync(&logs)), zap.DebugLevel)
			logger := zap.New(core)
			c, _ := setupMockClient(t, types.NewCodexOptions().WithLogger(logger), func(req jsonrpc.Request) jsonrpc.Response {
				result := `{"data":[{"name":"fixture","httpOrigin":"https://example.invalid","httpUrl":` + tc.urlJSON + `,"toolListMeta":{"extra":"meta-canary"}}]}`
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
			})
			page, err := c.ListMCPServerStatus(t.Context())
			if tc.invalid {
				var badType *json.UnmarshalTypeError
				if page != nil || !errors.As(err, &badType) || !strings.Contains(err.Error(), "httpUrl") {
					t.Fatal("expected a contextual JSON type error and no partial page")
				}
			} else if err != nil || page == nil || len(page.Data) != 1 {
				t.Fatal("valid status did not decode")
			} else if row := page.Data[0]; row.HTTPURL == nil || *row.HTTPURL != endpoint ||
				row.HTTPOrigin == nil || *row.HTTPOrigin != "https://example.invalid" || string(row.ToolListMeta) != `{"extra":"meta-canary"}` {
				t.Fatal("full endpoint, separate origin or opaque metadata missing")
			}
			logger.Info("inventory", zap.Any("page", page), zap.Error(err))
			if closeErr := c.Close(t.Context()); closeErr != nil {
				t.Fatal(closeErr)
			}
			diagnostics := logs.String() + fmt.Sprintf("%+v %#v %v", page, page, err)
			if !strings.Contains(logs.String(), "inventory") || strings.Contains(diagnostics, "query-canary") || strings.Contains(diagnostics, "meta-canary") {
				t.Fatal("inventory diagnostics missing or unsafe")
			}
		})
	}
}
