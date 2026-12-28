package codex

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestClient_ThreadRun_FinalResponse(t *testing.T) {
	t.Parallel()
	const (
		answer      = `{"type":"agentMessage","id":"answer","text":"Approved plan","phase":"final_answer"}`
		revised     = `{"type":"agentMessage","id":"edit","text":"  Revised\n","phase":"final_answer"}`
		note        = `{"type":"agentMessage","id":"note","text":"Additional note","phase":"commentary"}`
		partial     = `{"type":"agentMessage","id":"part","text":"Draft","phase":"partial_answer"}`
		unknown     = `{"type":"agentMessage","id":"other","text":"Preview","phase":"future_phase"}`
		legacy      = `{"type":"agentMessage","id":"old","text":"Legacy"}`
		nullPhase   = `{"type":"agentMessage","id":"null","text":" Older peer ","phase":null}`
		blank       = `{"type":"agentMessage","id":"empty","text":"","phase":"final_answer"}`
		spaces      = `{"type":"agentMessage","id":"spaces","text":" \t","phase":"final_answer"}`
		legacyBlank = `{"type":"agentMessage","id":"newline","text":"\n"}`
		completed   = `{"method":"turn/completed","params":{"threadId":"T","turn":{"id":"U","rootTurnId":"U","status":"completed","items":[]}}}`
	)
	for _, tc := range []struct {
		name  string
		items []string
		want  string
	}{
		{"trailing commentary", []string{answer, note}, "Approved plan"},
		{"last nonblank final", []string{answer, revised, spaces, legacy, partial}, "  Revised\n"},
		{"legacy before blank final", []string{legacy, nullPhase, blank, unknown}, " Older peer "},
		{"missing phase", []string{nullPhase, legacy, legacyBlank}, "Legacy"},
		{"blank final takes precedence", []string{blank, spaces, legacyBlank}, " \t"},
		{"empty final takes precedence", []string{spaces, blank, legacyBlank}, ""},
		{"legacy blank only", []string{legacyBlank}, "\n"},
		{"commentary only", []string{note}, ""},
		{"partial only", []string{partial}, ""},
		{"unknown only", []string{unknown}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			turn, err := runResponseFixture(t, tc.items, completed)
			if err != nil {
				t.Fatal(err)
			}
			if turn.FinalResponse != tc.want {
				t.Errorf("FinalResponse = %q, want %q", turn.FinalResponse, tc.want)
			}
			if turn.ThreadID != "T" || turn.ID != "U" || turn.RootTurnID != "U" || turn.Status != "completed" {
				t.Fatalf("unexpected turn: %+v", turn)
			}
			if len(turn.Items) != len(tc.items) || len(turn.Events) != len(tc.items)+2 ||
				turn.Events[0].EventMethod() != "turn/started" || turn.Events[len(turn.Events)-1].EventMethod() != "turn/completed" {
				t.Fatalf("unexpected items or lifecycle events: %+v", turn)
			}
			for i, raw := range tc.items {
				var sent struct{ ID, Text, Phase string }
				if err := json.Unmarshal([]byte(raw), &sent); err != nil {
					t.Fatal(err)
				}
				event, ok := turn.Events[i+1].(*types.ItemCompleted)
				if !ok || event.ThreadID != "T" || event.TurnID != "U" || event.ItemID != sent.ID {
					t.Fatalf("unexpected item event %d: %+v", i, turn.Events[i+1])
				}
				for _, item := range []types.ThreadItem{turn.Items[i], event.Item} {
					msg, ok := item.(*types.AgentMessage)
					if !ok || msg.ID != sent.ID || msg.Text != sent.Text || msg.Phase != sent.Phase {
						t.Fatalf("message %d changed: %+v, sent %s", i, item, raw)
					}
				}
			}
		})
	}
}

func TestClient_ThreadRun_PartialAnswerOnFailure(t *testing.T) {
	t.Parallel()
	items := []string{`{"type":"agentMessage","id":"draft","text":"Draft","phase":"partial_answer"}`}
	turn, err := runResponseFixture(t, items, `{"method":"turn/failed","params":{"threadId":"T","turnId":"U","message":"failure"}}`)
	var rpc *types.RPCError
	if !errors.As(err, &rpc) || rpc.Message != "failure" || turn == nil || turn.Status != "failed" ||
		turn.FinalResponse != "" || len(turn.Items) != 1 || len(turn.Events) != 3 || turn.Events[2].EventMethod() != "turn/failed" {
		t.Fatalf("unexpected failure result: %+v, %v", turn, err)
	}
}

func runResponseFixture(t *testing.T, items []string, terminal string) (*Turn, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	requested := make(chan struct{})
	var work sync.WaitGroup
	t.Cleanup(work.Wait)
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		switch req.Method {
		case "thread/start":
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"T"}}`)}
		case "turn/start":
			close(requested)
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"U","rootTurnId":"U"}}`)}
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32601, Message: "unexpected request"}}
		}
	})
	thread, err := client.StartThread(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	work.Go(func() {
		select {
		case <-requested:
		case <-ctx.Done():
			return
		}
		peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"T","turn":{"id":"U","rootTurnId":"U","status":"inProgress","items":[]}}}`))
		for _, item := range items {
			peer.push(json.RawMessage(`{"method":"item/completed","params":{"threadId":"T","turnId":"U","item":` + item + `}}`))
		}
		// A late answer for a different turn must never compete with this one.
		peer.push(json.RawMessage(`{"method":"item/completed","params":{"threadId":"T","turnId":"other","item":{"type":"agentMessage","id":"foreign","text":"Unrelated","phase":"final_answer"}}}`))
		peer.push(json.RawMessage(terminal))
	})
	return thread.Run(ctx, "review", nil)
}
