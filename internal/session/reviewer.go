package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/threadconfig"
	"github.com/hishamkaram/codex-agent-sdk-go/internal/threadexec"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// StartReviewer sends only the prepared fresh-thread parameters. No hook
// overrides, ordinary creation defaults, resume or delegated review path.
func (s *Session) StartReviewer(ctx context.Context, request threadconfig.ReviewerRequest) (ThreadHandle, error) {
	response, err := s.Demux().Send(ctx, "thread/start", request.Params)
	if err != nil {
		return ThreadHandle{}, fmt.Errorf("thread/start: %w", err)
	}
	if response.Error != nil {
		return ThreadHandle{}, types.NewRPCError(response.Error.Code, "isolated reviewer start rejected by provider", nil)
	}
	id, err := threadconfig.ReviewerReadback(response.Result)
	if err != nil || ctx.Err() != nil {
		return ThreadHandle{}, errors.Join(err, ctx.Err(), s.unsubscribeRejectedReviewer(ctx, id))
	}
	var record *threadexec.Record
	if readyErr := s.WithReady(func() { record = s.Threads().RegisterFresh(id) }); readyErr != nil {
		return ThreadHandle{}, readyErr
	}
	if record == nil {
		return ThreadHandle{}, fmt.Errorf("provider reused a thread ID: %w", types.ErrReviewerUnverified)
	}
	return ThreadHandle{ID: id, Model: extractThreadModel(response.Result), Record: record}, nil
}

// Never archive or unsubscribe an ambiguous identity or a known thread.
func (s *Session) unsubscribeRejectedReviewer(ctx context.Context, id string) error {
	if id == "" || s.Threads().Lookup(id) != nil {
		return nil
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	response, err := s.Demux().Send(cleanup, "thread/unsubscribe", map[string]string{"threadId": id})
	if err != nil {
		return fmt.Errorf("unsubscribe rejected reviewer: %w", err)
	}
	if response.Error != nil {
		return types.NewRPCError(response.Error.Code, "unsubscribe rejected reviewer failed", nil)
	}
	var reply struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(response.Result, &reply) != nil || (reply.Status != "unsubscribed" && reply.Status != "notLoaded" && reply.Status != "notSubscribed") {
		return errors.New("unsubscribe rejected reviewer: provider did not confirm cleanup")
	}
	return nil
}
