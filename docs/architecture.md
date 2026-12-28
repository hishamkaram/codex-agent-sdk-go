# Architecture

The root package, `codex`, keeps the public types and methods in files grouped
by API function. Client setup and public RPC error mapping live in
[client.go](../client.go). Public thread and turn methods live in
[thread.go](../thread.go) and [turn.go](../turn.go). The `types` package holds
public options, events and errors and imports no SDK internals.

- [transport](../internal/transport) owns CLI discovery, process lifecycle and
  stdio. It uses [jsonrpc](../internal/jsonrpc) for framing and request routing.
- [events](../internal/events) parses JSON-RPC notifications and provider
  requests into [types](../types) and encodes callback decisions.
- [session](../internal/session) owns connection readiness, the ordered dispatcher,
  shutdown, and dispatch of prepared thread lifecycle requests through registry
  updates. Its [approval owner](../internal/session/approval) captures file
  evidence and runs the callback and denial lanes.
- [finalresponse](../internal/finalresponse) selects answer text from the
  completed items that `Thread.Run` receives. Each run owns its selection.
- [threadexec](../internal/threadexec) owns the canonical thread registry, execution records, and operation lifetimes.
- [threadconfig](../internal/threadconfig) builds thread and turn requests and
  checks sandbox, approval, workspace, reviewer and tier settings in thread replies.
- [commands](../internal/commands) owns provider command payloads, reply decoding,
  and command-specific pagination.
- [threadhistory](../internal/threadhistory) owns persisted history request and
  reply shapes, history errors, and message projection.
- [workspace](../internal/workspace) owns local Git and `AGENTS.md` I/O.
- [runtimeprobe](../internal/runtimeprobe) reads CLI help and checks provider schemas.
- [hookbridge](../internal/hookbridge) owns hook installation and the socket protocol shared
  by the client and the [hook shim](../cmd/codex-sdk-hook-shim).
- [log](../internal/log) wraps injected zap loggers for SDK packages.

The root [subscription sink](../subscriptions.go) maps session events and
gaps to public values. Each stream family has its own [bounded registry](../internal/subscription/registry.go)
that owns queue membership, delivery and closure. Session publishes
synchronously, and enrollment shares Session's readiness lock. Internal
packages depend on values in `types` and on the lower-level packages above.
The root projects internal results into public types.

## Change map

Run focused Go checks from the repository root with `GOWORK=off`. The examples
and guides in the map show the corresponding public use cases.

