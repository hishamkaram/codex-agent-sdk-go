package events

import (
	"encoding/json"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestParseEvent_ThreadStarted_NestedThreadID(t *testing.T) {
	t.Parallel()
	// Spike transcripts show thread/started with nested thread.id.
	n := jsonrpc.Notification{
		Method: "thread/started",
		Params: json.RawMessage(`{"thread":{"id":"T-abc"}}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	ts, ok := ev.(*types.ThreadStarted)
	if !ok {
		t.Fatalf("got %T", ev)
	}
	if ts.ThreadID != "T-abc" {
		t.Fatalf("ThreadID = %q", ts.ThreadID)
	}
	if ts.EventMethod() != "thread/started" {
		t.Fatalf("EventMethod = %q", ts.EventMethod())
	}
}

func TestParseEvent_ThreadStarted_FlatThreadID(t *testing.T) {
	t.Parallel()
	// Alternate shape: flat threadId field.
	n := jsonrpc.Notification{
		Method: "thread/started",
		Params: json.RawMessage(`{"threadId":"T-flat"}`),
	}
	ev, _ := ParseEvent(n)
	ts := ev.(*types.ThreadStarted)
	if ts.ThreadID != "T-flat" {
		t.Fatalf("ThreadID = %q", ts.ThreadID)
	}
}

func TestParseEvent_MCPNotificationsPreserveOptionalThreadID(t *testing.T) {
	t.Parallel()

	oauthEvent, err := ParseEvent(jsonrpc.Notification{
		Method: "mcpServer/oauthLogin/completed",
		Params: json.RawMessage(`{"name":"docs","success":true,"threadId":"thread-1"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	oauth := oauthEvent.(*types.MCPServerOAuthLoginCompleted)
	if oauth.ThreadID == nil || *oauth.ThreadID != "thread-1" {
		t.Fatalf("OAuth ThreadID = %#v, want thread-1", oauth.ThreadID)
	}

	statusEvent, err := ParseEvent(jsonrpc.Notification{
		Method: "mcpServer/startupStatus/updated",
		Params: json.RawMessage(`{"name":"docs","status":"failed","failureReason":"reauthenticationRequired","threadId":"thread-2"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	status := statusEvent.(*types.MCPServerStartupStatusUpdated)
	if status.ThreadID == nil || *status.ThreadID != "thread-2" {
		t.Fatalf("status ThreadID = %#v, want thread-2", status.ThreadID)
	}
	if status.FailureReason == nil || *status.FailureReason != "reauthenticationRequired" {
		t.Fatalf("FailureReason = %#v, want reauthenticationRequired", status.FailureReason)
	}
}

func TestParseEvent_TurnStarted(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "turn/started",
		Params: json.RawMessage(`{"thread":{"id":"T1"},"turn":{"id":"U1"}}`),
	}
	ev, _ := ParseEvent(n)
	ts := ev.(*types.TurnStarted)
	if ts.ThreadID != "T1" || ts.TurnID != "U1" {
		t.Fatalf("%+v", ts)
	}
}

func TestParseEvent_TurnCompleted_NestedRealShape(t *testing.T) {
	t.Parallel()
	// Real wire shape captured from CLI 0.121.0: status is nested inside
	// turn.status, usage is NOT present on this event (usage flows via
	// thread/tokenUsage/updated).
	n := jsonrpc.Notification{
		Method: "turn/completed",
		Params: json.RawMessage(`{"threadId":"T","turn":{"id":"U","status":"success",` +
			`"startedAt":1776371820,"completedAt":1776371822,"durationMs":2194}}`),
	}
	ev, _ := ParseEvent(n)
	tc := ev.(*types.TurnCompleted)
	if tc.ThreadID != "T" || tc.TurnID != "U" || tc.Status != "success" {
		t.Fatalf("%+v", tc)
	}
}

func TestParseEvent_TurnCompleted_FailurePreservesError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		params json.RawMessage
	}{
		{
			name:   "nested",
			params: json.RawMessage(`{"threadId":"T","turn":{"id":"U","status":"failed","error":{"message":"quota exhausted"}}}`),
		},
		{
			name:   "flat fallback",
			params: json.RawMessage(`{"threadId":"T","turnId":"U","status":"failed","error":{"message":"quota exhausted"}}`),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev, err := ParseEvent(jsonrpc.Notification{Method: "turn/completed", Params: tc.params})
			if err != nil {
				t.Fatal(err)
			}
			completed, ok := ev.(*types.TurnCompleted)
			if !ok {
				t.Fatalf("event = %T, want *types.TurnCompleted", ev)
			}
			if completed.Error != "quota exhausted" {
				t.Fatalf("Error = %q, want quota exhausted", completed.Error)
			}
		})
	}
}

func TestParseEvent_TurnCompleted_FlatFallbackShape(t *testing.T) {
	t.Parallel()
	// Forward-compat: older/other CLI versions may use flat turnId +
	// flat status + flat usage.
	n := jsonrpc.Notification{
		Method: "turn/completed",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","status":"success",` +
			`"usage":{"inputTokens":100,"outputTokens":50,"cachedInputTokens":20}}`),
	}
	ev, _ := ParseEvent(n)
	tc := ev.(*types.TurnCompleted)
	if tc.Status != "success" || tc.Usage.InputTokens != 100 ||
		tc.Usage.OutputTokens != 50 || tc.Usage.CachedInputTokens != 20 {
		t.Fatalf("%+v", tc)
	}
}

func TestParseEvent_TurnFailed(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "turn/failed",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","code":"ERR_X","message":"boom"}`),
	}
	ev, _ := ParseEvent(n)
	tf := ev.(*types.TurnFailed)
	if tf.Code != "ERR_X" || tf.Message != "boom" {
		t.Fatalf("%+v", tf)
	}
}

func TestParseEvent_ItemStartedWithAgentMessage(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "item/started",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","itemId":"I-1",` +
			`"item":{"type":"agentMessage","text":"Hello"}}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	is := ev.(*types.ItemStarted)
	if is.ItemID != "I-1" {
		t.Fatalf("ItemID = %q", is.ItemID)
	}
	msg := is.Item.(*types.AgentMessage)
	if msg.Text != "Hello" {
		t.Fatalf("text = %q", msg.Text)
	}
}

func TestParseEvent_ItemCompletedWithCommandExecution(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "item/completed",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","itemId":"I-2",` +
			`"item":{"type":"commandExecution","command":"ls","exitCode":0,` +
			`"aggregatedOutput":"f\n","status":"success"}}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	ic := ev.(*types.ItemCompleted)
	cmd := ic.Item.(*types.CommandExecution)
	if cmd.Command != "ls" || cmd.ExitCode == nil || *cmd.ExitCode != 0 {
		t.Fatalf("%+v", cmd)
	}
	if cmd.AggregatedOutput != "f\n" {
		t.Fatalf("output = %q", cmd.AggregatedOutput)
	}
}

func TestParseEvent_ItemUpdatedWithDelta(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "item/updated",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","itemId":"I-1",` +
			`"delta":{"type":"agent_message_delta","text_chunk":" wo"}}`),
	}
	ev, _ := ParseEvent(n)
	iu := ev.(*types.ItemUpdated)
	d := iu.Delta.(*types.AgentMessageDelta)
	if d.TextChunk != " wo" {
		t.Fatalf("TextChunk = %q", d.TextChunk)
	}
}

func TestParseEvent_TokenUsageUpdated_RealShape(t *testing.T) {
	t.Parallel()
	// Real wire shape: tokenUsage.total (and .last) carry the running
	// snapshots. The SDK surfaces .total.
	n := jsonrpc.Notification{
		Method: "thread/tokenUsage/updated",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U",` +
			`"tokenUsage":{"total":{"totalTokens":12632,"inputTokens":12615,` +
			`"cachedInputTokens":4480,"outputTokens":17,"reasoningOutputTokens":10},` +
			`"last":{"totalTokens":120,"inputTokens":100,"outputTokens":20},` +
			`"modelContextWindow":258400}}`),
	}
	ev, _ := ParseEvent(n)
	tu := ev.(*types.TokenUsageUpdated)
	if tu.Usage.TotalTokens != 12632 || tu.Usage.InputTokens != 12615 ||
		tu.Usage.CachedInputTokens != 4480 || tu.Usage.OutputTokens != 17 ||
		tu.Usage.ReasoningOutputTokens != 10 {
		t.Fatalf("%+v", tu.Usage)
	}
	if tu.TotalUsage.TotalTokens != 12632 || tu.TotalUsage.InputTokens != 12615 ||
		tu.TotalUsage.CachedInputTokens != 4480 || tu.TotalUsage.OutputTokens != 17 ||
		tu.TotalUsage.ReasoningOutputTokens != 10 {
		t.Fatalf("TotalUsage = %+v", tu.TotalUsage)
	}
	if tu.LastUsage.TotalTokens != 120 || tu.LastUsage.InputTokens != 100 ||
		tu.LastUsage.OutputTokens != 20 {
		t.Fatalf("LastUsage = %+v", tu.LastUsage)
	}
	if tu.ModelContextWindow != 258400 {
		t.Fatalf("ModelContextWindow = %d, want 258400", tu.ModelContextWindow)
	}
}

func TestParseEvent_TokenUsageUpdated_FlatFallback(t *testing.T) {
	t.Parallel()
	// Forward-compat for flat usage shape.
	n := jsonrpc.Notification{
		Method: "thread/tokenUsage/updated",
		Params: json.RawMessage(`{"threadId":"T","usage":{"inputTokens":5,"outputTokens":2}}`),
	}
	ev, _ := ParseEvent(n)
	tu := ev.(*types.TokenUsageUpdated)
	if tu.Usage.InputTokens != 5 || tu.Usage.OutputTokens != 2 {
		t.Fatalf("%+v", tu.Usage)
	}
	if tu.LastUsage != (types.TokenUsage{}) {
		t.Fatalf("LastUsage = %+v, want zero for flat fallback", tu.LastUsage)
	}
	if tu.TotalUsage != (types.TokenUsage{}) {
		t.Fatalf("TotalUsage = %+v, want zero for flat fallback", tu.TotalUsage)
	}
	if tu.ModelContextWindow != 0 {
		t.Fatalf("ModelContextWindow = %d, want 0", tu.ModelContextWindow)
	}
}

func TestParseEvent_ContextCompacted(t *testing.T) {
	t.Parallel()
	// Real wire method: thread/compacted.
	n := jsonrpc.Notification{
		Method: "thread/compacted",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U"}`),
	}
	ev, _ := ParseEvent(n)
	cc := ev.(*types.ContextCompacted)
	if cc.ThreadID != "T" || cc.TurnID != "U" {
		t.Fatalf("%+v", cc)
	}
}

// TestParseEvent_ContextCompactedLegacy confirms the old v0.1.0
// "compaction_event" method still resolves to ContextCompacted.
func TestParseEvent_ContextCompactedLegacy(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "compaction_event",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U"}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	compacted, ok := ev.(*types.ContextCompacted)
	if !ok || compacted.EventMethod() != "thread/compacted" || compacted.ThreadID != "T" || compacted.TurnID != "U" {
		t.Fatalf("legacy compaction = %#v, want canonical thread/compacted for T/U", ev)
	}
}

func TestParseEvent_ErrorEvent(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "error",
		Params: json.RawMessage(`{"threadId":"T-error","turnId":"U-error","willRetry":true,"error":{"message":"connection lost","additionalDetails":"retrying","codexErrorInfo":{"httpConnectionFailed":{"httpStatusCode":502}}}}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	ee := ev.(*types.ErrorEvent)
	if ee.ThreadID != "T-error" || ee.TurnID != "U-error" || !ee.WillRetry || ee.Message != "connection lost" || ee.AdditionalDetails == nil || *ee.AdditionalDetails != "retrying" || len(ee.CodexErrorInfo) == 0 {
		t.Fatalf("%+v", ee)
	}
}

func TestParseEvent_ErrorEventLegacyFlatShape(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "error",
		Params: json.RawMessage(`{"code":"CTX_OVERFLOW","message":"too big","context":{"tokens":9000}}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	ee := ev.(*types.ErrorEvent)
	if ee.Code != "CTX_OVERFLOW" || ee.Message != "too big" || len(ee.Context) == 0 {
		t.Fatalf("%+v", ee)
	}
}

func TestParseEvent_UnknownMethodFallback(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "some/future/event",
		Params: json.RawMessage(`{"threadId":"T-future","turnId":"U-future","itemId":"I-future","foo":"bar"}`),
	}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	u, ok := ev.(*types.UnknownEvent)
	if !ok {
		t.Fatalf("got %T, want *UnknownEvent", ev)
	}
	if u.Method != "some/future/event" || u.EventMethod() != "some/future/event" {
		t.Fatalf("Method = %q", u.Method)
	}
	if string(u.Params) != `{"threadId":"T-future","turnId":"U-future","itemId":"I-future","foo":"bar"}` {
		t.Fatalf("Params not preserved: %q", u.Params)
	}
	if u.ThreadID != "T-future" || u.TurnID != "U-future" || u.ItemID != "I-future" {
		t.Fatalf("ids not extracted: %+v", u)
	}
}

func TestParseEvent_Codex0130Notifications(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		method string
		params string
		assert func(t *testing.T, ev types.ThreadEvent)
	}{
		{
			name:   "process output delta",
			method: "process/outputDelta",
			params: `{"processHandle":"p1","stream":"stdout","deltaBase64":"SGk=","capReached":false}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.ProcessOutputDelta)
				if got.ProcessHandle != "p1" || got.Stream != "stdout" || got.DeltaBase64 != "SGk=" {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name:   "process exited",
			method: "process/exited",
			params: `{"processHandle":"p1","exitCode":7,"stdout":"","stdoutCapReached":false,"stderr":"bad","stderrCapReached":true}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.ProcessExited)
				if got.ExitCode != 7 || got.Stderr != "bad" || !got.StderrCapReached {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name:   "file patch updated",
			method: "item/fileChange/patchUpdated",
			params: `{"threadId":"T","turnId":"U","itemId":"I","changes":[{"path":"a.txt","diff":"+x","kind":{"type":"add"}}]}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.FileChangePatchUpdated)
				if got.ThreadID != "T" || got.ItemID != "I" || len(got.Changes) == 0 {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name:   "thread goal updated",
			method: "thread/goal/updated",
			params: `{"threadId":"T","turnId":"U","goal":{"threadId":"T","objective":"ship","status":"active","tokensUsed":1,"timeUsedSeconds":2,"createdAt":3,"updatedAt":4}}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.ThreadGoalUpdated)
				if got.ThreadID != "T" || got.TurnID == nil || len(got.Goal) == 0 {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name:   "thread settings updated",
			method: "thread/settings/updated",
			params: `{"threadId":"T","threadSettings":{"approvalPolicy":{"type":"unlessTrusted"},"sandbox":{"mode":"workspace-write"}}}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.ThreadSettingsUpdated)
				if got.ThreadID != "T" || len(got.ThreadSettings) == 0 {
					t.Fatalf("%+v", got)
				}
				var settings map[string]json.RawMessage
				if err := json.Unmarshal(got.ThreadSettings, &settings); err != nil {
					t.Fatalf("ThreadSettings json: %v", err)
				}
				if _, ok := settings["approvalPolicy"]; !ok {
					t.Fatalf("ThreadSettings = %s, want approvalPolicy", got.ThreadSettings)
				}
			},
		},
		{
			name:   "turn moderation metadata",
			method: "turn/moderationMetadata",
			params: `{"threadId":"T","turnId":"U","metadata":{"flagged":false,"categories":{"violence":0}}}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.TurnModerationMetadata)
				if got.ThreadID != "T" || got.TurnID != "U" || len(got.Metadata) == 0 {
					t.Fatalf("%+v", got)
				}
				var metadata map[string]json.RawMessage
				if err := json.Unmarshal(got.Metadata, &metadata); err != nil {
					t.Fatalf("Metadata json: %v", err)
				}
				if _, ok := metadata["categories"]; !ok {
					t.Fatalf("Metadata = %s, want categories", got.Metadata)
				}
			},
		},
		{
			name:   "guardian warning",
			method: "guardianWarning",
			params: `{"threadId":"T","message":"careful"}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				got := ev.(*types.GuardianWarning)
				if got.ThreadID != "T" || got.Message != "careful" {
					t.Fatalf("%+v", got)
				}
			},
		},
		{
			name:   "external agent config import completed",
			method: "externalAgentConfig/import/completed",
			params: `{}`,
			assert: func(t *testing.T, ev types.ThreadEvent) {
				if _, ok := ev.(*types.ExternalAgentConfigImportCompleted); !ok {
					t.Fatalf("got %T", ev)
				}
			},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ev, err := ParseEvent(jsonrpc.Notification{
				Method: c.method,
				Params: json.RawMessage(c.params),
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := ev.(*types.UnknownEvent); ok {
				t.Fatalf("%s parsed as UnknownEvent", c.method)
			}
			c.assert(t, ev)
		})
	}
}

func TestParseEvent_ItemStartedMissingItemIsError(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "item/started",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","itemId":"I"}`),
	}
	_, err := ParseEvent(n)
	if err == nil {
		t.Fatal("expected error for missing item field")
	}
	if !types.IsMessageParseError(err) {
		t.Fatalf("expected MessageParseError, got %T", err)
	}
}

