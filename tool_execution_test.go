package codex

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestClient_ThreadRun_ToolExecutionMetadata(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const command = `{"type":"commandExecution","id":"cmd","command":"fixture","cwd":"/tmp","commandActions":[],"pluginId":"p","scriptPath":"bin/tool","status":"completed"}`
	const call = `{"type":"mcpToolCall","id":"tool","server":"s","tool":"list","arguments":{},"environmentId":"env","pluginId":"q","readOnlyHint":false,"appContext":{"connectorId":"app","linkId":"link"},"status":"completed"}`

	requested := make(chan struct{})
	var work sync.WaitGroup
	t.Cleanup(work.Wait)
	client, peer := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		switch req.Method {
		case "thread/start":
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"thread":{"id":"T"}}`)}
		case "turn/start":
			close(requested)
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"turn":{"id":"U"}}`)}
		case "thread/items/list":
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{"data":[{"turnId":"U","item":` + command + `},{"turnId":"U","item":` + call + `}]}`)}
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
		peer.push(json.RawMessage(`{"method":"turn/started","params":{"threadId":"T","turnId":"U"}}`))
		for _, item := range []string{command, call} {
			started := strings.Replace(item, `"completed"`, `"inProgress"`, 1)
			peer.push(json.RawMessage(`{"method":"item/started","params":{"threadId":"T","turnId":"U","item":` + started + `}}`))
			peer.push(json.RawMessage(`{"method":"item/completed","params":{"threadId":"T","turnId":"U","item":` + item + `}}`))
		}
		peer.push(json.RawMessage(`{"method":"turn/completed","params":{"threadId":"T","turnId":"U","status":"completed"}}`))
	})
	turn, err := thread.Run(ctx, "run", nil)
	if err != nil {
		t.Fatal(err)
	}
	var started, completed []types.ThreadItem
	for _, event := range turn.Events {
		switch e := event.(type) {
		case *types.ItemStarted:
			started = append(started, e.Item)
		case *types.ItemCompleted:
			completed = append(completed, e.Item)
		}
	}
	assertToolExecutionMetadata(t, started, "inProgress")
	assertToolExecutionMetadata(t, completed, "completed")
	assertToolExecutionMetadata(t, turn.Items, "completed")

	// History exposes the original wire items, including attribution.
	page, err := client.ListThreadItemsPage(ctx, thread.ID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || string(page.Items[0].Item.Raw) != command || string(page.Items[1].Item.Raw) != call {
		t.Fatal("saved tool metadata changed")
	}
}

func assertToolExecutionMetadata(t *testing.T, items []types.ThreadItem, status string) {
	t.Helper()
	if len(items) != 2 {
		t.Fatalf("got %d items, want command and MCP call", len(items))
	}
	cmd, ok := items[0].(*types.CommandExecution)
	if !ok || cmd.Status != status || cmd.PluginID == nil || *cmd.PluginID != "p" || cmd.ScriptPath == nil || *cmd.ScriptPath != "bin/tool" {
		t.Errorf("missing %s plugin command metadata", status)
	}
	call, ok := items[1].(*types.MCPToolCall)
	if !ok || call.Status != status || call.EnvironmentID == nil || *call.EnvironmentID != "env" ||
		call.PluginID == nil || *call.PluginID != "q" || call.ReadOnlyHint == nil || *call.ReadOnlyHint ||
		call.AppContext == nil || call.AppContext.ConnectorID != "app" || call.AppContext.LinkID == nil || *call.AppContext.LinkID != "link" {
		t.Errorf("missing %s MCP call metadata", status)
	}
}
