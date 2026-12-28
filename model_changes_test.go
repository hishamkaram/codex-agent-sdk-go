package codex

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const modelListChangedFrame = `{"jsonrpc":"2.0","method":"model/list/changed","params":{"modelProvider":"company"}}`

func TestModelListChangeStaysOutsideThreadStreams(t *testing.T) {
	t.Parallel()
	obs := &clientRecordingObserver{}
	c, peer := setupMockClient(t, types.NewCodexOptions().WithObserver(obs), nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	threads, err := c.SubscribeThreadEvents(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	peer.push(json.RawMessage(modelListChangedFrame))
	// Extra fields on a global method must never give it thread identity.
	peer.push(json.RawMessage(`{"method":"model/list/changed","params":{"modelProvider":"company","threadId":"other"}}`))
	peer.push(json.RawMessage(`{"method":"future/method","params":{"threadId":"child"}}`))
	got := awaitExecutionTest(t, ctx, threads)
	if got.Err != nil || got.ThreadID != "child" || got.Event == nil || got.Event.EventMethod() != "future/method" {
		t.Fatalf("thread stream = %+v, want only the following thread notification", got)
	}
	if methods := obs.unknownSnapshot(); len(methods) != 1 || methods[0] != "future/method" {
		t.Fatalf("diagnostics = %q, want only the unknown method", methods)
	}
}

func subscribeModelChanges(t *testing.T, ctx context.Context, client *Client, buffer int) <-chan ModelListChange {
	t.Helper()
	stream, err := client.SubscribeModelListChanges(ctx, buffer)
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

func requireModelChangesClosed(t *testing.T, ctx context.Context, stream <-chan ModelListChange) {
	t.Helper()
	select {
	case event, ok := <-stream:
		if ok {
			t.Fatalf("unexpected model change %+v before close", event)
		}
	case <-ctx.Done():
		t.Fatal("model subscription did not close")
	}
}

func requireModelGap(t *testing.T, ctx context.Context, stream <-chan ModelListChange) {
	t.Helper()
	event := awaitExecutionTest(t, ctx, stream)
	if event.ModelProvider != "" || !errors.Is(event.Err, ErrModelListStreamGap) {
		t.Fatalf("want terminal model gap, got %+v", event)
	}
	requireModelChangesClosed(t, ctx, stream)
}

func TestSubscribeModelListChangesRefresh(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	call := 0
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		call++
		switch call {
		case 1:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"id":"old"}],"nextCursor":"stale"}`)}
		case 2:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"id":"new"}]}`)}
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32603, Message: "unavailable"}}
		}
	})
	changes := subscribeModelChanges(t, ctx, c, 2)
	includeHidden, limit := false, uint32(1)
	query := types.ModelListOptions{IncludeHidden: &includeHidden, Limit: &limit}
	before, err := c.ListModelsPage(ctx, &query)
	if err != nil || before.NextCursor == nil {
		t.Fatalf("first page = %+v, %v", before, err)
	}
	query.Cursor = before.NextCursor
	peer.push(json.RawMessage(modelListChangedFrame))
	change := awaitExecutionTest(t, ctx, changes)
	if change.Err != nil || change.ModelProvider != "company" {
		t.Fatalf("change = %+v", change)
	}
	// The caller restarts default and affected provider lists with their filters.
	query.Cursor = nil
	fresh, err := c.ListModelsPage(ctx, &query)
	if err != nil || len(fresh.Data) != 1 || fresh.Data[0].ID != "new" || fresh.NextCursor != nil {
		t.Fatalf("fresh page = %+v, %v", fresh, err)
	}
	query.ModelProvider = change.ModelProvider
	page, err := c.ListModelsPage(ctx, &query)
	var rpc *types.RPCError
	if page != nil || !errors.As(err, &rpc) || rpc.Code != -32603 {
		t.Fatalf("failed refresh returned %+v, %v", page, err)
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "model/list", "model/list", "model/list")
	assertThreadConfigJSON(t, wire[1].Params, `{"includeHidden":false,"limit":1}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"modelProvider":"company","includeHidden":false,"limit":1}`)
}