| Task | Owner, state and boundary | Focused checks and consumers |
| --- | --- | --- |
| Connect, close, route or subscribe | [Session](../internal/session/session.go) owns connection attempts and teardown. Its [dispatcher](../internal/session/dispatch.go) applies ordered messages and delivers events to the public [subscription sink](../subscriptions.go). | [Checks](#client-lifecycle-and-subscriptions). See the [streaming example](../examples/streaming/main.go). |
| Start, resume, fork, run, or control a thread | [The thread registry](../internal/threadexec/registry.go) owns one [execution record](../internal/threadexec/record.go) per canonical provider thread ID. Handles share admission and lifecycle evidence. Stream readers own bounded consumption. [Thread commands](../thread.go) use the same handle, and [background terminal controls](../internal/commands/terminals.go) send exact provider IDs through the Client's RPC session. | [Checks](#threads-and-turn-controls). See [commands](commands.md), the [fork example](../examples/fork/main.go) and [MCP example](../examples/with_mcp/main.go). |
| Frame, correlate, parse or reply | [LineWriter](../internal/jsonrpc/framing.go) owns frame serialization. [Demux](../internal/jsonrpc/demux.go) owns pending requests by ID. [Approval parsing and encoding](../internal/events/approvals.go) are protocol translations. The ordered dispatcher captures file-approval context. The [approval owner](../internal/session/approval/worker.go) runs callbacks and replies on the matching request ID. | [Checks](#framing-and-approvals). See [wire protocol](wire-protocol.md), [approvals](approvals.md) and the [approval example](../examples/with_approvals/main.go). |
| Change a public event, option, usage counter, error, or history record | [types](../types) defines the public values. [The parser](../internal/events/parser.go) maps notifications and preserves unknown shapes. [Usage parsing](../internal/events/parser_lifecycle.go) reads provider snapshots. Thread.Run assembles the buffered result ([turn.go](../turn.go)), and [history](../internal/threadhistory) reads persisted records by RPC. | [Checks](#public-types-and-history). See the [wire protocol guide](wire-protocol.md) and [streaming example](../examples/streaming/main.go). |
| Change executable discovery, spawn, environment, or optional capability detection | [transport](../internal/transport) owns executable resolution, child environment, pipes and reaping. [Runtime probes](../internal/runtimeprobe) validate schemas, parse CLI help, and apply supplied provider requirements. A CLI version alone cannot prove support. | [Checks](#transport-and-capability-probes). See [runtime prerequisites](../README.md#prerequisites) and [commands](commands.md). |
| Change runtime hook configuration or execution | [Hook installation](../internal/hookbridge/installation.go) owns generated config, backups, and cleanup. The [listener](../internal/hookbridge/listener.go) owns its socket and serves the shim. Close stops the app-server before tearing down the listener and removing or restoring the config. | [Checks](#runtime-hooks). See [hooks](hooks.md) and the [hooks example](../examples/with_hooks/main.go). |
| Change provider commands or local workspace helpers | [Commands](../internal/commands) builds method-specific requests and decodes replies. [Workspace](../internal/workspace) runs local Git and writes `AGENTS.md`. The public methods compose these owners. | `go test -race -short ./internal/commands ./internal/workspace`. |
| Validate a behavior or update its guidance | The owning package keeps deterministic regression tests. Root-level [fake peer tests](../flow_test.go) exercise public flows and wire requests together. [Integration tests](../tests) cover real CLI boundaries. The consumer-facing example and guide follow the API or wire behavior. | Start with the owning row's focused tests, use `make examples` for changed examples, and finish with `make verify`. See [contributing](../CONTRIBUTING.md) for optional schema and live checks. |

### Focused checks

#### Client lifecycle and subscriptions

```bash
go test -race -short ./internal/session/...
go test -race -short . -run 'Test(Client_.*Connect|Client_Close|SubscribeThreadEvents|SubscribeModelListChanges|ModelListChange)'
```

#### Threads and turn controls

```bash
go test -race -short ./internal/threadexec ./internal/threadconfig
go test -race -short . -run TestThreadPolicy
go test -race -short . -run 'Test(Client_StartThreadAndRun|Thread_Interrupt|Thread_ActiveTurnID|BuildThreadStartParams|TerminateBackgroundTerminalAndInterruptThreadTurn)'
```

#### Framing and approvals

```bash
go test -race -short ./internal/jsonrpc ./internal/events
go test -race -short . -run 'TestClient_ApprovalCallback|TestFileApprovalOrderedDispatch'
```

#### Public types and history

```bash
go test -race -short ./types ./internal/events ./internal/threadhistory
go test -race -short . -run 'TestClient_ThreadRun|TestReadThreadAndMessages|TestListThreadsPage|TestListThreadTurnsPage|TestListThreadItemsPage|TestThreadRollback'
```

#### Transport and capability probes

```bash
go test -race -short ./internal/transport ./internal/runtimeprobe
go test -race -short . -run 'TestDiscoverRuntime(Features|Controls)'
```

#### Runtime hooks

```bash
go test -race -short ./internal/hookbridge ./cmd/codex-sdk-hook-shim
go test -race -short . -run 'TestConflictingUserHookHome|TestUserHomeHookConfigPinned'
```

## Boundaries and known gaps

The [parity tracker](https://github.com/hishamkaram/codex-agent-sdk-go/issues/57)
owns the behavior backlog. Preserve these distinctions when changing its
affected paths.

- **Cancellation.** The Connect context bounds initialization. The Client
  owns subprocess lifetime after the handshake. Each turn context bounds
  local consumption and can trigger targeted interruption of an owned turn.
  See [turn execution](#turn-execution) for ownership and reuse.
- **Approvals.** Keep the ordered path from file notifications to callback and
  preserve correlation to the original request ID. The shared encoder selects
  the wire response from the request method and validates the callback decision.
- **Thread options.** The [thread config builder](../internal/threadconfig/config.go)
  combines defaults and per-call options into a fresh request. Start and fork
  share MCP and workspace-write configuration. Only a fresh start can
  request the [project trust guard](thread-options.md#preventing-implicit-project-trust).
  The Client requires [connected schema proof](../internal/runtimeprobe/project_trust.go)
  before dispatch. Resume uses only its supported
  overrides so the server can restore saved workspace-write policy. The
  [workspace check](../internal/threadconfig/workspace_write.go) always verifies
  explicit roots and network access. The [creation policy check](../internal/threadconfig/policy.go)
  optionally verifies sandbox mode and approval policy. For all three methods,
  the [settings check](../internal/threadconfig/settings.go) verifies explicit
  reviewer and tier choices and captures the provider's policy before
  registration. Each handle returns defensive copies of that snapshot.
  A rejected resume still reconciles observed activity with the execution
  registry. Fork identifies the parent
  with `threadId` and registers the child under its own ID. See
  [thread configuration](thread-options.md).
- **Usage.** Streaming usage preserves provider snapshots. The ordered
  [usage ledger](../internal/threadexec/usage.go) measures buffered usage from matching
  terminal evidence and tracks provider cache reads and writes independently.
- **Launch options.** Transport resolves the child environment once for each
  connection and its CLI probes. Overlay is the default, and replacement uses
  a caller allowlist. Session binds experimental proofs to the connected executable and handshake. See [launch options](launch-options.md).

## Choosing a package

Use the package that owns the invariant. Thread execution owns admission, usage,
and local consumption. Request configuration and runtime probes own their
validation rules. Session composes the ordered notification and RPC paths. The
client projects results and errors into the public types. Provider wire IDs remain exact on requests
and errors even when handles share one canonical execution record.

## Persisted history and hook configuration

Codex app-server owns persisted thread and turn history. All SDK history
access goes through app-server RPCs. Local thread handles route activity for
connected callers.

Read-only history APIs:

- `Client.ListThreads(ctx)` returns the first `thread/list` page for
  backward-compatible callers.
- `Client.ListThreadsPage(ctx, opts)` exposes app-server pagination and
  filters (`limit`, `cursor`, archived, cwd, search, sorting, source, and
  provider filters).
- `Client.ListThreadTurnsPage(ctx, threadID, opts)` reads one
  [page of turns](wire-protocol.md#reading-one-page-of-turns) via
  `thread/turns/list`. It can include an in-progress turn. Rollback shares
  the request shape and separately checks terminal status, count, unique
  IDs and cursor progress before any revert.
- `Client.ListThreadItemsPage(ctx, threadID, opts)` reads one
  [page of items](wire-protocol.md#reading-one-page-of-items) across the
  thread or within a single turn via `thread/items/list`. A named item
  anchor requires a turn ID and excludes that item.
- `Client.ReadThread(ctx, threadID, opts)` calls `thread/read` and requests
  the entire saved history when `IncludeTurns` is true. For paginated
  threads Codex deprecates full hydration. Use metadata and explicit turn
  or item pages instead.
- `Client.GetThreadMessages(ctx, threadID, opts)` reads that full history
  before applying offset and limit locally to user and assistant messages.
- Thread, turn, item, and list records keep raw JSON for schema drift.

Mutating / turn-consuming APIs:

- `StartThread`, `ResumeThread`, `ForkThread`, `ArchiveThread`, and
  thread command methods mutate app-server state.
- `Thread.Run` and `Thread.RunStreamed` call `turn/start` and consume
  model turns.
- History reads never call `thread/resume`, `thread/start`, or
  `turn/start`.

Provider files touched:

- Normal history reads touch no provider files directly.
- `WithHookCallback` writes generated `hooks.json` into an isolated
  temporary `CODEX_HOME` by default.
- `HookConfigModeUserHome` is the explicit opt-in mode that backs up and
  temporarily writes user `~/.codex/hooks.json`.

Drift guard:

- The vendored app-server schema covers `thread/read`,
  paged/filterable `thread/list`, `thread/turns/list`, `thread/items/list`,
  and turn item shapes. Tests parse mock
  JSON-RPC fixtures and preserve raw fields so new app-server keys do not
  become data loss.

## The dispatcher

The app-server preserves input order from file lifecycle notifications
through approval-context capture. Client dispatch records turn lifecycle and
usage before publishing to subscribers. One bounded FIFO approval worker
invokes callbacks independently of that dispatcher. A second bounded lane
handles non-accepting overflow replies. Shutdown cancels and joins both workers
within the caller's `Close` context.

Subscription registration checks readiness and inserts under the session
lifecycle lock. Source loss changes readiness under that lock before it fails
current subscribers. Undecodable frames end both subscription families.
A parse gap ends only the affected family and leaves enrollment available.
[Model list changes](commands.md#model-list-changes) have no thread identity.
The dispatcher routes them before processing thread or approval evidence.
Intentional shutdown closes queues cleanly.

Active operation streams have a 256-event queue with matching terminal
evidence retained separately. Client-wide subscriptions have independent
buffers. Each queue reserves one extra slot for a terminal gap. Overflow
ends only that subscription. Cancellation removes the queue under the
same registry lock that protects delivery and closure.

[Isolated reviewer](thread-options.md#isolated-reviewer) starts use a
separate [request and readback](../internal/threadconfig/reviewer.go).
The session registers only a fresh, verified ID. Its handle keeps an immutable
function table. The execution record grants callbacks to a dispatched text
turn and revokes them on cancellation, lost ownership, start rejection,
a matching terminal event or close. An unresolved start can still block
the next turn after the callback grant has ended.
The ordered dispatcher captures that exact thread and turn binding before
queuing the call. [Reviewer callbacks](../internal/session/approval/reviewer.go)
reuse the bounded worker, denial lane and serialized reply writer.

## Turn execution

A `Client` serializes runs, inline reviews, and compaction by provider thread
ID across handles. Calls wait cancellably behind SDK-owned work. Before the
serialized writer sends a reserved request, it rechecks observed provider
activity and lifecycle messages received for that thread. Queued activity
rejects the write until the dispatcher applies it. Valid UUID spellings
share one execution record without changing the caller's wire ID. Canceling a
run closes its local stream. The SDK asks the provider to interrupt the exact
turn after correlating the reply with a fresh root start on a thread created
by this Client. The same server reply can describe work steered onto an
existing turn, so a reply alone supplies no ownership proof. A transport or
decoding gap can invalidate ownership. The SDK logs unconfirmed cleanup and
keeps admission blocked until it can correlate completion. Ordered idle status
can resolve an external-only fence. A fresh idle resume reply that names the
same thread can also resolve that fence after the dispatcher applies earlier
wire messages. Newer activity preserves the fence. A canceled SDK operation
still requires matching terminal evidence.

Approved-plan preparation reserves the destination in that same execution
record until the reply. Preparation has no turn ownership or usage accounting.
An ambiguous response leaves the destination fenced and callers can choose a
fresh thread. The connected runtime owns the per-capability schema proof.

The five-second reconciliation window bounds the cleanup RPC and the next
call's admission wait. A matching terminal event releases the reservation.
Until then, ambiguous or unconfirmed work can cause
`ErrThreadExecutionUnconfirmed`. An interrupt acknowledgement is receipt
evidence. The matching terminal event is termination evidence. Use a
client-wide subscription to observe provider completion after local
cancellation. Explicit `Thread.Interrupt` is available when the caller knows
the active turn. A failed partial stdin frame closes the connection.

## Concurrency contract

| Call | Safe from multiple goroutines? |
|---|---|
| `Client.{StartThread, ResumeThread, ListThreads, ListThreadsPage, ListThreadTurnsPage, ListThreadItemsPage, ReadThread, GetThreadMessages, ForkThread, ArchiveThread}` | Yes |
| `Thread.Run` / `Thread.RunStreamed` on the SAME thread | Serialized by provider thread ID across handles |
| `Thread.Run` / `Thread.RunStreamed` on DIFFERENT threads of one Client | Yes — they share the dispatcher but have independent operation streams |
| `Thread.Interrupt` | Yes |
| `Client.SubscribeThreadEvents`, `Client.SubscribeModelListChanges` | Yes. Each subscription is FIFO and independently bounded. |
| `Client.{ListBackgroundTerminals, TerminateBackgroundTerminal, CleanBackgroundTerminals, InterruptThreadTurn}` | Yes |
| `Client.Close` | Yes (idempotent) |
| `ApprovalCallback` and `ReviewerCallback` invocation | Serialized together per Client — one request at a time |

LineWriter owns one cancellable slot for each complete stdin frame, including replies
to server requests.


## Shutdown

`Client.Close` cancels in-flight connection or dispatch work, closes the demux,
and marks handles and subscriptions closed. `AppServer.Close` signals EOF on
stdin and waits up to three seconds. It then sends `os.Interrupt` and waits up
to two seconds before killing and reaping the process. Cancellation shortens
the grace waits. The transport bounds stderr draining and includes the captured
tail in `ProcessError` when it reports an unexpected process exit. Hook resources
are torn down after the transport stops.

## Forward compatibility

These hierarchies preserve unrecognized payloads through `Unknown*` types.

| Hierarchy | Unknown type |
|---|---|
| `types.ThreadEvent` | `*types.UnknownEvent{Method, Params}` |
| `types.ThreadItem` | `*types.UnknownItem{Type, Raw}` |
| `types.ItemDelta` | `*types.UnknownDelta{Type, Raw}` |
| `types.ApprovalRequest` | `*types.UnknownApprovalRequest{Method, Params}` |

When codex introduces a new event/item/delta subtype in a future CLI
version, the SDK keeps working — users can type-switch on the Unknown
variant to get the raw payload. Unknown notifications also carry
best-effort thread/turn/item IDs when those fields are present, so
thread-scoped future events are still routed to the owning Thread.

Unit tests check the vendored schema against parser and route coverage.
Run `make check-schema-drift` to check the installed Codex CLI against that
coverage. Use independent request and response schemas for wire contract tests.
