// Package subscription owns bounded FIFO delivery to independent subscribers.
package subscription

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

const maxBuffer = 4096

// Registry is ready for use at its zero value. Each queue has one extra
// slot for a terminal record. Only the registry writes and closes channels.
type Registry[T any] struct {
	mu     sync.Mutex
	queues map[chan T]chan struct{}
}

// Subscribe enrolls under the session's readiness lock. The registry never
// acquires that lock and never waits on a reader.
func (r *Registry[T]) Subscribe(ctx context.Context, buffer int, withReady func(func()) error) (<-chan T, error) {
	if ctx == nil {
		return nil, errors.New("context is required")
	}
	if buffer < 1 || buffer > maxBuffer {
		return nil, fmt.Errorf("buffer must be between 1 and %d", maxBuffer)
	}
	events := make(chan T, buffer+1)
	done := make(chan struct{})
	if err := withReady(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.queues == nil {
			r.queues = make(map[chan T]chan struct{})
		}
		r.queues[events] = done
	}); err != nil {
		return nil, err
	}
	go func() {
		select {
		case <-ctx.Done():
			r.mu.Lock()
			defer r.mu.Unlock()
			r.removeLocked(events)
		case <-done:
		}
	}()
	return events, nil
}

// Publish appends one event or terminates a full queue. overflow is an
// internal value constructor and must not block or call subscriber code.
func (r *Registry[T]) Publish(event T, overflow func(buffer int) T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for events := range r.queues {
		if buffer := cap(events) - 1; len(events) >= buffer {
			events <- overflow(buffer)
			r.removeLocked(events)
			continue
		}
		events <- event
	}
}

// Fail closes current queues with a terminal record. Session readiness
// determines whether a new subscription is possible after the gap.
func (r *Registry[T]) Fail(gap T) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for events := range r.queues {
		events <- gap
		r.removeLocked(events)
	}
}

// Close ends all current subscriptions without a terminal record.
func (r *Registry[T]) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for events := range r.queues {
		r.removeLocked(events)
	}
}

func (r *Registry[T]) removeLocked(events chan T) {
	if done, ok := r.queues[events]; ok {
		delete(r.queues, events)
		close(events)
		close(done)
	}
}
