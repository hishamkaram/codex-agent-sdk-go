package codex

import (
	"context"
	"fmt"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/runtimeprobe"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/threadconfig"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// The verified handle owns this immutable table. Its pointer keeps ordinary
// Thread values comparable even when used as map keys.
type reviewerBindings struct {
	functions map[string]types.ReviewerCallback
}

// IsolatedReviewer is a verified, ephemeral, dynamic-only thread. It exposes
// ordinary text turns without settings overrides or delegated review.
type IsolatedReviewer struct{ thread *Thread }

// StartIsolatedReviewer starts a fresh experimental thread. It requires
// WithExperimentalAPI(true), a compatible connected CLI, and a positive
// isolation readback. It never retries as an ordinary thread. Managed hooks
// still apply. This is model-context isolation, not an OS sandbox.
func (c *Client) StartIsolatedReviewer(ctx context.Context, opts types.IsolatedReviewerOptions) (*IsolatedReviewer, error) {
	const caller = "codex.Client.StartIsolatedReviewer"
	if err := c.checkApprovalReentry(ctx); err != nil {
		return nil, fmt.Errorf("%s: %w", caller, err)
	}
	if c.session.Closed() {
		return nil, fmt.Errorf("%s: %w", caller, types.ErrClientClosed)
	}
	if !c.session.Connected() {
		return nil, fmt.Errorf("%s: %w", caller, types.ErrClientNotConnected)
	}
	request, err := threadconfig.BuildReviewer(c.opts, opts)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caller, err)
	}
	if proofErr := c.requireConnectedSchema(ctx, runtimeprobe.SchemaFeature{
		Method: "thread/start", Name: "isolatedDynamicTools", Supported: runtimeprobe.SupportsIsolatedReviewer,
	}); proofErr != nil {
		return nil, fmt.Errorf("%s: %w", caller, proofErr)
	}
	handle, err := c.session.StartReviewer(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", caller, err)
	}
	thread := c.threadFromHandle(handle)
	thread.reviewer = &reviewerBindings{functions: request.Functions}
	return &IsolatedReviewer{thread: thread}, nil
}

// ID returns the verified reviewer's provider thread ID.
func (r *IsolatedReviewer) ID() string { return r.thread.ID() }

// Run submits text to the isolated thread and collects the turn.
func (r *IsolatedReviewer) Run(ctx context.Context, prompt string) (*Turn, error) {
	return r.thread.Run(ctx, prompt, nil)
}

// RunStreamed submits text and streams events using Thread.RunStreamed's
// cancellation and consumption rules.
func (r *IsolatedReviewer) RunStreamed(ctx context.Context, prompt string) (<-chan types.ThreadEvent, error) {
	return r.thread.RunStreamed(ctx, prompt, nil)
}
