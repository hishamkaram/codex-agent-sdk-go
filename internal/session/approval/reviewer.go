package approval

import (
	"context"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/events"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

type reviewerJob struct {
	call     types.ReviewerCall
	turn     context.Context
	callback types.ReviewerCallback
}

func (w *Worker) prepareReviewer(req jsonrpc.ServerRequest) *reviewerJob {
	call, ok := events.ParseReviewerCall(req.Params)
	if !ok {
		w.options.Logger.Warn("invalid or unsupported reviewer call; denying")
		return &reviewerJob{}
	}
	if w.options.ResolveReviewer == nil {
		return &reviewerJob{}
	}
	turn, callback := w.options.ResolveReviewer(call)
	if callback == nil {
		w.options.Logger.Warn("reviewer function unavailable on this turn; denying")
	}
	return &reviewerJob{call: call, turn: turn, callback: callback}
}

// The dispatcher captured a separate turn lifetime. If it ended while
// queued, cancel synchronously instead of racing the AfterFunc callback.
func (job *reviewerJob) cancelOnTurnEnd(cancel context.CancelFunc) func() bool {
	stop := context.AfterFunc(job.turn, cancel)
	if job.turn.Err() != nil {
		cancel()
	}
	return stop
}

// The denial lane always sends an empty failure. Only the serial callback
// lane can run host code and send evidence, bounded by both lifetimes.
func (w *Worker) completeReviewer(ctx context.Context, job approvalJob) {
	review := job.reviewer
	if review.callback != nil && review.turn != nil && review.turn.Err() == nil && ctx.Err() == nil {
		callbackCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := review.cancelOnTurnEnd(cancel)
		defer stop()
		result, ok := w.invokeReviewer(callbackCtx, review)
		if ok && callbackCtx.Err() == nil && review.turn.Err() == nil {
			// If cancellation wins while waiting for the writer, do not publish
			// the result. A partial write already closes the connection.
			if err := w.sendReply(callbackCtx, job, events.ReviewerSuccess(result)); err == nil || callbackCtx.Err() == nil {
				return
			}
		}
	}
	if ctx.Err() == nil {
		w.reply(ctx, job, nil)
	}
}

func (w *Worker) invokeReviewer(ctx context.Context, job *reviewerJob) (result types.ReviewerResult, ok bool) {
	defer func() {
		if recover() != nil {
			w.options.Logger.Warn("reviewer callback panicked; denying")
		}
	}()
	if ctx.Err() != nil {
		return types.ReviewerResult{}, false
	}
	result, err := job.callback(ctx, job.call)
	if err != nil {
		w.options.Logger.Warn("reviewer callback failed; denying")
		return types.ReviewerResult{}, false
	}
	if !utf8.ValidString(result.Text) {
		w.options.Logger.Warn("invalid reviewer text; denying")
		return types.ReviewerResult{}, false
	}
	return result, true
}
