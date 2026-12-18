package threadexec

import (
	"context"
	"errors"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

type cancelAfterContextCheck struct {
	context.Context
	cancel context.CancelFunc
}

func (c cancelAfterContextCheck) Err() error {
	err := c.Context.Err()
	// Make cancellation land after the guard's first observation.
	c.cancel()
	return err
}

func TestThread_DispatchRechecksCancellationBeforeCommit(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	demux := jsonrpc.NewDemux(nil, nil, nil, jsonrpc.WithOrderedServerMessages())
	record := NewRecord(false)
	wire := Wire{PendingActivity: func() (bool, error) {
		return demux.CheckPendingNotification(func(jsonrpc.Notification) bool { return false })
	}}
	op, err := record.admit(ctx, "T", Turn, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = record.markDispatch(cancelAfterContextCheck{Context: ctx, cancel: cancel}, op, wire)
	if !errors.Is(err, context.Canceled) || op.dispatched {
		t.Fatalf("dispatch error = %v, dispatched = %t, want canceled before commit", err, op.dispatched)
	}
}

func TestReviewerGrantEndsBeforeStartReconciliation(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"rejected after start", "completed before reply"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			registry := NewRegistry()
			t.Cleanup(registry.Close)
			call := types.ReviewerCall{ThreadID: "thread", TurnID: "turn", Tool: "get_evidence", CallID: "call"}
			record := registry.RegisterFresh(call.ThreadID)
			op, err := record.admit(t.Context(), call.ThreadID, Turn, true, nil)
			if err != nil {
				t.Fatal(err)
			}
			wire := Wire{
				PendingActivity: func() (bool, error) { return false, nil },
				ReviewerFunctions: map[string]types.ReviewerCallback{
					call.Tool: func(context.Context, types.ReviewerCall) (types.ReviewerResult, error) {
						return types.ReviewerResult{Text: "fixture"}, nil
					},
				},
			}
			if err := record.markDispatch(t.Context(), op, wire); err != nil {
				t.Fatal(err)
			}
			record.Observe(&types.TurnStarted{TurnID: call.TurnID})
			queued, cb := registry.ResolveReviewer(call)
			if cb == nil || queued == nil || queued.Err() != nil {
				t.Fatal("no callback on the active reviewer turn")
			}

			// Provider notifications can precede the turn/start reply.
			// Keep admission fenced, but stop authorizing evidence immediately.
			if name == "rejected after start" {
				record.reject(op)
			} else {
				record.Observe(&types.TurnCompleted{TurnID: call.TurnID, Status: "completed"})
			}
			if !errors.Is(queued.Err(), context.Canceled) {
				t.Error("queued callback still authorized")
			}
			if _, fn := registry.ResolveReviewer(call); fn != nil {
				t.Error("new callback still authorized")
			}
		})
	}
}
