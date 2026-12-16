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

func TestRunTurnAttribution(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	requests := make(chan jsonrpc.Request, 4)
	starts := 0
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/start" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"worker"}}`)}
		}
		requests <- req
		if req.Method == "turn/start" {
			starts++
			switch starts {
			case 1:
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"one","rootTurnId":"reported","items":[],"status":"inProgress"}}`)}
			case 2:
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"two","rootTurnId":"origin","items":[],"status":"inProgress"}}`)}
			case 3:
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"three"}}`)}
			}
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{}`)}
	})
	thread, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	parent, root := " parent ", "origin"
	opts := &types.RunOptions{
		ParentTurnID: &parent, RootTurnID: &root,
		Skills:          []types.SkillInput{{Name: "check", Path: "/check/SKILL.md"}},
		OutputSchema:    &types.OutputSchema{Schema: map[string]any{"type": "object"}},
		ReasoningEffort: "low",
	}
	const want = `{"effort":"low","input":[{"text":"review","type":"text"},{"name":"check","path":"/check/SKILL.md","type":"skill"}],"outputSchema":{"schema":{"type":"object"}},"parentTurnId":" parent ","rootTurnId":"origin","threadId":"worker"}`
	type result struct {
		turn *Turn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		turn, runErr := thread.Run(ctx, "review", opts)
		done <- result{turn, runErr}
	}()
	if req := awaitExecutionTest(t, ctx, requests); req.Method != "turn/start" || string(req.Params) != want {
		t.Errorf("Run sent %s %s", req.Method, req.Params)
	}
	// Buffered evidence must come from the provider even when it differs from the request.
	peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"worker","turn":{"id":"one","rootTurnId":"reported","status":"inProgress","items":[]}}}`))
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"worker","turn":{"id":"one","rootTurnId":"reported","clientTurnId":"corr","status":"completed","items":[]}}}`))
	got := awaitExecutionTest(t, ctx, done)
	if got.err != nil || got.turn.ID != "one" || got.turn.RootTurnID != "reported" || got.turn.ClientTurnID != "corr" || got.turn.Status != "completed" {
		t.Fatalf("Run returned %+v, %v", got.turn, got.err)
	}

	stream, err := thread.RunStreamed(ctx, "review", opts)
	if err != nil {
		t.Fatal(err)
	}
	if req := awaitExecutionTest(t, ctx, requests); req.Method != "turn/start" || string(req.Params) != want {
		t.Fatalf("RunStreamed sent %s %s", req.Method, req.Params)
	}
	// Same root, different actual turn. Neither event can take over the
	// stream, complete it, or supply the interrupt target.
	peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"worker","turn":{"id":"sibling","rootTurnId":"origin","status":"inProgress","items":[]}}}`))
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"worker","turn":{"id":"sibling","rootTurnId":"origin","status":"completed","items":[]}}}`))
	peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"worker","turn":{"id":"two","rootTurnId":"origin","status":"inProgress","items":[]}}}`))
	if ev, ok := awaitExecutionTest(t, ctx, stream).(*types.TurnStarted); !ok || ev.TurnID != "two" || ev.RootTurnID != "origin" {
		t.Fatalf("wrong start: %+v", ev)
	}
	if interruptErr := thread.Interrupt(ctx); interruptErr != nil {
		t.Fatal(interruptErr)
	}
	if req := awaitExecutionTest(t, ctx, requests); req.Method != "turn/interrupt" || string(req.Params) != `{"threadId":"worker","turnId":"two"}` {
		t.Fatalf("Interrupt sent %s %s", req.Method, req.Params)
	}
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"worker","turn":{"id":"two","rootTurnId":"origin","status":"interrupted","items":[]}}}`))
	if ev, ok := awaitExecutionTest(t, ctx, stream).(*types.TurnCompleted); !ok || ev.TurnID != "two" || ev.RootTurnID != "origin" || ev.Status != "interrupted" {
		t.Fatalf("wrong completion: %+v", ev)
	}
	if _, open := <-stream; open {
		t.Fatal("stream stayed open after completion")
	}

	plain, err := thread.RunStreamed(ctx, "direct", nil)
	if err != nil {
		t.Fatal(err)
	}
	if req := awaitExecutionTest(t, ctx, requests); req.Method != "turn/start" || string(req.Params) != `{"input":[{"text":"direct","type":"text"}],"threadId":"worker"}` {
		t.Fatalf("subsequent turn sent %s %s", req.Method, req.Params)
	}
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"worker","turnId":"three","status":"completed"}}`))
	if ev, ok := awaitExecutionTest(t, ctx, plain).(*types.TurnCompleted); !ok || ev.TurnID != "three" || ev.RootTurnID != "" {
		t.Fatalf("subsequent completion = %+v", ev)
	}
	if _, open := <-plain; open {
		t.Fatal("stream stayed open after completion")
	}
}

func TestRunTurnAttributionOlderPeer(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	requests := make(chan jsonrpc.Request, 4)
	starts := 0
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/start" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"worker"}}`)}
		}
		requests <- req
		starts++
		if starts == 1 {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "unknown parameter"}}
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"child"}}`)}
	})
	thread, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	parent, root := "parent", "origin"
	opts := &types.RunOptions{ParentTurnID: &parent, RootTurnID: &root}
	_, err = thread.Run(ctx, "review", opts)
	var rpc *types.RPCError
	if !errors.As(err, &rpc) || rpc.Code != -32602 || len(requests) != 1 {
		t.Fatalf("refusal = %v, requests = %d", err, len(requests))
	}
	stream, err := thread.RunStreamed(ctx, "review", opts)
	if err != nil {
		t.Fatal(err)
	}
	peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"worker","turnId":"child"}}`))
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"worker","turnId":"child","status":"completed"}}`))
	if ev, ok := awaitExecutionTest(t, ctx, stream).(*types.TurnStarted); !ok || ev.TurnID != "child" || ev.RootTurnID != "" {
		t.Fatalf("unexpected start: %+v", ev)
	}
	if ev, ok := awaitExecutionTest(t, ctx, stream).(*types.TurnCompleted); !ok || ev.TurnID != "child" || ev.RootTurnID != "" {
		t.Fatalf("unexpected completion: %+v", ev)
	}
	if _, open := <-stream; open {
		t.Fatal("stream stayed open after completion")
	}
	if len(requests) != 2 || opts.ParentTurnID != &parent || opts.RootTurnID != &root || parent != "parent" || root != "origin" {
		t.Fatalf("retry or options mutation: requests=%d opts=%+v", len(requests), opts)
	}
	for range 2 {
		if req := awaitExecutionTest(t, ctx, requests); req.Method != "turn/start" || string(req.Params) != `{"input":[{"text":"review","type":"text"}],"parentTurnId":"parent","rootTurnId":"origin","threadId":"worker"}` {
			t.Fatalf("older peer received %s %s", req.Method, req.Params)
		}
	}
}
