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

func TestThreadReviewerRoutingAndSnapshots(t *testing.T) {
	t.Parallel()
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		var result string
		switch req.Method {
		case "thread/start":
			result = `{"thread":{"id":"source"},"approvalsReviewer":"user","model":"selected","cwd":"/repo"}`
		case "thread/fork":
			result = `{"thread":{"id":"child"},"approvalsReviewer":"auto_review"}`
		case "thread/resume":
			result = `{"thread":{"id":"source"},"approvalsReviewer":"auto_review"}`
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected method"}}
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	ctx := t.Context()
	source, err := c.StartThread(ctx, &types.ThreadOptions{Sandbox: types.SandboxWorkspaceWrite, ApprovalsReviewer: types.ApprovalsReviewerUser})
	if err != nil {
		t.Fatal(err)
	}
	child, fork, err := c.ForkThread(ctx, source.ID(), &types.ThreadOptions{ApprovalsReviewer: types.ApprovalsReviewerAutoReview})
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := c.ResumeThread(ctx, source.ID(), &types.ResumeOptions{ApprovalsReviewer: types.ApprovalsReviewerGuardianSubagent})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := c.ResumeThread(ctx, source.ID(), nil)
	if err != nil {
		t.Fatal(err)
	}

	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "thread/start", "thread/fork", "thread/resume", "thread/resume")
	assertThreadConfigJSON(t, wire[0].Params, `{"approvalPolicy":"on-request","sandbox":"workspace-write","approvalsReviewer":"user"}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"approvalPolicy":"on-request","sandbox":"read-only","threadId":"source","approvalsReviewer":"auto_review"}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"threadId":"source","approvalsReviewer":"guardian_subagent"}`)
	assertThreadConfigJSON(t, wire[3].Params, `{"threadId":"source"}`)
	if source.ApprovalsReviewer() != types.ApprovalsReviewerUser || source.Model() != "selected" || source.Cwd() != "/repo" ||
		child.ApprovalsReviewer() != types.ApprovalsReviewerAutoReview || fork.NewThreadID != "child" ||
		resumed.ApprovalsReviewer() != types.ApprovalsReviewerAutoReview || saved.ApprovalsReviewer() != types.ApprovalsReviewerAutoReview {
		t.Fatal("thread handles did not retain their own provider snapshots")
	}
}

func TestThreadReviewerRejectsUnconfirmedRouting(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, reply string
		reported    types.ApprovalsReviewer
	}{
		{"missing", `{"thread":{"id":"reported"}}`, ""},
		{"wrong case", `{"thread":{"id":"reported"},"ApprovalsReviewer":"user"}`, ""},
		{"shadowed", `{"thread":{"id":"reported"},"approvalsReviewer":"auto_review","ApprovalsReviewer":"user"}`, types.ApprovalsReviewerAutoReview},
		{"null", `{"thread":{"id":"reported"},"approvalsReviewer":null}`, ""},
		{"malformed", `{"thread":{"id":"reported"},"approvalsReviewer":{"secret":"hidden"}}`, ""},
		{"wrong", `{"thread":{"id":"reported"},"approvalsReviewer":"auto_review"}`, types.ApprovalsReviewerAutoReview},
		{"future", `{"thread":{"id":"reported"},"approvalsReviewer":"hidden-future"}`, "hidden-future"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
				return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(tc.reply)}
			})
			check := func(th *Thread, err error) {
				t.Helper()
				var mismatch *types.ThreadReviewerMismatchError
				if th != nil || !errors.As(err, &mismatch) || mismatch.ThreadID != "reported" || mismatch.Requested != types.ApprovalsReviewerUser || mismatch.Reported != tc.reported {
					t.Fatalf("expected reviewer mismatch with provider identity, got %v", err)
				}
				if c.SessionID() != "" || strings.Contains(err.Error(), "hidden") {
					t.Fatal("mismatch published a handle or leaked response data")
				}
			}
			ctx := t.Context()
			opts := &types.ThreadOptions{ApprovalsReviewer: types.ApprovalsReviewerUser}
			check(c.StartThread(ctx, opts))
			fork, result, err := c.ForkThread(ctx, "source", opts)
			if result != nil {
				t.Fatal("rejected fork exposed a result")
			}
			check(fork, err)
			check(c.ResumeThread(ctx, "requested", &types.ResumeOptions{ApprovalsReviewer: types.ApprovalsReviewerUser}))
			assertThreadRequestMethods(t, observedThreadRequests(t, server), "thread/start", "thread/fork", "thread/resume")
		})
	}
}

