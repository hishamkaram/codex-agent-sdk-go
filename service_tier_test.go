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

func TestThreadServiceTier(t *testing.T) {
	t.Parallel()
	var omitted types.ServiceTier
	reset := types.NullServiceTier()
	standard := types.ServiceTierID("default")
	future := types.ServiceTierID("future-X")
	for _, tc := range []struct {
		name        string
		requested   types.ServiceTier
		wire, reply string
		reported    types.ServiceTier
		mismatch    bool
	}{
		{"old peer", omitted, "", "", omitted, false},
		{"null snapshot", omitted, "", `,"serviceTier":null`, reset, false},
		{"future snapshot", omitted, "", `,"serviceTier":"future-X"`, future, false},
		{"explicit ID", future, `,"serviceTier":"future-X"`, `,"serviceTier":"future-X"`, future, false},
		{"clear", reset, `,"serviceTier":null`, `,"serviceTier":null`, reset, false},
		{"fast canonical ID", types.ServiceTierID("fast"), `,"serviceTier":"fast"`, `,"serviceTier":"priority"`, types.ServiceTierID("priority"), false},
		{"explicit standard dropped", standard, `,"serviceTier":"default"`, `,"serviceTier":null`, reset, true},
		{"normalized clear", reset, `,"serviceTier":null`, `,"serviceTier":"default"`, standard, false},
		{"missing evidence", reset, `,"serviceTier":null`, "", omitted, true},
		{"malformed", standard, `,"serviceTier":"default"`, `,"serviceTier":{"secret":1}`, omitted, true},
		{"missing exact key", standard, `,"serviceTier":"default"`, `,"ServiceTier":"default"`, omitted, true},
		{"different ID", standard, `,"serviceTier":"default"`, `,"serviceTier":"future-X"`, future, true},
		{"explicit ID dropped", future, `,"serviceTier":"future-X"`, `,"serviceTier":null`, reset, true},
		{"clear ignored", reset, `,"serviceTier":null`, `,"serviceTier":"future-X"`, future, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"reported"},"cwd":"/repo","approvalsReviewer":"user"` + tc.reply + `}`)}
			})
			check := func(th *Thread, err error) {
				t.Helper()
				if tc.mismatch {
					var mismatch *types.ThreadServiceTierMismatchError
					if th != nil || !errors.As(err, &mismatch) || mismatch.ThreadID != "reported" || mismatch.Requested != tc.requested || mismatch.Reported != tc.reported {
						t.Fatalf("expected tier mismatch with provider identity, got thread=%v err=%v", th, err)
					}
					if c.SessionID() != "" || strings.Contains(err.Error(), "future-X") || strings.Contains(err.Error(), "secret") {
						t.Fatal("rejection leaked data or registered a thread")
					}
					return
				}
				if err != nil || th == nil || th.ServiceTier() != tc.reported || th.Cwd() != "/repo" || th.ApprovalsReviewer() != types.ApprovalsReviewerUser {
					t.Fatalf("wrong thread snapshot: thread=%v err=%v", th, err)
				}
			}
			opts := &types.ThreadOptions{ServiceTier: tc.requested}
			check(c.StartThread(t.Context(), opts))
			fork, result, err := c.ForkThread(t.Context(), "source", opts)
			check(fork, err)
			if (result == nil) != tc.mismatch {
				t.Fatalf("unexpected fork result: %+v", result)
			}
			check(c.ResumeThread(t.Context(), "reported", &types.ResumeOptions{ServiceTier: tc.requested}))
			wire := observedThreadRequests(t, server)
			assertThreadRequestMethods(t, wire, "thread/start", "thread/fork", "thread/resume")
			assertThreadConfigJSON(t, wire[0].Params, `{"approvalPolicy":"on-request","sandbox":"read-only"`+tc.wire+`}`)
			assertThreadConfigJSON(t, wire[1].Params, `{"approvalPolicy":"on-request","sandbox":"read-only","threadId":"source"`+tc.wire+`}`)
			assertThreadConfigJSON(t, wire[2].Params, `{"threadId":"reported"`+tc.wire+`}`)
		})
	}
}

func TestTurnServiceTierScope(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	requests := make(chan jsonrpc.Request, 4)
	ids := []string{"first", "second", "third"}
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/start" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"T"},"serviceTier":"saved"}`)}
		}
		if req.Method != "turn/start" || len(ids) == 0 {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected request"}}
		}
		requests <- req
		id := ids[0]
		ids = ids[1:]
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"` + id + `"}}`)}
	})
	th, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	root := "origin"
	done := make(chan error, 1)
	go func() {
		turn, runErr := th.Run(ctx, "test", &types.RunOptions{ServiceTierForTurn: types.ServiceTierID("default"), RootTurnID: &root})
		if runErr == nil && (turn.ID != "first" || turn.RootTurnID != root || turn.Status != "completed") {
			runErr = errors.New("wrong buffered completion")
		}
		done <- runErr
	}()
	req := awaitExecutionTest(t, ctx, requests)
	peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"T","turn":{"id":"first","rootTurnId":"origin","status":"completed","items":[]}}}`))
	if runErr := awaitExecutionTest(t, ctx, done); runErr != nil {
		t.Fatal(runErr)
	}
	assertThreadConfigJSON(t, req.Params, `{"threadId":"T","input":[{"type":"text","text":"test"}],"serviceTierForTurn":"default","rootTurnId":"origin"}`)
	stream := func(opts *types.RunOptions, id, want string) {
		t.Helper()
		events, startErr := th.RunStreamed(ctx, "test", opts)
		if startErr != nil {
			t.Fatal(startErr)
		}
		request := awaitExecutionTest(t, ctx, requests)
		peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"T","turnId":"` + id + `","status":"completed"}}`))
		if ev, ok := awaitExecutionTest(t, ctx, events).(*types.TurnCompleted); !ok || ev.TurnID != id {
			t.Fatalf("unexpected completion %v", ev)
		}
		if _, open := <-events; open {
			t.Fatal("stream did not close")
		}
		assertThreadConfigJSON(t, request.Params, want)
	}
	stream(&types.RunOptions{ServiceTier: types.NullServiceTier()}, "second", `{"threadId":"T","input":[{"type":"text","text":"test"}],"serviceTier":null}`)
	stream(nil, "third", `{"threadId":"T","input":[{"type":"text","text":"test"}]}`)
	if th.ServiceTier() != types.ServiceTierID("saved") {
		t.Fatal("turn overwrote the lifecycle snapshot")
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/start", "turn/start", "turn/start", "turn/start")
}

func TestServiceTierValidationAndRejection(t *testing.T) {
	t.Parallel()
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		if req.Method == "thread/start" {
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"T"}}`)}
		}
		return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "tier unavailable"}}
	})
	ctx := t.Context()
	invalid := types.ServiceTierID("  ")
	if _, err := c.StartThread(ctx, &types.ThreadOptions{ServiceTier: invalid, WebSearchMode: types.WebSearchCached}); err == nil {
		t.Fatal("start accepted blank tier")
	}
	if _, _, err := c.ForkThread(ctx, "T", &types.ThreadOptions{ServiceTier: types.ServiceTierID("")}); err == nil {
		t.Fatal("fork accepted empty ID")
	}
	if _, err := c.ResumeThread(ctx, "T", &types.ResumeOptions{ServiceTier: invalid, ReasoningEffort: "high"}); err == nil {
		t.Fatal("resume accepted blank tier")
	}
	th, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, runErr := th.RunStreamed(ctx, "test", &types.RunOptions{ServiceTier: invalid}); runErr == nil {
		t.Fatal("turn accepted blank tier")
	}
	if _, runErr := th.Run(ctx, "test", &types.RunOptions{ServiceTierForTurn: types.ServiceTierID("\xff")}); runErr == nil {
		t.Fatal("turn accepted invalid UTF-8")
	}
	opts := &types.RunOptions{ServiceTier: types.ServiceTierID("provider-X"), ServiceTierForTurn: types.ServiceTierID("default")}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, runErr := th.Run(canceled, "test", opts); !errors.Is(runErr, context.Canceled) {
		t.Fatalf("canceled turn returned %v", runErr)
	}
	_, err = th.Run(ctx, "test", opts)
	var rpc *types.RPCError
	if !errors.As(err, &rpc) || rpc.Code != -32602 || rpc.Message != "tier unavailable" {
		t.Fatalf("provider error changed: %v", err)
	}
	wire := observedThreadRequests(t, peer)
	assertThreadRequestMethods(t, wire, "thread/start", "turn/start")
	assertThreadConfigJSON(t, wire[1].Params, `{"threadId":"T","input":[{"type":"text","text":"test"}],"serviceTier":"provider-X","serviceTierForTurn":"default"}`)
}

func TestServiceTierRejectedResumeKeepsActivity(t *testing.T) {
	t.Parallel()
	c, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		result := `{"thread":{"id":"T"},"serviceTier":"initial"}`
		if req.Method == "thread/resume" {
			result = `{"thread":{"id":"T","status":{"type":"active"}},"serviceTier":"loaded"}`
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	th, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.ResumeThread(ctx, "T", &types.ResumeOptions{ServiceTier: types.NullServiceTier()})
	var mismatch *types.ThreadServiceTierMismatchError
	if res != nil || !errors.As(err, &mismatch) || mismatch.Reported.ID() != "loaded" || th.ServiceTier().ID() != "initial" {
		t.Fatalf("wrong rejected resume: %v", err)
	}
	if _, err := th.RunStreamed(ctx, "test", nil); !errors.Is(err, ErrThreadExecutionUnconfirmed) {
		t.Fatalf("lost activity: %v", err)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, peer), "thread/start", "thread/resume")
}
