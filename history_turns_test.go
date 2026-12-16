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

func TestListThreadTurnsPage(t *testing.T) {
	t.Parallel()
	const live = `{"id":"new","rootTurnId":"origin","clientTurnId":"opaque","status":"inProgress","itemsView":"notLoaded","items":[]}`
	const recent = `{"data":[` + live + `],"nextCursor":" /+== ","backwardsCursor":"from-new"}`
	const item = `{"id":"m","type":"mcpToolCall","server":"fixture","tool":"read","status":"failed","arguments":null,"error":{"message":"shortened\n... MCP error truncated for persistence ...\nmessage"}}`
	const summary = `{"id":"old","status":"failed","itemsView":"summary","error":{"message":"shortened…"},"metadata":{"data":[{"future":true}],"nextCursor":"opaque"},"items":[` + item + `]}`
	replies := []string{
		recent,
		`{"data":[{"id":"old","status":"failed","itemsView":"notLoaded","items":[]}],"nextCursor":null,"backwardsCursor":"reverse /+"}`,
		`{"data":[` + summary + `],"nextCursor":"forward","backwardsCursor":""}`,
		`{"data":[{"id":"new","status":"completed","itemsView":"full","items":[{"id":"a","type":"agentMessage","text":"ok"}]}],"nextCursor":null,"backwardsCursor":null}`,
		`{"data":[{"id":"legacy","status":"completed","items":[]},{"id":"no-view","status":"completed","items":[],"itemsView":null}]}`,
	}
	i := 0
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if i >= len(replies) {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected request"}}
		}
		i++
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(replies[i-1])}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	read := func(opts *types.ThreadTurnsListOptions, n int) *types.ThreadTurnsPage {
		t.Helper()
		page, err := client.ListThreadTurnsPage(ctx, "saved-thread", opts)
		if err != nil || page == nil || len(page.Turns) != n {
			t.Fatalf("page = %+v, err = %v, want %d turns", page, err, n)
		}
		return page
	}

	one := uint32(1)
	opts := types.ThreadTurnsListOptions{Limit: &one, SortDirection: types.SortDirectionDesc, ItemsView: types.TurnItemsViewNotLoaded}
	first := read(&opts, 1)
	if first.NextCursor == nil || *first.NextCursor != " /+== " || first.BackwardsCursor == nil || *first.BackwardsCursor != "from-new" || string(first.Raw) != recent {
		t.Fatalf("first page = %+v", first)
	}
	if got := first.Turns[0]; got.ID != "new" || got.RootTurnID != "origin" || got.ClientTurnID != "opaque" || got.Status != "inProgress" || got.ItemsView != "notLoaded" || len(got.Items) != 0 || string(got.Raw) != live {
		t.Errorf("live turn = %+v", got)
	}
	opts.Cursor = first.NextCursor
	second := read(&opts, 1)
	if second.Turns[0].ID != "old" || second.NextCursor != nil || second.BackwardsCursor == nil || *second.BackwardsCursor != "reverse /+" || *opts.Cursor != " /+== " || one != 1 {
		t.Fatalf("second page = %+v", second)
	}
	// Reversing direction repeats the anchor. The peer can return more detail.
	opts.Cursor, opts.SortDirection, opts.ItemsView = second.BackwardsCursor, types.SortDirectionAsc, types.TurnItemsViewSummary
	back := read(&opts, 1)
	if back.BackwardsCursor == nil || *back.BackwardsCursor != "" || back.NextCursor == nil || *back.NextCursor != "forward" {
		t.Fatalf("backwards cursors = %+v", back)
	}
	got := &back.Turns[0]
	if got.ID != "old" || got.ItemsView != "summary" || got.Status != "failed" || got.Error != "shortened…" || len(got.Items) != 1 {
		t.Errorf("projected summary = %+v", got)
	}
	clear(back.Raw)
	if string(got.Raw) != summary {
		t.Fatal("summary metadata lost or aliases page bytes")
	}
	clear(got.Raw)
	if len(got.Items) != 1 || string(got.Items[0].Raw) != item || string(first.Raw) != recent {
		t.Fatal("raw items or previous page changed")
	}

	opts.Cursor, opts.ItemsView = back.BackwardsCursor, types.TurnItemsViewFull
	full := read(&opts, 1)
	if full.NextCursor != nil || full.BackwardsCursor != nil || full.Turns[0].ItemsView != "full" || len(full.Turns[0].Items) != 1 {
		t.Errorf("full page = %+v", full)
	}
	legacy := read(nil, 2)
	if legacy.Turns[0].ItemsView != "" || legacy.Turns[1].ItemsView != "" {
		t.Fatalf("inferred legacy view = %+v", legacy)
	}
	requests := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, requests, "thread/turns/list", "thread/turns/list", "thread/turns/list", "thread/turns/list", "thread/turns/list")
	assertThreadConfigJSON(t, requests[0].Params, `{"threadId":"saved-thread","limit":1,"sortDirection":"desc","itemsView":"notLoaded"}`)
	assertThreadConfigJSON(t, requests[1].Params, `{"threadId":"saved-thread","limit":1,"sortDirection":"desc","itemsView":"notLoaded","cursor":" /+== "}`)
	assertThreadConfigJSON(t, requests[2].Params, `{"threadId":"saved-thread","limit":1,"sortDirection":"asc","itemsView":"summary","cursor":"reverse /+"}`)
	assertThreadConfigJSON(t, requests[3].Params, `{"threadId":"saved-thread","limit":1,"sortDirection":"asc","itemsView":"full","cursor":""}`)
	assertThreadConfigJSON(t, requests[4].Params, `{"threadId":"saved-thread"}`)
}

