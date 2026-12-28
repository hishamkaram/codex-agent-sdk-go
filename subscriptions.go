package codex

import (
	"context"
	"errors"
	"fmt"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/session"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/subscription"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// ErrThreadEventStreamGap marks a subscription that is no longer complete,
// because its buffer overflowed, an inbound frame or notification could not be
// parsed, or the provider event source ended unexpectedly.
// The stream closes after delivering the gap so a caller cannot mistake later
// output for a complete transcript.
var ErrThreadEventStreamGap = errors.New("codex thread event stream gap")

// ThreadEventEnvelope retains the provider thread identity alongside one
// parsed event. Err is non-nil only for a terminal stream gap record.
type ThreadEventEnvelope struct {
	ThreadID string
	Event    types.ThreadEvent
	Err      error
}

// ThreadEventStreamGapError reports where a bounded subscription overflowed.
type ThreadEventStreamGapError struct {
	ThreadID string
	Buffer   int
}

func (e *ThreadEventStreamGapError) Error() string {
	if e == nil {
		return "<nil ThreadEventStreamGapError>"
	}
	return fmt.Sprintf("%v: buffer %d exhausted while delivering thread %q", ErrThreadEventStreamGap, e.Buffer, e.ThreadID)
}

func (e *ThreadEventStreamGapError) Unwrap() error { return ErrThreadEventStreamGap }

// ThreadEventParseGapError reports a notification the SDK could not parse.
// The client-wide stream closes after this record because subsequent output
// cannot restore transcript completeness.
type ThreadEventParseGapError struct {
	ThreadID string
	Method   string
	Cause    error
}

func (e *ThreadEventParseGapError) Error() string {
	if e == nil {
		return "<nil ThreadEventParseGapError>"
	}
	return fmt.Sprintf("%v: parse %q for thread %q: %v", ErrThreadEventStreamGap, e.Method, e.ThreadID, e.Cause)
}

func (e *ThreadEventParseGapError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Cause == nil {
		return []error{ErrThreadEventStreamGap}
	}
	return []error{ErrThreadEventStreamGap, e.Cause}
}

// ThreadEventFrameGapError reports an inbound app-server frame that the SDK
// could not decode. The frame cannot be attributed to a thread, so every active
// client-wide subscription closes after this record rather than presenting
// later output as complete.
type ThreadEventFrameGapError struct {
	Cause error
}

func (e *ThreadEventFrameGapError) Error() string {
	if e == nil {
		return "<nil ThreadEventFrameGapError>"
	}
	if e.Cause == nil {
		return fmt.Sprintf("%v: decode inbound app-server frame", ErrThreadEventStreamGap)
	}
	return fmt.Sprintf("%v: decode inbound app-server frame: %v", ErrThreadEventStreamGap, e.Cause)
}

func (e *ThreadEventFrameGapError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Cause == nil {
		return []error{ErrThreadEventStreamGap}
	}
	return []error{ErrThreadEventStreamGap, e.Cause}
}

// ThreadEventSourceGapError reports that the app-server event source ended
// without an intentional client shutdown. Any Cause is the terminal demux
// error; a clean provider EOF has no cause but is still a stream gap.
type ThreadEventSourceGapError struct {
	Cause error
}

func (e *ThreadEventSourceGapError) Error() string {
	if e == nil {
		return "<nil ThreadEventSourceGapError>"
	}
	if e.Cause == nil {
		return fmt.Sprintf("%v: app-server event source closed", ErrThreadEventStreamGap)
	}
	return fmt.Sprintf("%v: app-server event source closed: %v", ErrThreadEventStreamGap, e.Cause)
}

func (e *ThreadEventSourceGapError) Unwrap() []error {
	if e == nil {
		return nil
	}
	if e.Cause == nil {
		return []error{ErrThreadEventStreamGap}
	}
	return []error{ErrThreadEventStreamGap, e.Cause}
}

// SubscribeThreadEvents streams parsed notifications for every provider
// thread, including child threads that have no SDK Thread handle. Delivery is
// FIFO. The context or Client.Close ends the subscription cleanly; unexpected
// provider event-source closure emits a terminal gap before closing.
func (c *Client) SubscribeThreadEvents(ctx context.Context, buffer int) (<-chan ThreadEventEnvelope, error) {
	events, err := c.subscriptions.threads.Subscribe(ctx, buffer, c.session.WithReady)
	if err != nil {
		return nil, fmt.Errorf("codex.Client.SubscribeThreadEvents: %w", err)
	}
	return events, nil
}

// ErrModelListStreamGap means a change may have been lost. Resubscribe
// before refreshing all cached inventories on a ready connection.
var ErrModelListStreamGap = errors.New("codex model list stream gap")

// ModelListChange identifies the current default provider. A non-nil Err
// marks a terminal gap matching ErrModelListStreamGap, with no provider ID.
type ModelListChange struct {
	ModelProvider string
	Err           error
}

// SubscribeModelListChanges observes model/list/changed in FIFO order.
// Subscribe before listing the default provider. Older peers and peers
// honoring an opt-out can remain silent. Registration is local and does
// not change the handshake, refresh the cache or prove peer support.
//
// buffer must be between 1 and 4096. Cancellation or Client.Close ends
// delivery cleanly. Overflow, malformed changes, undecodable frames and
// unexpected source loss append one terminal gap before closing.
func (c *Client) SubscribeModelListChanges(ctx context.Context, buffer int) (<-chan ModelListChange, error) {
	changes, err := c.subscriptions.models.Subscribe(ctx, buffer, c.session.WithReady)
	if err != nil {
		return nil, fmt.Errorf("codex.Client.SubscribeModelListChanges: %w", err)
	}
	return changes, nil
}

// clientSubscriptions projects dispatcher events into public stream values.
type clientSubscriptions struct {
	threads subscription.Registry[ThreadEventEnvelope]
	models  subscription.Registry[ModelListChange]
}

func (s *clientSubscriptions) Publish(threadID string, event types.ThreadEvent) {
	s.threads.Publish(ThreadEventEnvelope{ThreadID: threadID, Event: event}, func(buffer int) ThreadEventEnvelope {
		return ThreadEventEnvelope{
			ThreadID: threadID,
			Err:      &ThreadEventStreamGapError{ThreadID: threadID, Buffer: buffer},
		}
	})
}

func (s *clientSubscriptions) PublishModelListChange(provider string) {
	s.models.Publish(ModelListChange{ModelProvider: provider}, func(buffer int) ModelListChange {
		return ModelListChange{Err: fmt.Errorf("%w: buffer %d exhausted", ErrModelListStreamGap, buffer)}
	})
}

func (s *clientSubscriptions) Fail(gap session.Gap) {
	event := ThreadEventEnvelope{ThreadID: gap.ThreadID}
	switch gap.Kind {
	case session.ModelListGap:
		s.models.Fail(ModelListChange{Err: fmt.Errorf("%w: invalid notification: %w", ErrModelListStreamGap, gap.Cause)})
		return
	case session.FrameGap:
		s.models.Fail(ModelListChange{Err: fmt.Errorf("%w: undecodable inbound frame", ErrModelListStreamGap)})
		event.Err = &ThreadEventFrameGapError{Cause: gap.Cause}
	case session.ParseGap:
		event.Err = &ThreadEventParseGapError{ThreadID: gap.ThreadID, Method: gap.Method, Cause: gap.Cause}
	case session.SourceGap:
		s.models.Fail(ModelListChange{Err: fmt.Errorf("%w: event source closed", ErrModelListStreamGap)})
		event.Err = &ThreadEventSourceGapError{Cause: gap.Cause}
	}
	s.threads.Fail(event)
}

func (s *clientSubscriptions) Close() {
	s.threads.Close()
	s.models.Close()
}
