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

func TestListExperimentalFeaturesAggregatesEveryPage(t *testing.T) {
	t.Parallel()

	replies := []string{
		`{"data":[{"name":"feature_a","stage":"beta","displayName":null,"description":null,"announcement":null,"enabled":false,"defaultEnabled":true}],"nextCursor":"opaque /+=="}`,
		`{"data":[],"nextCursor":""}`,
		`{"data":[{"name":"feature_b","stage":"stable","enabled":true,"defaultEnabled":false}],"nextCursor":null}`,
	}
	next := 0
	client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if next >= len(replies) {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "unexpected page"}}
		}
		result := json.RawMessage(replies[next])
		next++
		return jsonrpc.Response{ID: req.ID, Result: result}
	})

	got, err := client.ListExperimentalFeatures(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "feature_a" || got[0].Enabled || !got[0].DefaultEnabled ||
		got[1].Name != "feature_b" || !got[1].Enabled || got[1].DefaultEnabled {
		t.Fatalf("expected both features in server order with independent enablement, got %#v", got)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "experimentalFeature/list", "experimentalFeature/list", "experimentalFeature/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"opaque /+=="}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"cursor":""}`)
}

func TestListExperimentalFeaturesPageKeepsThreadAndCursor(t *testing.T) {
	t.Parallel()

	client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		var params struct {
			ThreadID string  `json:"threadId"`
			Cursor   *string `json:"cursor"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "invalid parameters"}}
		}
		var result string
		switch {
		case params.ThreadID == "":
			result = `{"data":[{"name":"feature_a","stage":"beta","enabled":false,"defaultEnabled":false}]}`
		case params.Cursor == nil:
			result = `{"data":[{"name":"feature_a","stage":"beta","enabled":true,"defaultEnabled":false}],"nextCursor":"opaque /+=="}`
		default:
			result = `{"data":[{"name":"feature_b","stage":"stable","enabled":false,"defaultEnabled":true}],"nextCursor":null}`
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	global, err := client.ListExperimentalFeatures(t.Context())
	if err != nil || len(global) != 1 || global[0].Name != "feature_a" || global[0].Enabled {
		t.Fatalf("global feature with omitted cursor = %#v, %v", global, err)
	}
	limit := uint32(1)
	opts := &types.ExperimentalFeatureListOptions{ThreadID: "loaded-thread", Limit: &limit}
	first, err := client.ListExperimentalFeaturesPage(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Data) != 1 || first.Data[0].Name != "feature_a" || !first.Data[0].Enabled || first.NextCursor == nil || *first.NextCursor != "opaque /+==" || opts.Cursor != nil {
		t.Fatalf("unexpected first scoped page: %#v, opts=%#v", first, opts)
	}
	opts.Cursor = first.NextCursor
	second, err := client.ListExperimentalFeaturesPage(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Data) != 1 || second.Data[0].Name != "feature_b" || second.Data[0].Enabled || second.NextCursor != nil {
		t.Fatalf("unexpected second scoped page: %#v", second)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "experimentalFeature/list", "experimentalFeature/list", "experimentalFeature/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"threadId":"loaded-thread","limit":1}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"threadId":"loaded-thread","limit":1,"cursor":"opaque /+=="}`)
}

func TestListExperimentalFeaturesPageOlderPeer(t *testing.T) {
	t.Parallel()

	// Older peers may ignore or reject threadId. Return their answer as-is,
	// without inferring local state or silently retrying without a thread.
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprintf("reject=%t", reject), func(t *testing.T) {
			t.Parallel()
			client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				if reject {
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "unknown threadId"}}
				}
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"name":"legacy","stage":"stable","enabled":false,"defaultEnabled":true}]}`)}
			})
			opts := &types.ExperimentalFeatureListOptions{ThreadID: "loaded-thread"}
			page, err := client.ListExperimentalFeaturesPage(t.Context(), opts)
			if reject {
				var rpcErr *types.RPCError
				if page != nil || !errors.As(err, &rpcErr) || rpcErr.Code != -32602 {
					t.Fatalf("scoped page = %#v, %v, want provider rejection", page, err)
				}
			} else if err != nil || len(page.Data) != 1 || page.Data[0].Enabled || !page.Data[0].DefaultEnabled || page.NextCursor != nil {
				t.Fatalf("unexpected legacy response: %#v, %v", page, err)
			}
			wire := observedThreadRequests(t, server)
			assertThreadRequestMethods(t, wire, "experimentalFeature/list")
			assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"loaded-thread"}`)
		})
	}
}