func TestListThreadTurnsPageMalformed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, raw string }{
		{"missing data", `{}`},
		{"null data", `{"data":null}`},
		{"cursor", `{"data":[],"backwardsCursor":2}`},
		{"null row", `{"data":[null]}`},
		{"blank id", `{"data":[{"id":"  ","status":"completed","items":[]}]}`},
		{"missing status", `{"data":[{"id":"one","items":[]}]}`},
		{"missing items", `{"data":[{"id":"one","status":"completed"}]}`},
		{"null items", `{"data":[{"id":"one","status":"completed","items":null}]}`},
		{"missing item ID", `{"data":[{"id":"one","status":"completed","items":[{"type":"userMessage"}]}]}`},
		{"null item", `{"data":[{"id":"one","status":"completed","items":[null]}]}`},
		{"bad item", `{"data":[{"id":"one","status":"completed","items":[{"type":2,"private":"do-not-echo"}]}]}`},
		{"over limit", `{"data":[{"id":"one","status":"completed","items":[]},{"id":"two","status":"completed","items":[]}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(tc.raw)}
			})
			one := uint32(1)
			page, err := client.ListThreadTurnsPage(t.Context(), "T", &types.ThreadTurnsListOptions{Limit: &one})
			var history *types.ThreadHistoryError
			if page != nil || !errors.As(err, &history) || history.ThreadID != "T" || history.Code != types.ThreadHistoryMalformed || strings.Contains(err.Error(), "do-not-echo") {
				t.Fatalf("page=%t error type=%T; want redacted malformed history", page != nil, err)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/turns/list")
		})
	}
}

func TestListThreadTurnsPageFailures(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                 string
		code                 int
		message, historyCode string
	}{
		{"method absent", -32601, "Method not found", types.ThreadHistoryFeatureUnavailable},
		{"older decoder", -32600, "Invalid request: unknown variant `thread/turns/list`, expected `thread/read`", types.ThreadHistoryFeatureUnavailable},
		{"ephemeral", -32600, "ephemeral threads do not support thread/turns/list", types.ThreadHistoryUnsupportedPaging},
		{"thread absent", -32600, "thread not found", types.ThreadHistoryNotFound},
		{"invalid input", -32600, "Invalid request: unknown variant `brief`, expected `summary`", ""},
		{"provider error", -32000, "provider error", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: tc.code, Message: tc.message, Data: json.RawMessage(`{"detail":7}`)}}
			})
			page, err := client.ListThreadTurnsPage(t.Context(), "T", nil)
			var rpc *types.RPCError
			var history *types.ThreadHistoryError
			if page != nil || !errors.As(err, &rpc) || rpc.Code != tc.code || rpc.Message != tc.message || string(rpc.Data) != `{"detail":7}` {
				t.Fatalf("lost provider error: %v", err)
			}
			if errors.As(err, &history) != (tc.historyCode != "") || history != nil && (history.Code != tc.historyCode || history.ThreadID != "T") {
				t.Fatalf("classification = %#v, want %q", history, tc.historyCode)
			}
			assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/turns/list")
		})
	}
}

func TestListThreadTurnsPageValidatesBeforeDispatch(t *testing.T) {
	t.Parallel()
	offline, err := NewClient(t.Context(), types.NewCodexOptions())
	if err != nil {
		t.Fatal(err)
	}
	if _, callErr := offline.ListThreadTurnsPage(t.Context(), "T", nil); !errors.Is(callErr, types.ErrClientNotConnected) {
		t.Errorf("disconnected: %v", callErr)
	}
	if closeErr := offline.Close(t.Context()); closeErr != nil {
		t.Fatal(closeErr)
	}
	if _, callErr := offline.ListThreadTurnsPage(t.Context(), "T", nil); !errors.Is(callErr, types.ErrClientClosed) {
		t.Errorf("closed: %v", callErr)
	}

	client, peer := setupMockClient(t, types.NewCodexOptions(), nil)
	invalid := "\xff"
	for _, tc := range []struct {
		id   string
		opts *types.ThreadTurnsListOptions
		code string
	}{
		{"  ", nil, types.ThreadHistoryInvalidThreadID},
		{invalid, nil, types.ThreadHistoryInvalidThreadID},
		{"T", &types.ThreadTurnsListOptions{Cursor: &invalid}, types.ThreadHistoryUnsupportedPaging},
		{"T", &types.ThreadTurnsListOptions{SortDirection: "reverse"}, types.ThreadHistoryUnsupportedPaging},
		{"T", &types.ThreadTurnsListOptions{ItemsView: "brief"}, types.ThreadHistoryUnsupportedPaging},
	} {
		_, callErr := client.ListThreadTurnsPage(t.Context(), tc.id, tc.opts)
		var history *types.ThreadHistoryError
		if !errors.As(callErr, &history) || history.Code != tc.code {
			t.Fatalf("invalid options: got %v, want %q", callErr, tc.code)
		}
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer))
}

func TestListThreadTurnsPageCancellation(t *testing.T) {
	t.Parallel()
	seen := make(chan struct{}, 1)
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(jsonrpc.Request) jsonrpc.Response {
		seen <- struct{}{}
		return jsonrpc.Response{}
	})
	watchdog, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	ctx, cancel := context.WithCancel(watchdog)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.ListThreadTurnsPage(ctx, "T", nil)
		done <- err
	}()
	awaitExecutionTest(t, watchdog, seen)
	cancel()
	if err := awaitExecutionTest(t, watchdog, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read: %v", err)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/turns/list")
}

func TestListThreadTurnsPageUsesReportedProjection(t *testing.T) {
	t.Parallel()
	const row = `{"id":"one","itemsView":"summary","items":[],"status":"failed","error":{"message":"shortened…"}}`
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/read" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"T","turns":[` + row + `]}}`)}
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[` + row + `]}`)}
	})
	zero := uint32(0)
	page, err := client.ListThreadTurnsPage(t.Context(), "T", &types.ThreadTurnsListOptions{Limit: &zero, ItemsView: types.TurnItemsViewFull})
	if err != nil || len(page.Turns) != 1 {
		t.Fatalf("page=%v err=%v", page, err)
	}
	read, err := client.ReadThread(t.Context(), "T", &types.ThreadReadOptions{IncludeTurns: true})
	if err != nil || len(read.Thread.Turns) != 1 {
		t.Fatalf("read=%v err=%v", read, err)
	}
	for _, turn := range []*types.ThreadHistoryTurn{&page.Turns[0], &read.Thread.Turns[0]} {
		if turn.ItemsView != "summary" || turn.Error != "shortened…" || string(turn.Raw) != row {
			t.Fatalf("turn=%+v", turn)
		}
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/turns/list", "thread/read")
	assertThreadConfigJSON(t, wire[0].Params, `{"threadId":"T","itemsView":"full","limit":0}`)
}
