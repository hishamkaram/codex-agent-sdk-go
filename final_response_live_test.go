//go:build integration

package codex

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Use the real app-server with a controlled local Responses stream. A live
// model cannot be relied on to emit commentary after a final answer.
func TestThreadRunFinalResponseNative0180(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	const stream = `event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"message","role":"assistant","id":"answer","phase":"final_answer","content":[{"type":"output_text","text":"Approved plan"}]}}

event: response.output_item.done
data: {"type":"response.output_item.done","item":{"type":"message","role":"assistant","id":"note","phase":"commentary","content":[{"type":"output_text","text":"Additional note"}]}}

event: response.completed
data: {"type":"response.completed","response":{"id":"reply"}}

`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request in disposable model fixture")
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if _, err := io.WriteString(w, stream); err != nil {
			t.Error("write local model response")
		}
	}))
	t.Cleanup(server.Close)
	client := liveReviewerClient(t, ctx, "CODEX_SDK_0180_CLI", "0.180.0", false, server.URL)
	thread, err := client.StartThread(ctx, nil)
	if err != nil {
		t.Fatalf("start thread: %T", err)
	}
	turn, err := thread.Run(ctx, "Review the example.", nil)
	if err != nil || turn.Status != "completed" {
		t.Fatalf("native turn did not complete: %T", err)
	}
	var messages []*types.AgentMessage
	for _, item := range turn.Items {
		if msg, ok := item.(*types.AgentMessage); ok {
			messages = append(messages, msg)
		}
	}
	if len(messages) != 2 || messages[0].Phase != "final_answer" || messages[0].Text != "Approved plan" ||
		messages[1].Phase != "commentary" || messages[1].Text != "Additional note" {
		t.Fatalf("expected the native answer and trailing commentary in order, got %d messages", len(messages))
	}
	if turn.FinalResponse != "Approved plan" {
		t.Fatal("trailing commentary displaced the final answer")
	}
}
