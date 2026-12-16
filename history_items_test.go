package codex

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListThreadItemsPage(t *testing.T) {
	t.Parallel()
	const item = `{"type":"futureTool","id":"B","output":null,"detail":{"opaque":true}}`
	const entry = `{"turnId":"U","item":` + item + `,"startedAtMs":1700000000123,"completedAtMs":null,"outputDeferred":true}`
	const firstReply = `{"data":[` + entry + `],"nextCursor":" /+== ","backwardsCursor":"back"}`
	const last = `{"turnId":"U","item":{"type":"agentMessage","id":"C","text":"fixture"},"startedAtMs":0,"completedAtMs":1700000000456}`
	replies := []string{
		firstReply,
		`{"data":[` + last + `],"nextCursor":null,"backwardsCursor":"rev+ /"}`,
		`{"data":[` + last + `],"nextCursor":"older","backwardsCursor":"newer"}`,
		`{"data":[` + entry + `],"nextCursor":null,"backwardsCursor":null}`,
		`{"data":[` + last + `,{"turnId":"other","item":{"type":"plan","id":"D","text":"ok"}}]}`,
	}
	index := 0
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if index >= len(replies) {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected method"}}
		}
		index++
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(replies[index-1])}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	read := func(opts *types.ThreadItemsListOptions, n int) *types.ThreadItemsPage {
		t.Helper()
		page, err := client.ListThreadItemsPage(ctx, "T", opts)
		if err != nil || page == nil || len(page.Items) != n {
			t.Fatalf("page=%v err=%v, want %d items", page, err, n)
		}
		return page
	}
	turn, anchor, one := "U", " A/+ ", uint32(1)
	opts := types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &anchor, Limit: &one, SortDirection: types.SortDirectionAsc}
	first := read(&opts, 1)
	if first.NextCursor == nil || *first.NextCursor != " /+== " || first.BackwardsCursor == nil || *first.BackwardsCursor != "back" || string(first.Raw) != firstReply {
		t.Fatalf("first page=%+v", first)
	}
	got := &first.Items[0]
	if got.TurnID != "U" || got.Item.ID != "B" || got.Item.Type != "futureTool" || got.StartedAtMS == nil || *got.StartedAtMS != 1700000000123 || got.CompletedAtMS != nil {
		t.Fatalf("first item=%+v", got)
	}
	if opts.Cursor != nil || opts.AnchorItemID != &anchor || anchor != " A/+ " || turn != "U" || one != 1 {
		t.Fatal("caller options changed")
	}
	opts.AnchorItemID, opts.Cursor = nil, first.NextCursor
	second := read(&opts, 1)
	if second.NextCursor != nil || second.BackwardsCursor == nil || *second.BackwardsCursor != "rev+ /" || *first.NextCursor != " /+== " {
		t.Fatalf("second cursors=%+v", second)
	}
	if next := second.Items[0]; next.Item.ID != "C" || next.StartedAtMS == nil || *next.StartedAtMS != 0 || next.CompletedAtMS == nil || *next.CompletedAtMS != 1700000000456 {
		t.Fatalf("next item=%+v", next)
	}
	opts.Cursor, opts.SortDirection = second.BackwardsCursor, types.SortDirectionDesc
	reverse := read(&opts, 1)
	if reverse.Items[0].Item.ID != "C" || reverse.NextCursor == nil || *reverse.NextCursor != "older" {
		t.Fatalf("reverse anchor=%+v", reverse)
	}
	opts.Cursor = reverse.NextCursor
	back := read(&opts, 1)
	if back.Items[0].Item.ID != "B" || back.NextCursor != nil || back.BackwardsCursor != nil {
		t.Fatalf("reverse=%+v", back)
	}
	all := read(nil, 2)
	if all.Items[0].TurnID != "U" || all.Items[1].TurnID != "other" || all.Items[1].Item.ID != "D" || all.Items[1].StartedAtMS != nil || all.Items[1].CompletedAtMS != nil {
		t.Fatalf("thread-wide page=%+v", all)
	}

	clear(first.Raw)
	if string(got.Raw) != entry {
		t.Fatal("raw entry lost or aliases page bytes")
	}
	clear(got.Raw)
	if string(got.Item.Raw) != item || string(back.Items[0].Raw) != entry {
		t.Fatal("item bytes lost or aliased")
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/items/list", "thread/items/list", "thread/items/list", "thread/items/list", "thread/items/list")
	assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"T","turnId":"U","limit":1,"sortDirection":"asc","cursor":{"type":"item","itemId":" A/+ "}}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"threadId":"T","turnId":"U","limit":1,"sortDirection":"asc","cursor":" /+== "}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"threadId":"T","turnId":"U","limit":1,"sortDirection":"desc","cursor":"rev+ /"}`)
	assertThreadConfigJSON(t, wire[3].Params, `{"threadId":"T","turnId":"U","limit":1,"sortDirection":"desc","cursor":"older"}`)
	assertThreadConfigJSON(t, wire[4].Params, `{"threadId":"T"}`)
}

func TestListThreadItemsPageMalformed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, raw string }{
		{"missing data", `{}`},
		{"null data", `{"data":null}`},
		{"invalid cursor", `{"data":[],"nextCursor":{"type":"item","itemId":"A"}}`},
		{"missing turn", `{"data":[{"item":{"type":"future","id":"B"}}]}`},
		{"out of scope", `{"data":[{"turnId":"other","item":{"type":"future","id":"B"}}]}`},
		{"anchor repeated", `{"data":[{"turnId":"U","item":{"type":"future","id":"A"}}]}`},
		{"missing item", `{"data":[{"turnId":"U"}]}`},
		{"missing ID", `{"data":[{"turnId":"U","item":{"type":"future"}}]}`},
		{"bad type", `{"data":[{"turnId":"U","item":{"id":"B","type":2,"extra":"do-not-echo"}}]}`},
		{"fractional milliseconds", `{"data":[{"turnId":"U","item":{"type":"future","id":"B"},"startedAtMs":1.5}]}`},
		{"above limit", `{"data":[{"turnId":"U","item":{"type":"future","id":"B"}},{"turnId":"U","item":{"type":"future","id":"C"}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(tc.raw)}
			})
			turn, anchor, one := "U", "A", uint32(1)
			page, err := client.ListThreadItemsPage(t.Context(), "T", &types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &anchor, Limit: &one})
			var history *types.ThreadHistoryError
			if page != nil || !errors.As(err, &history) || history.Code != types.ThreadHistoryMalformed || history.ThreadID != "T" || strings.Contains(err.Error(), "do-not-echo") {
				t.Fatalf("page=%t err=%T, want redacted malformed history", page != nil, err)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/items/list")
		})
	}
}

