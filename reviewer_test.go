package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/runtimeprobe"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestIsolatedReviewerUnverifiedCallNeverRequestsApproval(t *testing.T) {
	t.Parallel()
	var approvals atomic.Int32
	opts := types.NewCodexOptions().WithApprovalCallback(func(context.Context, types.ApprovalRequest) types.ApprovalDecision {
		approvals.Add(1)
		return types.ApprovalAccept{}
	})
	_, srv := setupMockClient(t, opts, nil)
	srv.push(json.RawMessage(`{"id":"abc:9007199254740993","method":"item/tool/call","params":{"threadId":"unverified","turnId":"turn","tool":"get_evidence","callId":"call","arguments":{}}}`))
	select {
	case raw := <-srv.approvalReplies:
		var reply struct {
			ID     string                     `json:"id"`
			Result map[string]json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(raw, &reply); err != nil {
			t.Fatal(err)
		}
		if approvals.Load() != 0 || reply.ID != "abc:9007199254740993" || len(reply.Result) != 2 || string(reply.Result["success"]) != "false" || string(reply.Result["contentItems"]) != "[]" {
			t.Fatalf("unverified call reached approval %d times, reply %s", approvals.Load(), raw)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("missing denial")
	}
}

func reviewerOptions(fn types.ReviewerCallback) types.IsolatedReviewerOptions {
	return types.IsolatedReviewerOptions{
		BaseInstructions:      "Review only supplied evidence.",
		DeveloperInstructions: "Do not execute external actions.",
		Functions:             []types.ReviewerFunction{{Name: "get_evidence", Description: "Return the single benign fixture marker.", Call: fn}},
	}
}

func TestIsolatedReviewerSchemaProof(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ path, old string }{
		{"v2/ThreadStartParams.json", "isolatedDynamicTools"},
		{"v2/ThreadStartParams.json", "function"},
		{"v2/ThreadStartResponse.json", "isolatedDynamicTools"},
		{"ClientRequest.json", "ThreadStartParams"},
		{"ServerRequest.json", "item/tool/call"},
		{"DynamicToolCallParams.json", "turnId"},
		{"DynamicToolCallResponse.json", "inputText"},
	} {
		schemas := reviewerPeerSchemas()
		original := schemas[tc.path]
		schemas[tc.path] = strings.Replace(original, tc.old, "renamed", 1)
		if schemas[tc.path] == original {
			t.Fatalf("fixture missing %s", tc.old)
		}
		root := t.TempDir()
		writeApprovedPlanPeerSchemas(t, root, schemas)
		ok, err := runtimeprobe.SupportsIsolatedReviewer(root)
		if err != nil || ok {
			t.Errorf("%s missing %s: supported=%t err=%v", tc.path, tc.old, ok, err)
		}
	}
}

func TestIsolatedReviewerRejectsUnverifiedStart(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"disabled", "old", "false", "missing", "null", `"true"`, "reject", "reused", "conflicting isolation", "conflicting identity"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			schemas := reviewerPeerSchemas()
			if mode == "old" {
				delete(schemas, "v2/ThreadStartResponse.json")
			}
			client, fixture := connectReviewerPeer(t, mode, mode != "disabled", schemas, nil)
			opts := reviewerOptions(func(context.Context, types.ReviewerCall) (types.ReviewerResult, error) {
				t.Error("unverified callback")
				return types.ReviewerResult{}, errors.New("unexpected call")
			})
			reviewer, err := client.StartIsolatedReviewer(approvedPlanContext(t), opts)
			if err == nil || reviewer != nil || client.SessionID() != "ordinary" || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatalf("unverified start leaked: %v", err)
			}
			starts, cleanup := 2, 0
			switch mode {
			case "disabled":
				starts = 1
				if !types.IsFeatureNotEnabledError(err) {
					t.Fatalf("handshake error: %v", err)
				}
			case "old":
				starts = 1
				if !errors.Is(err, ErrRuntimeControlsUnsupported) {
					t.Fatalf("old schema error: %v", err)
				}
			case "reject":
				var rpc *types.RPCError
				if !errors.As(err, &rpc) || rpc.Code != -32600 || len(rpc.Data) != 0 {
					t.Fatalf("wrong RPC failure %v", err)
				}
			default:
				if !errors.Is(err, types.ErrReviewerUnverified) {
					t.Fatalf("readback error: %v", err)
				}
				if mode != "reused" && mode != "conflicting identity" {
					cleanup = 1
				}
			}
			if len(approvedPlanPeerCalls(t, fixture, "thread/start")) != starts || len(approvedPlanPeerCalls(t, fixture, "turn/start")) != 0 {
				t.Fatal("unexpected fallback or evidence")
			}
			unsub := approvedPlanPeerCalls(t, fixture, "thread/unsubscribe")
			if len(unsub) != cleanup || cleanup == 1 && string(unsub[0]) != `{"threadId":"rejected"}` {
				t.Fatalf("unsafe cleanup %s", unsub)
			}
		})
	}
}

