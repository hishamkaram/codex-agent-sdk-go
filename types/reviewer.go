package types

import (
	"context"
	"errors"
)

// ErrReviewerUnverified means the provider did not confirm a fresh,
// ephemeral, isolated thread. No reviewer handle is returned.
var ErrReviewerUnverified = errors.New("codex: isolated reviewer could not be verified")

// IsolatedReviewerOptions is the complete input to StartIsolatedReviewer.
// Instructions and function descriptions go to the provider before readback.
// Put evidence in a later Run or in a function's result.
type IsolatedReviewerOptions struct {
	BaseInstructions      string
	DeveloperInstructions string
	Functions             []ReviewerFunction
}

// ReviewerFunction registers a standalone, zero-argument function. Its name
// must be unique within this reviewer. The SDK rejects nonempty arguments.
type ReviewerFunction struct {
	Name        string
	Description string
	Call        ReviewerCallback
}

// ReviewerCall identifies a call on a verified reviewer turn. Treat all
// identifiers as untrusted input. CallID is distinct from the RPC envelope ID.
type ReviewerCall struct {
	ThreadID string
	TurnID   string
	CallID   string
	Tool     string
}

// ReviewerResult contains the only text to return to the model on success.
type ReviewerResult struct {
	Text string
}

// ReviewerCallback runs serially with other server callbacks on this Client.
// Honor cancellation promptly. Do not block on other work on this Client.
// An error discards the result and sends a generic failure without error text.
type ReviewerCallback func(context.Context, ReviewerCall) (ReviewerResult, error)