func TestParseEvent_Codex01441NotificationsAreTyped(t *testing.T) {
	t.Parallel()

	cases := []struct {
		method string
		params string
	}{
		{
			method: "externalAgentConfig/import/progress",
			params: `{"importId":"import-1","itemTypeResults":[]}`,
		},
		{
			method: "model/safetyBuffering/updated",
			params: `{"threadId":"thread-1","turnId":"turn-1","model":"gpt-5","reasons":[],"showBufferingUi":true,"useCases":[]}`,
		},
		{
			method: "thread/deleted",
			params: `{"threadId":"thread-1"}`,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.method, func(t *testing.T) {
			t.Parallel()
			ev, err := ParseEvent(jsonrpc.Notification{
				Method: tc.method,
				Params: json.RawMessage(tc.params),
			})
			if err != nil {
				t.Fatal(err)
			}
			if _, unknown := ev.(*types.UnknownEvent); unknown {
				t.Fatalf("%s parsed as UnknownEvent", tc.method)
			}
			if ev.EventMethod() != tc.method {
				t.Fatalf("EventMethod() = %q, want %q", ev.EventMethod(), tc.method)
			}
			switch got := ev.(type) {
			case *types.ExternalAgentConfigImportProgress:
				if got.ImportID != "import-1" || string(got.ItemTypeResults) != "[]" {
					t.Fatalf("progress = %+v", got)
				}
			case *types.ModelSafetyBufferingUpdated:
				if got.ThreadID != "thread-1" || got.TurnID != "turn-1" || !got.ShowBufferingUI {
					t.Fatalf("safety buffering = %+v", got)
				}
			case *types.ThreadDeleted:
				if got.ThreadID != "thread-1" {
					t.Fatalf("thread deleted = %+v", got)
				}
			default:
				t.Fatalf("unexpected event type %T", ev)
			}
		})
	}
}