func TestThreadReviewerCompatibility(t *testing.T) {
	t.Parallel()
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		var result string
		switch req.Method {
		case "thread/start":
			result = `{"thread":{"id":"parent"}}`
		case "thread/fork":
			result = `{"thread":{"id":"fork"},"approvalsReviewer":"future_reviewer"}`
		case "thread/resume":
			result = `{"thread":{"id":"parent"},"approvalsReviewer":"guardian_subagent"}`
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	ctx := t.Context()
	parent, err := c.StartThread(ctx, nil)
	if err != nil || parent.ApprovalsReviewer() != "" {
		t.Fatalf("old peer: thread=%v err=%v", parent, err)
	}
	child, _, err := c.ForkThread(ctx, parent.ID(), nil)
	if err != nil || child.ApprovalsReviewer() != "future_reviewer" {
		t.Fatalf("unknown reported reviewer: thread=%v err=%v", child, err)
	}
	resumed, err := c.ResumeThread(ctx, parent.ID(), &types.ResumeOptions{ApprovalsReviewer: types.ApprovalsReviewerAutoReview})
	if err != nil || resumed.ApprovalsReviewer() != types.ApprovalsReviewerGuardianSubagent {
		t.Fatalf("legacy spelling: thread=%v err=%v", resumed, err)
	}
	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "thread/start", "thread/fork", "thread/resume")
	assertThreadConfigJSON(t, wire[0].Params, `{"approvalPolicy":"on-request","sandbox":"read-only"}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"approvalPolicy":"on-request","sandbox":"read-only","threadId":"parent"}`)
	assertThreadConfigJSON(t, wire[2].Params, `{"threadId":"parent","approvalsReviewer":"auto_review"}`)
}

func TestThreadReviewerValidationAndProviderRejection(t *testing.T) {
	t.Parallel()
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "reviewer disallowed"}}
	})
	ctx := t.Context()
	invalid := &types.ThreadOptions{ApprovalsReviewer: "future_reviewer", WebSearchMode: types.WebSearchCached}
	if _, err := c.StartThread(ctx, invalid); err == nil {
		t.Fatal("accepted unknown reviewer on start")
	}
	if _, _, err := c.ForkThread(ctx, "parent", invalid); err == nil {
		t.Fatal("accepted unknown reviewer on fork")
	}
	if _, err := c.ResumeThread(ctx, "parent", &types.ResumeOptions{ApprovalsReviewer: " USER ", ReasoningEffort: "high"}); err == nil {
		t.Fatal("accepted invalid reviewer on resume")
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, server))

	_, err := c.StartThread(ctx, &types.ThreadOptions{ApprovalsReviewer: types.ApprovalsReviewerAutoReview})
	var rpcError *types.RPCError
	if !errors.As(err, &rpcError) || rpcError.Code != -32602 || rpcError.Message != "reviewer disallowed" {
		t.Fatalf("provider rejection changed: %v", err)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, server), "thread/start")
}

func TestThreadReviewerRejectedResumePreservesActivity(t *testing.T) {
	t.Parallel()
	const canonical = "01234567-89ab-4cde-8abc-0123456789ab"
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		result := `{"thread":{"id":"` + canonical + `"}}`
		if req.Method == "thread/resume" {
			result = `{"thread":{"id":"` + canonical + `","status":{"type":"active"}},"approvalsReviewer":"auto_review"}`
		}
		return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(result)}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	th, err := c.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	resumed, err := c.ResumeThread(ctx, strings.ToUpper(canonical), &types.ResumeOptions{ApprovalsReviewer: types.ApprovalsReviewerUser})
	var mismatch *types.ThreadReviewerMismatchError
	if resumed != nil || !errors.As(err, &mismatch) || mismatch.ThreadID != canonical || c.SessionID() != canonical {
		t.Fatalf("wrong rejected resume identity: thread=%v err=%v", resumed, err)
	}
	if _, runErr := th.RunStreamed(ctx, "must not steer provider work", nil); !errors.Is(runErr, ErrThreadExecutionUnconfirmed) {
		t.Fatalf("reviewer mismatch discarded active state: %v", runErr)
	}
	assertThreadRequestMethods(t, observedThreadRequests(t, server), "thread/start", "thread/resume")
}