func TestSubscribeModelListChangesOverflowIsLocal(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	c, peer := setupMockClient(t, types.NewCodexOptions(), nil)
	slow := subscribeModelChanges(t, ctx, c, 1)
	fast := subscribeModelChanges(t, ctx, c, 3)
	threads, err := c.SubscribeThreadEvents(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	peer.push(json.RawMessage(modelListChangedFrame))
	peer.push(json.RawMessage(modelListChangedFrame))
	peer.push(json.RawMessage(`{"method":"model/list/changed","params":{"modelProvider":" A "}}`))
	// A subsequent thread notification proves dispatch progressed without
	// any catalog reader, including while the slow queue was full.
	peer.push(json.RawMessage(`{"method":"thread/started","params":{"thread":{"id":"child"}}}`))
	if e := awaitExecutionTest(t, ctx, threads); e.ThreadID != "child" || e.Err != nil {
		t.Fatalf("following thread notification = %+v", e)
	}
	if first := awaitExecutionTest(t, ctx, slow); first.ModelProvider != "company" || first.Err != nil {
		t.Fatalf("first change = %+v", first)
	}
	requireModelGap(t, ctx, slow)
	for _, want := range []string{"company", "company", " A "} {
		if got := awaitExecutionTest(t, ctx, fast); got.ModelProvider != want || got.Err != nil {
			t.Fatalf("fast subscriber = %+v, want %q", got, want)
		}
	}
	if err := c.Close(ctx); err != nil {
		t.Fatal(err)
	}
	requireModelChangesClosed(t, ctx, fast)
}

func TestSubscribeModelListChangesGapScopes(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	c, peer := setupMockClient(t, types.NewCodexOptions(), nil)
	threads, err := c.SubscribeThreadEvents(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	changes := subscribeModelChanges(t, ctx, c, 1)
	peer.push(json.RawMessage(`{"method":"model/list/changed","params":{"modelProvider":"","threadId":"child"}}`))
	requireModelGap(t, ctx, changes)
	peer.push(json.RawMessage(`{"method":"thread/started","params":{"thread":{"id":"child"}}}`))
	if e := awaitExecutionTest(t, ctx, threads); e.ThreadID != "child" || e.Err != nil {
		t.Fatalf("catalog parse failure leaked to thread subscription: %+v", e)
	}
	changes = subscribeModelChanges(t, ctx, c, 1)
	peer.push(json.RawMessage(`{"method":"turn/started","params":{"turn":false}}`))
	if e := awaitExecutionTest(t, ctx, threads); !errors.Is(e.Err, ErrThreadEventStreamGap) {
		t.Fatalf("want thread gap, got %+v", e)
	}
	peer.push(json.RawMessage(modelListChangedFrame))
	if got := awaitExecutionTest(t, ctx, changes); got.ModelProvider != "company" || got.Err != nil {
		t.Fatalf("thread parse failure leaked to catalog subscription: %+v", got)
	}
	if _, err := peer.serverOut.Write([]byte("not-json\n")); err != nil {
		t.Fatal(err)
	}
	requireModelGap(t, ctx, changes)
	changes = subscribeModelChanges(t, ctx, c, 1)
	peer.push(json.RawMessage(modelListChangedFrame))
	peer.close()
	if got := awaitExecutionTest(t, ctx, changes); got.ModelProvider != "company" || got.Err != nil {
		t.Fatalf("lost change buffered before EOF: %+v", got)
	}
	requireModelGap(t, ctx, changes)
	if ch, err := c.SubscribeModelListChanges(ctx, 1); ch != nil || !errors.Is(err, types.ErrClientNotConnected) {
		t.Fatalf("subscribe after source loss = %v, %v", ch, err)
	}
}

func TestSubscribeModelListChangesOptOutAndCancellation(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	c, peer := setupMockClient(t, types.NewCodexOptions().WithOptOutNotificationMethods("model/list/changed"), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"id":"poll"}]}`)}
	})
	for _, buffer := range []int{0, 4097} {
		if ch, err := c.SubscribeModelListChanges(ctx, buffer); ch != nil || err == nil {
			t.Fatalf("admitted buffer %d", buffer)
		}
	}
	ctxOne, cancelOne := context.WithCancel(ctx)
	defer cancelOne()
	first := subscribeModelChanges(t, ctxOne, c, 1)
	second := subscribeModelChanges(t, ctx, c, 1)
	cancelOne()
	requireModelChangesClosed(t, ctx, first)
	if models, err := c.ListModels(ctx); err != nil || len(models) != 1 || models[0].ID != "poll" {
		t.Fatalf("poll with silent peer: %+v, %v", models, err)
	}
	// Opt-out is a request to the server. A peer may still send a change.
	peer.push(json.RawMessage(modelListChangedFrame))
	if got := awaitExecutionTest(t, ctx, second); got.ModelProvider != "company" || got.Err != nil {
		t.Fatalf("unsolicited change = %+v", got)
	}
	if err := c.Close(ctx); err != nil {
		t.Fatal(err)
	}
	requireModelChangesClosed(t, ctx, second)
	if ch, err := c.SubscribeModelListChanges(ctx, 1); ch != nil || !errors.Is(err, types.ErrClientClosed) {
		t.Fatalf("subscribe after close = %v, %v", ch, err)
	}
}
