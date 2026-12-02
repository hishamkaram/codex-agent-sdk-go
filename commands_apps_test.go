package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListAppsPreservesProviderRowsAcrossPages(t *testing.T) {
	t.Parallel()
	const first = `{"data":[{"id":"a","name":"First","isEnabled":true,"isAccessible":false,"distributionChannel":"fixture","appMetadata":{"version":"1.0","review":{"status":"provider/unknown"},"screenshots":[{"userPrompt":"fixture"}]},"future":{"flag":true}}],"nextCursor":"opaque /+=="}`
	const second = `{"data":[{"id":"b","name":"Second","isEnabled":false,"enabled":true,"isAccessible":true}],"nextCursor":null}`
	n := 0
	client, server := setupMockClient(t, types.NewCodexOptions().WithExperimentalAPI(true), func(req jsonrpc.Request) jsonrpc.Response {
		n++
		switch n {
		case 1:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(first)}
		case 2:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(second)}
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "unexpected request"}}
		}
	})
	apps, err := client.ListApps(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) > 0 && !apps[0].Enabled {
		t.Error("canonical isEnabled was lost")
	}
	if len(apps) != 2 || apps[0].ID != "a" || apps[1].ID != "b" {
		t.Fatalf("unexpected app inventory: %#v", apps)
	}
	if apps[1].Enabled {
		t.Error("legacy enabled overrides canonical false")
	}
	if apps[0].IsAccessible == nil || *apps[0].IsAccessible ||
		apps[1].IsAccessible == nil || !*apps[1].IsAccessible {
		t.Fatal("enabled and accessible must remain independent")
	}
	info := apps[0].AppMetadata
	if apps[0].DistributionChannel == nil || *apps[0].DistributionChannel != "fixture" ||
		info == nil || info.Version == nil || *info.Version != "1.0" ||
		info.Review == nil || info.Review.Status != "provider/unknown" ||
		len(info.Screenshots) != 1 || info.Screenshots[0].UserPrompt != "fixture" {
		t.Fatalf("canonical app metadata was lost: %#v", apps[0])
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(apps[0].Raw, &raw); err != nil ||
		string(raw["future"]) != `{"flag":true}` {
		t.Fatalf("app raw snapshot = %s, error = %v", apps[0].Raw, err)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "app/list", "app/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"opaque /+=="}`)
}

func TestListAppsPageKeepsCursorAndOptions(t *testing.T) {
	t.Parallel()
	replies := []string{
		`{"data":[{"id":"a","enabled":true}],"nextCursor":"opaque /+=="}`,
		`{"data":[{"id":"b","enabled":true,"isEnabled":null}],"nextCursor":""}`,
		`{"data":[]}`,
	}
	n := 0
	client, server := setupMockClient(t, types.NewCodexOptions().WithExperimentalAPI(true), func(req jsonrpc.Request) jsonrpc.Response {
		if n >= len(replies) {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "unexpected page"}}
		}
		response := jsonrpc.Response{ID: req.ID, Result: json.RawMessage(replies[n])}
		n++
		return response
	})

	first, err := client.ListAppsPage(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Data) != 1 || !first.Data[0].Enabled || first.Data[0].IsAccessible != nil ||
		first.NextCursor == nil || *first.NextCursor != "opaque /+==" {
		t.Fatalf("unexpected first page: %#v", first)
	}

	limit := uint32(1)
	refetch := false
	options := &types.AppListOptions{Cursor: first.NextCursor, Limit: &limit, ThreadID: "fixture-thread", ForceRefetch: &refetch}
	second, err := client.ListAppsPage(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Data) != 1 || !second.Data[0].Enabled || second.NextCursor == nil || *second.NextCursor != "" {
		t.Fatalf("unexpected second page: %#v", second)
	}

	options.Cursor = second.NextCursor
	refetch = true
	last, err := client.ListAppsPage(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	if last.Data == nil || len(last.Data) != 0 || last.NextCursor != nil {
		t.Fatalf("unexpected terminal page: %#v", last)
	}

	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "app/list", "app/list", "app/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"opaque /+==","limit":1,"threadId":"fixture-thread","forceRefetch":false}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"cursor":"","limit":1,"threadId":"fixture-thread","forceRefetch":true}`)
}

func TestListAppsDataShape(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, response string
		legacyTerminal bool
	}{
		{name: "missing data", response: `{}`, legacyTerminal: true},
		{name: "null data", response: `{"data":null,"nextCursor":null}`, legacyTerminal: true},
		{name: "missing data with cursor", response: `{"nextCursor":""}`},
		{name: "wrong data type", response: `{"data":{},"nextCursor":null}`},
		{name: "null row", response: `{"data":[null]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, server := setupMockClient(t, types.NewCodexOptions().WithExperimentalAPI(true), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(tc.response)}
			})
			apps, err := client.ListApps(t.Context())
			if apps != nil || (err == nil) != tc.legacyTerminal {
				t.Fatalf("ListApps = %#v, %v", apps, err)
			}
			if page, err := client.ListAppsPage(t.Context(), nil); page != nil || err == nil {
				t.Fatalf("ListAppsPage = %#v, %v, want malformed page error", page, err)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, server), "app/list", "app/list")
		})
	}
}

func TestListAppsReturnsNoPartialInventory(t *testing.T) {
	t.Parallel()
	for _, reason := range []string{"RPC error", "malformed page", "canceled"} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			n := 0
			client, server := setupMockClient(t, types.NewCodexOptions().WithExperimentalAPI(true), func(req jsonrpc.Request) jsonrpc.Response {
				n++
				if n == 1 {
					return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"id":"first"}],"nextCursor":"page-two"}`)}
				}
				switch reason {
				case "RPC error":
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "fixture upstream 403"}}
				case "malformed page":
					return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":null}`)}
				default:
					cancel()
					return jsonrpc.Response{}
				}
			})
			apps, err := client.ListApps(ctx)
			if apps != nil || err == nil {
				t.Fatalf("ListApps = %#v, %v, want nil inventory and failure", apps, err)
			}
			switch reason {
			case "RPC error":
				var rpcErr *types.RPCError
				if !errors.As(err, &rpcErr) || rpcErr.Code != -32603 {
					t.Fatalf("lost provider error identity: %v", err)
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("lost cancellation: %v", err)
				}
			}
			wire := observedThreadRequests(t, server)
			assertThreadRequestMethods(t, wire, "app/list", "app/list")
			assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"page-two"}`)
		})
	}
}

func TestListAppsBoundsPagination(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		pages  int
		cursor func(int) int
	}{
		{name: "cycle", pages: 3, cursor: func(page int) int { return page % 2 }},
		{name: "page bound", pages: 100, cursor: func(page int) int { return page }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			n := 0
			client, server := setupMockClient(t, types.NewCodexOptions().WithExperimentalAPI(true), func(req jsonrpc.Request) jsonrpc.Response {
				n++
				if n > tc.pages {
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "unexpected page"}}
				}
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(fmt.Sprintf(`{"data":[],"nextCursor":"cursor-%d"}`, tc.cursor(n)))}
			})
			apps, err := client.ListApps(t.Context())
			if apps != nil || !errors.Is(err, ErrAppPagination) {
				t.Fatalf("ListApps = %#v, %v, want nil inventory and pagination error", apps, err)
			}
			if count := len(observedThreadRequests(t, server)); count != tc.pages {
				t.Fatalf("request count = %d, want %d", count, tc.pages)
			}
		})
	}
}