func reviewerReplies(t *testing.T, fixture turnProgramFixture) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(fixture.requests)
	if err != nil {
		t.Fatal(err)
	}
	replies := map[string]json.RawMessage{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(raw)), "\n") {
		var frame struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatal(err)
		}
		if frame.Method != "" {
			continue
		}
		key := string(frame.ID)
		if replies[key] != nil || len(frame.Result) == 0 {
			t.Fatalf("duplicate or missing result: %s", line)
		}
		replies[key] = frame.Result
	}
	return replies
}

const deniedReviewerResult = `{"contentItems":[],"success":false}`

func TestIsolatedReviewerWireAndRedaction(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"mixed", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			core, logs := observer.New(zap.DebugLevel)
			var approvals, calls atomic.Int32
			client, fixture := connectReviewerPeer(t, mode, true, reviewerPeerSchemas(), func(o *types.CodexOptions) {
				o.WithLogger(zap.New(core)).WithApprovalCallback(func(context.Context, types.ApprovalRequest) types.ApprovalDecision {
					approvals.Add(1)
					return types.ApprovalDeny{}
				})
			})
			ctx := approvedPlanContext(t)
			opts := reviewerOptions(func(callbackCtx context.Context, call types.ReviewerCall) (types.ReviewerResult, error) {
				calls.Add(1)
				if call != (types.ReviewerCall{ThreadID: "t2", TurnID: "turn-t2", CallID: "call-t2", Tool: "get_evidence"}) {
					t.Errorf("unexpected callback %+v", call)
				}
				if !errors.Is(client.Close(callbackCtx), ErrApprovalCallbackReentry) {
					t.Error("reentrant close was not rejected")
				}
				switch mode {
				case "error":
					return types.ReviewerResult{Text: "PRIVATE result"}, errors.New("PRIVATE error")
				case "panic":
					panic("PRIVATE panic")
				}
				return types.ReviewerResult{Text: "cleared text"}, nil
			})
			reviewer, err := client.StartIsolatedReviewer(ctx, opts)
			if err != nil {
				t.Fatal(err)
			}
			opts.Functions[0].Call = nil
			turn, err := reviewer.Run(ctx, "evidence")
			if err != nil || turn.Status != "completed" || calls.Load() != 1 || approvals.Load() != 0 {
				t.Fatalf("turn error %v, callback count %d, approvals %d", err, calls.Load(), approvals.Load())
			}
			replies := reviewerReplies(t, fixture)
			if mode == "mixed" {
				if len(replies) != 7 {
					t.Fatalf("missing replies: %s", replies)
				}
				for _, id := range []string{"-9007199254740993", "42", "43", "44", "45", "46"} {
					assertThreadConfigJSON(t, replies[id], deniedReviewerResult)
				}
				assertThreadConfigJSON(t, replies[`"request-t2"`], `{"success":true,"contentItems":[{"type":"inputText","text":"cleared text"}]}`)
			} else {
				assertThreadConfigJSON(t, replies[`"request-t2"`], deniedReviewerResult)
			}
			if strings.Contains(fmt.Sprint(logs.All()), "PRIVATE") {
				t.Fatal("reviewer payload in diagnostic logs")
			}
			turns := approvedPlanPeerCalls(t, fixture, "turn/start")
			if len(turns) != 1 {
				t.Fatal("unexpected turn request count")
			}
			assertThreadConfigJSON(t, turns[0], `{"threadId":"t2","input":[{"type":"text","text":"evidence"}]}`)
		})
	}
}

