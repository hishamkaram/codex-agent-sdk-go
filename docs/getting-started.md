# Getting Started

## Install

```bash
go get github.com/hishamkaram/codex-agent-sdk-go
```

Requires:
- Go at or above the minimum declared by the `go` directive in [go.mod](../go.mod)
- Codex CLI 0.144.1 is the compatibility floor. The SDK checks its current
  [wire schema baseline](wire-protocol.md#references) against Codex 0.171.0.
  Optional child-agent and background-terminal controls are discovered from
  the installed CLI schemas and are never enabled from the version alone.
  - `npm install -g @openai/codex` — or Homebrew, per your OS.
- Authentication: one of
  - `OPENAI_API_KEY=sk-…` in the environment (pay-per-token), or
  - `~/.codex/auth.json` populated via `codex login` (ChatGPT Plus/Pro).
  - If both are set, the API key wins. Document this to your users to
    prevent surprise billing.

## Minimal query

```go
package main

import (
    "context"
    "fmt"
    "log"

    codex "github.com/hishamkaram/codex-agent-sdk-go"
    "github.com/hishamkaram/codex-agent-sdk-go/types"
)

func main() {
    ctx := context.Background()
    events, err := codex.Query(ctx, "Reply with exactly: OK",
        types.NewCodexOptions())
    if err != nil {
        log.Fatal(err)
    }
    for ev := range events {
        if c, ok := ev.(*types.ItemCompleted); ok {
            if msg, ok := c.Item.(*types.AgentMessage); ok {
                fmt.Println(msg.Text)
            }
        }
    }
}
```

`Query` spawns a fresh `codex app-server` subprocess, runs one turn, and
closes the subprocess after the event channel drains. For multi-turn
work, use `NewClient` + `StartThread`.

## Multi-turn

```go
client, err := codex.NewClient(ctx, types.NewCodexOptions())
if err != nil { log.Fatal(err) }
if err := client.Connect(ctx); err != nil { log.Fatal(err) }
defer client.Close(context.Background())

thread, err := client.StartThread(ctx, nil)
if err != nil { log.Fatal(err) }

turn1, _ := thread.Run(ctx, "What's 2+2?", nil)
fmt.Println(turn1.FinalResponse)

turn2, _ := thread.Run(ctx, "Now multiply by 5.", nil)
fmt.Println(turn2.FinalResponse)
```

`Thread.Run` buffers the turn. Check its error and the turn status before
using `FinalResponse`. A later progress note leaves the final answer intact.
See [how the SDK selects an answer](wire-protocol.md#buffered-final-response).
For streaming deltas, use `Thread.RunStreamed`.

Provider-created child threads do not have an SDK `Thread` handle. Subscribe
with `Client.SubscribeThreadEvents` to receive their typed activity and output,
and use the envelope's `ThreadID` when invoking the low-level
`Client.InterruptThreadTurn` request. Check `DiscoverRuntimeFeatures` before
using child interruption or experimental background-terminal methods. RPC
acceptance is not terminal lifecycle: wait for correlated events or a fresh
terminal inventory, and do not expose child interruption as delegated-agent
Stop unless the spawning parent's wait is also proven to end.

## Streaming

```go
events, err := thread.RunStreamed(ctx, "Tell me a short story.", nil)
if err != nil { log.Fatal(err) }
for ev := range events {
    if u, ok := ev.(*types.ItemUpdated); ok {
        if d, ok := u.Delta.(*types.AgentMessageDelta); ok {
            fmt.Print(d.TextChunk)  // chunks arrive as the model generates
        }
    }
}
```

## Resume across process restarts

```go
// First process: start a thread, save its ID somewhere durable.
thread, _ := client.StartThread(ctx, nil)
persist(thread.ID())

// Later, in a fresh process:
client2, _ := codex.NewClient(ctx, types.NewCodexOptions())
client2.Connect(ctx)
resumed, err := client2.ResumeThread(ctx, persistedID,
    &types.ResumeOptions{Cwd: "/my/project"})
// resumed now continues the original conversation
```

The server reads the rollout file at
`~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl` to reconstruct history.

## Approval callbacks

The Codex server asks for approval before running commands or editing
files outside the sandbox. Register a callback via
`WithApprovalCallback`:

```go
opts := types.NewCodexOptions().
    WithSandbox(types.SandboxWorkspaceWrite).
    WithApprovalPolicy(types.ApprovalUntrusted).
    WithApprovalCallback(func(_ context.Context, req types.ApprovalRequest) types.ApprovalDecision {
        command, ok := req.(*types.CommandExecutionApprovalRequest)
        if !ok || command.Kind != types.CommandApprovalCommand ||
            command.EnvironmentID != nil || command.NetworkApprovalContext != nil {
            return types.ApprovalDeny{Reason: "approval context requires separate review"}
        }
        return types.ApprovalDeny{Reason: "command requires explicit approval"}
    })
```

If no callback is registered, the SDK defaults to deny — safer than
silent auto-approve. See `docs/approvals.md` for the full flow.

## Examples

Eight runnable examples live under `examples/` — see each directory's
`main.go` for the pattern:

- `simple_query`     — one-shot Query
- `streaming`        — multi-turn + delta streaming
- `resume`           — persistent thread across restarts
- `fork`             — branch from an existing thread
- `with_approvals`   — command/file approval callback
- `with_mcp`         — MCP server registration (stdio + HTTP)
- `with_hooks`       — observe hook events from configured hooks
- `structured_output` — JSON-schema-constrained final response

## Next steps

- `docs/architecture.md` — how the SDK layers compose
- `docs/wire-protocol.md` — JSON-RPC method reference
- `docs/approvals.md` — approval-request taxonomy