func TestParseEvent_ItemUpdatedMissingDeltaIsError(t *testing.T) {
	t.Parallel()
	n := jsonrpc.Notification{
		Method: "item/updated",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U","itemId":"I"}`),
	}
	_, err := ParseEvent(n)
	if err == nil {
		t.Fatal("expected error for missing delta field")
	}
}

func TestParseEvent_EmptyParamsIsOK(t *testing.T) {
	t.Parallel()
	// For thread/started with empty params we still get a valid event (no
	// thread ID) — the spec is permissive for notifications without a
	// payload.
	n := jsonrpc.Notification{Method: "thread/started", Params: nil}
	ev, err := ParseEvent(n)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ev.(*types.ThreadStarted); !ok {
		t.Fatalf("got %T", ev)
	}
}

func TestParseEvent_ItemEnvelopeFallbackToInnerID(t *testing.T) {
	t.Parallel()
	// When the outer envelope has no itemId but the inner item has .id, the
	// parser uses the inner id.
	n := jsonrpc.Notification{
		Method: "item/started",
		Params: json.RawMessage(`{"threadId":"T","turnId":"U",` +
			`"item":{"id":"inner-id","type":"agentMessage","text":"X"}}`),
	}
	ev, _ := ParseEvent(n)
	is := ev.(*types.ItemStarted)
	if is.ItemID != "inner-id" {
		t.Fatalf("ItemID = %q, want inner-id", is.ItemID)
	}
}

