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

func TestListMCPServerStatusConnectorPages(t *testing.T) {
	t.Parallel()

	// The first page models a peer that silently ignores connectorId. A peer
	// applying the filter natively can still return an empty selected server.
	const first = `{"data":[{"name":"shared","environmentId":"env-a","tools":{
		"search":{"name":"search","_meta":{"connector_id":"finder"},"inputSchema":{"type":"object"}},
		"open":{"name":"open","_meta":{"connector_id":"mail","connectorId":"finder"}},
		"send":{"_meta":{"connector_id":"mail"}},
		"case":{"_meta":{"connectorID":"finder"}},
		"wrongCase":{"_meta":{"connector_id":"Finder"}},
		"absent":{"name":"absent"}
	},"serverCapabilities":{"tools":{}}}],"nextCursor":"opaque /+=="}`
	const second = `{"data":[{"name":"shared","environmentId":"env-b","authStatus":"unsupported",
		"runtimeStatus":"failed","tools":{},"toolsError":"discovery failed"}],"nextCursor":null}`
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		var params struct {
			Cursor *string `json:"cursor"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "invalid params"}}
		}
		if params.Cursor == nil {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(first)}
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(second)}
	})

	var opts types.MCPServerStatusListOptions
	if err := json.Unmarshal([]byte(`{"connectorId":"finder","limit":1}`), &opts); err != nil {
		t.Fatal(err)
	}
	page, err := c.ListMCPServerStatusPage(t.Context(), &opts)
	if err != nil || len(page.Data) != 1 || page.NextCursor == nil || *page.NextCursor != "opaque /+==" {
		t.Fatalf("unexpected first page or cursor: %v", err)
	}
	opts.Cursor = page.NextCursor
	next, err := c.ListMCPServerStatusPage(t.Context(), &opts)
	if err != nil || len(next.Data) != 1 || next.NextCursor != nil {
		t.Fatalf("unexpected terminal page: %v", err)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "mcpServerStatus/list", "mcpServerStatus/list")
	assertThreadConfigJSON(t, wire[0].Params, `{"connectorId":"finder","limit":1}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"connectorId":"finder","limit":1,"cursor":"opaque /+=="}`)
	row := page.Data[0]
	if len(row.Tools) != 2 || row.Tools["open"] == nil || row.Tools["search"] == nil || row.EnvironmentID == nil || *row.EnvironmentID != "env-a" {
		t.Fatal("first registration did not retain exactly the matching tools")
	}
	assertThreadConfigJSON(t, row.Tools["search"], `{"name":"search","_meta":{"connector_id":"finder"},"inputSchema":{"type":"object"}}`)
	assertThreadConfigJSON(t, row.ServerCapabilities, `{"tools":{}}`)
	empty := next.Data[0]
	if empty.Name != "shared" || empty.EnvironmentID == nil || *empty.EnvironmentID != "env-b" ||
		empty.Tools == nil || len(empty.Tools) != 0 || empty.AuthStatus != "unsupported" ||
		empty.RuntimeStatus == nil || *empty.RuntimeStatus != types.MCPServerRuntimeStatusFailed ||
		empty.ToolsError == nil || *empty.ToolsError != "discovery failed" {
		t.Fatal("empty registration lost its identity or discovery status")
	}
}

func TestListMCPServerStatusConnectorScope(t *testing.T) {
	t.Parallel()

	const reply = `{"data":[{"name":"shared","environmentId":"env-b","tools":{
		"empty":{"_meta":{"connector_id":""}},
		"spaced":{"_meta":{"connector_id":false,"connectorId":" x "}},
		"null":{"_meta":{"connectorId":null}},
		"invalid":{"_meta":false},
		"wrongKey":{"_META":{"connector_id":""}}
	}}]}`
	empty, spaced, missing := "", " x ", "missing"
	for _, tc := range []struct {
		name      string
		id        *string
		wantTools int
		only      string
		wantJSON  string
	}{
		{"omitted", nil, 5, "", `{"threadId":"T","serverName":"shared","environmentId":"env-b","detail":"toolsAndAuthOnly"}`},
		{"empty", &empty, 1, "empty", `{"threadId":"T","serverName":"shared","environmentId":"env-b","detail":"toolsAndAuthOnly","connectorId":""}`},
		{"spaced", &spaced, 1, "spaced", `{"threadId":"T","serverName":"shared","environmentId":"env-b","detail":"toolsAndAuthOnly","connectorId":" x "}`},
		{"no match", &missing, 0, "", `{"threadId":"T","serverName":"shared","environmentId":"env-b","detail":"toolsAndAuthOnly","connectorId":"missing"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(reply)}
			})
			page, err := c.ListMCPServerStatusPage(t.Context(), &types.MCPServerStatusListOptions{
				ThreadID: "T", ServerName: "shared", EnvironmentID: "env-b", Detail: types.MCPServerStatusDetailToolsAndAuthOnly, ConnectorID: tc.id,
			})
			if err != nil || len(page.Data) != 1 {
				t.Fatalf("expected one selected server: %v", err)
			}
			tools := page.Data[0].Tools
			if tools == nil || len(tools) != tc.wantTools || (tc.only != "" && tools[tc.only] == nil) {
				t.Fatalf("expected %d matching tools, got %d", tc.wantTools, len(tools))
			}
			wire := observedThreadRequests(t, server)
			assertThreadRequestMethods(t, wire, "mcpServerStatus/list")
			assertThreadConfigJSON(t, wire[0].Params, tc.wantJSON)
		})
	}
}

func TestListMCPServerStatusConnectorRejection(t *testing.T) {
	t.Parallel()

	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "unknown connectorId"}}
	})
	id := "finder"
	page, err := c.ListMCPServerStatusPage(t.Context(), &types.MCPServerStatusListOptions{ConnectorID: &id})
	var rpcErr *types.RPCError
	if page != nil || !errors.As(err, &rpcErr) || rpcErr.Code != -32602 {
		t.Fatal("expected the peer's invalid-params error without a page")
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "mcpServerStatus/list")
	assertThreadConfigJSON(t, wire[0].Params, `{"connectorId":"finder"}`)
}