func TestListExperimentalFeaturesLegacyTerminalData(t *testing.T) {
	t.Parallel()
	for _, response := range []string{`{}`, `{"data":null,"nextCursor":null}`, `{"data":[]}`} {
		t.Run(response, func(t *testing.T) {
			t.Parallel()
			client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(response)}
			})
			got, err := client.ListExperimentalFeatures(t.Context())
			wantNil := response != `{"data":[]}`
			if err != nil || len(got) != 0 || (got == nil) != wantNil {
				t.Fatalf("inventory = %#v, %v, want empty (nil=%t)", got, err, wantNil)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, server), "experimentalFeature/list")
		})
	}
}

func TestListExperimentalFeaturesRejectsIncompleteFirstPage(t *testing.T) {
	t.Parallel()
	client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"nextCursor":""}`)}
	})
	if got, err := client.ListExperimentalFeatures(t.Context()); got != nil || err == nil || errors.Is(err, ErrExperimentalFeaturePagination) {
		t.Fatalf("inventory = %#v, %v, want missing data error", got, err)
	}
	if page, err := client.ListExperimentalFeaturesPage(t.Context(), nil); page != nil || err == nil {
		t.Fatalf("page = %#v, %v, want missing data error", page, err)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "experimentalFeature/list", "experimentalFeature/list")
	assertThreadConfigJSON(t, wire[1].Params, `{}`)
}

func TestListExperimentalFeaturesDiscardsPartialInventory(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		reply string
	}{
		{"missing data", `{}`},
		{"null data", `{"data":null,"nextCursor":"next"}`},
		{"wrong shape", `{"data":{}}`},
		{"invalid cursor", `{"data":[],"nextCursor":false}`},
		{"null row", `{"data":[null]}`},
		{"missing state", `{"data":[{"name":"feature_b","stage":"beta","defaultEnabled":false}]}`},
		{"null default", `{"data":[{"name":"feature_b","stage":"beta","enabled":false,"defaultEnabled":null}]}`},
		{"RPC error", ""},
		{"cancellation", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			page := 0
			client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				page++
				if page == 1 {
					return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"name":"feature_a","stage":"beta","enabled":false,"defaultEnabled":false}],"nextCursor":"next"}`)}
				}
				switch tc.name {
				case "RPC error":
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "inventory unavailable"}}
				case "cancellation":
					cancel()
					return jsonrpc.Response{}
				default:
					return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(tc.reply)}
				}
			})
			got, err := client.ListExperimentalFeatures(ctx)
			if got != nil || err == nil || errors.Is(err, ErrExperimentalFeaturePagination) {
				t.Fatalf("inventory = %#v, %v, want nil and original error", got, err)
			}
			var rpcErr *types.RPCError
			if tc.name == "RPC error" && (!errors.As(err, &rpcErr) || rpcErr.Code != -32603) {
				t.Fatalf("lost provider error: %v", err)
			}
			if tc.name == "cancellation" && !errors.Is(err, context.Canceled) {
				t.Fatalf("lost cancellation: %v", err)
			}
			wire := observedThreadRequests(t, server)
			assertThreadRequestMethods(t, wire, "experimentalFeature/list", "experimentalFeature/list")
			assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"next"}`)
		})
	}
}

func TestListExperimentalFeaturesStopsOnCursorCycleOrPageLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		want int
		next func(int) int
	}{
		{"three-page cycle", 3, func(page int) int { return page % 2 }},
		{"page limit", 100, func(page int) int { return page }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			page := 0
			client, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				page++
				if page > tc.want {
					return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "too many requests"}}
				}
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(fmt.Sprintf(`{"data":[],"nextCursor":"%d"}`, tc.next(page)))}
			})
			got, err := client.ListExperimentalFeatures(t.Context())
			if got != nil || !errors.Is(err, ErrExperimentalFeaturePagination) {
				t.Fatalf("inventory = %#v, %v, want nil and feature pagination error", got, err)
			}
			if count := len(observedThreadRequests(t, server)); count != tc.want {
				t.Fatalf("requests = %d, want %d", count, tc.want)
			}
		})
	}
}
