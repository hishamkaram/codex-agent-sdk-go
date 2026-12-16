package threadexec

import (
	"context"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// A reviewer grants its immutable callbacks only to a dispatched text turn.
// The same grant is canceled by the caller, a loss of ownership, completion,
// cleanup, or record closure. No callback runs under a registry/record lock.
type reviewerTurn struct {
	ctx       context.Context
	cancel    context.CancelFunc
	functions map[string]types.ReviewerCallback
}

func (op *Operation) stopReviewer() {
	if op.reviewer != nil {
		op.reviewer.cancel()
		op.reviewer = nil
	}
}

// ResolveReviewer snapshots a binding before later wire messages or queued
// callbacks can replace the turn. Canonical routing is not exact wire proof.
func (r *Registry) ResolveReviewer(call types.ReviewerCall) (context.Context, types.ReviewerCallback) {
	record := r.Lookup(call.ThreadID)
	if record == nil {
		return nil, nil
	}
	record.mu.Lock()
	defer record.mu.Unlock()
	op := record.op
	if op == nil || op.reviewer == nil || op.wireID != call.ThreadID || op.expectedID() != call.TurnID || record.ActiveID() != call.TurnID {
		return nil, nil
	}
	return op.reviewer.ctx, op.reviewer.functions[call.Tool]
}