func TestParseEvent_TurnAttribution(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, params, root, client string
	}{
		{"nested", `{"threadId":"T","turn":{"id":"worker","rootTurnId":"origin","clientTurnId":"corr","status":"failed","error":{"message":"failure"},"items":[]},"usage":{"inputTokens":4}}`, "origin", "corr"},
		{"flat", `{"threadId":"T","turnId":"worker","rootTurnId":"origin","clientTurnId":"corr","status":"failed","error":{"message":"failure"},"usage":{"inputTokens":4}}`, "origin", "corr"},
		{"null", `{"threadId":"T","turn":{"id":"worker","rootTurnId":null,"clientTurnId":null,"status":"failed","error":{"message":"failure"},"items":[]},"usage":{"inputTokens":4}}`, "", ""},
		{"absent", `{"threadId":"T","turnId":"worker","status":"failed","error":{"message":"failure"},"usage":{"inputTokens":4}}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			start, err := ParseEvent(jsonrpc.Notification{Method: "turn/started", Params: json.RawMessage(tc.params)})
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := start.(*types.TurnStarted); !ok || got.ThreadID != "T" || got.TurnID != "worker" || got.RootTurnID != tc.root || got.ClientTurnID != tc.client {
				t.Errorf("started = %+v", start)
			}
			end, err := ParseEvent(jsonrpc.Notification{Method: "turn/completed", Params: json.RawMessage(tc.params)})
			if err != nil {
				t.Fatal(err)
			}
			got, ok := end.(*types.TurnCompleted)
			if !ok || got.ThreadID != "T" || got.TurnID != "worker" || got.RootTurnID != tc.root || got.ClientTurnID != tc.client ||
				got.Status != "failed" || got.Error != "failure" || !got.UsagePresent || got.Usage.InputTokens != 4 {
				t.Errorf("completed = %+v", end)
			}
		})
	}
}