func TestIsolatedReviewerConcurrentTurnsCannotShareFunctions(t *testing.T) {
	t.Parallel()
	client, fixture := connectReviewerPeer(t, "concurrent", true, reviewerPeerSchemas(), nil)
	ctx := approvedPlanContext(t)
	started, release := make(chan struct{}), make(chan struct{})
	streams := make([]<-chan types.ThreadEvent, 0, 2)
	for _, id := range []string{"t2", "t3"} {
		reviewer, err := client.StartIsolatedReviewer(ctx, reviewerOptions(func(callbackCtx context.Context, call types.ReviewerCall) (types.ReviewerResult, error) {
			if call.ThreadID != id {
				t.Errorf("callback for %s used by %s", id, call.ThreadID)
			}
			if id == "t2" {
				close(started)
				select {
				case <-release:
				case <-callbackCtx.Done():
					return types.ReviewerResult{}, callbackCtx.Err()
				}
			}
			return types.ReviewerResult{Text: "for-" + id}, nil
		}))
		if err != nil || reviewer.ID() != id {
			t.Fatalf("start %s: %v", id, err)
		}
		stream, err := reviewer.RunStreamed(ctx, "inspect")
		if err != nil {
			t.Fatal(err)
		}
		streams = append(streams, stream)
		if id == "t2" {
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	close(release)
	for _, stream := range streams {
		for range stream {
		}
	}
	replies := reviewerReplies(t, fixture)
	if len(replies) != 2 || readProgramProbeCount(t, fixture.probes) != 1 {
		t.Fatalf("expected two replies and one proof, got %s", replies)
	}
	for _, id := range []string{"t2", "t3"} {
		assertThreadConfigJSON(t, replies[`"request-`+id+`"`], `{"success":true,"contentItems":[{"type":"inputText","text":"for-`+id+`"}]}`)
	}
}

func TestIsolatedReviewerCancellationOverflowAndClose(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"cancel", "overflow", "shutdown"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			client, fixture := connectReviewerPeer(t, mode, true, reviewerPeerSchemas(), nil)
			ctx := approvedPlanContext(t)
			entered, exited := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			reviewer, err := client.StartIsolatedReviewer(ctx, reviewerOptions(func(callbackCtx context.Context, _ types.ReviewerCall) (types.ReviewerResult, error) {
				if calls.Add(1) == 1 {
					close(entered)
					<-callbackCtx.Done()
					close(exited)
				}
				return types.ReviewerResult{Text: "must not escape cancellation"}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			observed, err := client.SubscribeThreadEvents(ctx, 8)
			if err != nil {
				t.Fatal(err)
			}
			run, cancel := context.WithCancel(ctx)
			defer cancel()
			stream, err := reviewer.RunStreamed(run, "inspect")
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if mode == "overflow" {
				// The first callback holds the serial lane. Fill all 16 entries, then
				// wait until the peer receives a failure for the overflow request.
				if _, startErr := client.StartThread(ctx, nil); startErr != nil {
					t.Fatal(startErr)
				}
				waitReviewerEvent(t, ctx, observed, "fixture/reviewerDenied")
				assertThreadConfigJSON(t, reviewerReplies(t, fixture)["17"], deniedReviewerResult)
			}
			if mode == "shutdown" {
				if closeErr := client.Close(ctx); closeErr != nil {
					t.Fatal(closeErr)
				}
			} else {
				cancel()
				waitReviewerEvent(t, ctx, observed, "turn/completed")
			}
			select {
			case <-exited:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			for range stream {
			}
			if mode != "shutdown" {
				if closeErr := client.Close(ctx); closeErr != nil {
					t.Fatal(closeErr)
				}
				assertThreadConfigJSON(t, reviewerReplies(t, fixture)[`"request-t2"`], deniedReviewerResult)
			}
			if calls.Load() != 1 || client.ProcessID() != 0 {
				t.Fatal("unexpected extra callback or surviving process")
			}
		})
	}
}

func waitReviewerEvent(t *testing.T, ctx context.Context, events <-chan ThreadEventEnvelope, method string) {
	t.Helper()
	for {
		select {
		case msg, ok := <-events:
			if !ok || msg.Err != nil {
				t.Fatalf("waiting for %s: subscription closed (%v)", method, msg.Err)
			}
			if msg.Event.EventMethod() == method {
				return
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