func TestListThreadItemsPageValidation(t *testing.T) {
	t.Parallel()
	client, peer := setupMockClient(t, types.NewCodexOptions(), nil)
	blank, bad, opaque, turn, anchor := "  ", "\xff", "", "U", "A"
	for _, tc := range []struct {
		id   string
		opts types.ThreadItemsListOptions
		code string
	}{
		{blank, types.ThreadItemsListOptions{}, types.ThreadHistoryInvalidThreadID},
		{bad, types.ThreadItemsListOptions{}, types.ThreadHistoryInvalidThreadID},
		{"T", types.ThreadItemsListOptions{TurnID: &blank}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{TurnID: &bad}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{Cursor: &bad}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{SortDirection: "other"}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{AnchorItemID: &anchor}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &anchor, Cursor: &opaque}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &blank}, types.ThreadHistoryUnsupportedPaging},
		{"T", types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &bad}, types.ThreadHistoryUnsupportedPaging},
	} {
		page, err := client.ListThreadItemsPage(t.Context(), tc.id, &tc.opts)
		var history *types.ThreadHistoryError
		if page != nil || !errors.As(err, &history) || history.Code != tc.code || history.ThreadID != tc.id {
			t.Fatalf("invalid options returned %v, %v", page, err)
		}
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer))
}

func TestListThreadItemsPageProviderErrors(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                 string
		code                 int
		message, historyCode string
	}{
		{"unsupported", -32601, "thread/items/list is not supported yet", types.ThreadHistoryFeatureUnavailable},
		{"older peer", -32600, "Invalid request: unknown variant `thread/items/list`, expected `thread/read`", types.ThreadHistoryFeatureUnavailable},
		{"missing thread", -32600, "thread not found", types.ThreadHistoryNotFound},
		{"missing rollout", -32600, "no rollout found for thread id T", types.ThreadHistoryNotFound},
		{"invalid anchor", -32602, "cursor.itemId does not identify an item in the requested history scope", ""},
		{"provider failure", -32000, "upstream unavailable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: tc.code, Message: tc.message, Data: json.RawMessage(`{"detail":7}`)}}
			})
			turn, anchor := "U", "A"
			page, err := client.ListThreadItemsPage(t.Context(), "T", &types.ThreadItemsListOptions{TurnID: &turn, AnchorItemID: &anchor})
			var rpc *types.RPCError
			var history *types.ThreadHistoryError
			if page != nil || !errors.As(err, &rpc) || rpc.Code != tc.code || rpc.Message != tc.message || string(rpc.Data) != `{"detail":7}` {
				t.Fatalf("lost provider error: %v", err)
			}
			if errors.As(err, &history) != (tc.historyCode != "") || history != nil && (history.Code != tc.historyCode || history.ThreadID != "T") {
				t.Fatalf("classification=%#v, want %q", history, tc.historyCode)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/items/list")
		})
	}
}

func TestListThreadItemsPageConnectionAndCancellation(t *testing.T) {
	t.Parallel()
	offline, err := NewClient(t.Context(), types.NewCodexOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, callErr := offline.ListThreadItemsPage(t.Context(), "T", nil); !errors.Is(callErr, types.ErrClientNotConnected) {
		t.Errorf("before connect: %v", callErr)
	}
	if closeErr := offline.Close(t.Context()); closeErr != nil {
		t.Fatal(closeErr)
	}
	if _, callErr := offline.ListThreadItemsPage(t.Context(), "T", nil); !errors.Is(callErr, types.ErrClientClosed) {
		t.Errorf("after close: %v", callErr)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(jsonrpc.Request) jsonrpc.Response {
		cancel()
		return jsonrpc.Response{}
	})
	if page, callErr := client.ListThreadItemsPage(ctx, "T", nil); page != nil || !errors.Is(callErr, context.Canceled) {
		t.Errorf("canceled page=%v err=%v", page, callErr)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/items/list")
}

func TestListThreadItemsPagePreservesEmptyCursor(t *testing.T) {
	t.Parallel()
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"turnId":"U","item":{"id":"x","type":"future"}}],"nextCursor":"","backwardsCursor":null}`)}
	})
	empty, zero := "", uint32(0)
	page, err := client.ListThreadItemsPage(t.Context(), "T", &types.ThreadItemsListOptions{Cursor: &empty, Limit: &zero})
	if err != nil || page.NextCursor == nil || *page.NextCursor != "" || page.BackwardsCursor != nil {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/items/list")
	assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"T","cursor":"","limit":0}`)
}
