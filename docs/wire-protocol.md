# Wire Protocol Reference

The SDK speaks JSON-RPC 2.0 to `codex app-server` over stdio. This doc
lists the methods the SDK knows about and documents observed wire
quirks.

## Framing

- Line-delimited JSON, LF terminator.
- `"jsonrpc":"2.0"` field is OMITTED on both directions. The server
  tolerates its absence; omitting saves bytes and matches the upstream
  Python SDK.
- SDK read buffer defaults to 8 MiB and has a 2 MiB minimum. User input cap is 1 MiB;
  envelope overhead pushes some notifications past that.

## Three frame classes

Every inbound line classifies into one of three shapes:

| Shape | Meaning | Example |
|---|---|---|
| `{id, method, params}` | server-initiated request — client MUST respond with matching id | `{"id":99,"method":"item/commandExecution/requestApproval","params":{...}}` |
| `{method, params}` (no `id`) | notification | `{"method":"turn/started","params":{...}}` |
| `{id, result}` or `{id, error}` | response to a client-initiated request | `{"id":1,"result":{"thread":{"id":"..."}}}` |

The demux dispatches each class to the correct channel. See
`internal/jsonrpc/demux.go`.

## Client-initiated methods

The SDK sends these requests. Response shapes are best-effort —
field names preferred in this order: flat > nested.

| Method | Params | Response carries | SDK caller |
|---|---|---|---|
| `initialize` | `{clientInfo:{name,version,title?},capabilities:{experimentalApi,optOutNotificationMethods?}}` | `{userAgent,codexHome,platformFamily,platformOs}` | `Client.Connect` |
| `initialized` (notification) | none | — | `Client.Connect` |
| `thread/start` | `{cwd?,disableImplicitProjectTrust?,model?,sandbox?,approvalPolicy?,approvalsReviewer?,serviceTier?,config?,threadSource?}` | `{thread:{id,…},model,cwd,sandbox,approvalPolicy,approvalsReviewer,serviceTier}` | `Client.StartThread` |
| `thread/start` (isolated, experimental) | `{isolatedDynamicTools:true,ephemeral:true,environments:[],baseInstructions,developerInstructions,dynamicTools,model?,sandbox?,approvalPolicy?}` | `{isolatedDynamicTools:true,thread:{id,ephemeral:true,…},…}` | [`Client.StartIsolatedReviewer`](thread-options.md#isolated-reviewer) |
| `thread/unsubscribe` | `{threadId}` | `{status}` | Cleanup after rejected reviewer readback with a clear, unregistered ID |
| `thread/resume` | `{threadId,cwd?,approvalsReviewer?,serviceTier?,config?}` | `{thread:{id,…},model,cwd,sandbox,approvalPolicy,approvalsReviewer,serviceTier}` | `Client.ResumeThread` |
| `thread/list` | `{limit?,cursor?,…}` | `{data,nextCursor?,backwardsCursor?}` | `Client.ListThreads`, `Client.ListThreadsPage` |
| `thread/read` | `{threadId,includeTurns?}` | `{thread}` | `Client.ReadThread`, `Client.GetThreadMessages` |
| `thread/turns/list` | `{threadId,cursor?,limit?,sortDirection?,itemsView?}` | `{data,nextCursor?,backwardsCursor?}` | `Client.ListThreadTurnsPage` |
| `thread/items/list` | `{threadId,turnId?,cursor?,limit?,sortDirection?}` | `{data,nextCursor?,backwardsCursor?}` | `Client.ListThreadItemsPage` |
| `thread/fork` | `{threadId,…,approvalsReviewer?,serviceTier?,config?,threadSource?}` | `{thread:{id,…},model,cwd,sandbox,approvalPolicy,approvalsReviewer,serviceTier}` | `Client.ForkThread` |
| `thread/archive` | `{threadId}` | `{}` | `Client.ArchiveThread` |
| `configRequirements/read` | omitted | `{requirements: object or null, …}` | [`Client.ReadConfigRequirements`](commands.md#managed-policy) |
| `account/rateLimits/read` | `{}` or `{threadId}` | `{rateLimits,rateLimitsByLimitId?,ordinaryUsageAllowed?,…}` | [Rate limits and spend](commands.md#rate-limits-and-spend) |
| `config/value/write` | `{keyPath,value,mergeStrategy}` | `{status,filePath,version}` | `Client.SetSandbox` with key `sandbox_mode` |
| `app/list` (experimental) | `{cursor?,limit?,threadId?,forceRefetch?}` | `{data,nextCursor?}` | `Client.ListApps`, `Client.ListAppsPage` |
| `model/list` | `{cursor?,limit?,includeHidden?,modelProvider?}` | `{data,nextCursor?}` | `Client.ListModels`, `Client.ListModelsPage` |
| `experimentalFeature/list` | `{cursor?,limit?,threadId?}` | `{data,nextCursor?}` | `Client.ListExperimentalFeatures`, `Client.ListExperimentalFeaturesPage` |
| `mcpServerStatus/list` | `{cursor?,limit?,threadId?,serverName?,environmentId?,connectorId?,detail?}` | `{data,nextCursor?}` | `Client.ListMCPServerStatus`, `Client.ListMCPServerStatusPage` |
| `skills/list` | `{cwds?,forceReload?}` | `{data:[{cwd,skills,errors}]}` | `Client.ListSkills`, `Client.ListSkillsWithOptions` |
| `thread/prepareApprovedPlan` (experimental) | `{threadId,markdown,attachmentPath?}` | `{prompt}` | `Thread.PrepareApprovedPlan` |
| `turn/start` | `{threadId,input:[{type:"text"|"localImage",…}],outputSchema?,collaborationMode?,effort?,serviceTier?,serviceTierForTurn?,parentTurnId?,rootTurnId?}` | `{turn:{id,…}}` | `Thread.Run`, `Thread.RunStreamed` |
| `turn/interrupt` | `{threadId,turnId}` | `{}` | `Thread.Interrupt`, `Client.InterruptThreadTurn` |
| `thread/backgroundTerminals/list` | `{threadId,cursor?,limit}` | `{data:[…],nextCursor?}` | `Client.ListBackgroundTerminals` |
| `thread/backgroundTerminals/terminate` | `{threadId,processId}` | `{terminated}` | `Client.TerminateBackgroundTerminal` |
| `thread/backgroundTerminals/clean` | `{threadId}` | `{}` | `Client.CleanBackgroundTerminals`, `Thread.CleanBackgroundTerminals` |

`model/list` projects provider capability metadata onto `types.ModelInfo`,
including nullable `multiAgentVersion`, ordered `serviceTiers`
(`{id,name,description}`), `defaultServiceTier`, `modelSpecialty`, and
`availableAccessPrograms` (`{cyber,daybreakAvailability?}`). Absent or null
values stay `nil` (distinct from explicit `"disabled"` or `"default"`), explicit
empty wire arrays stay non-nil empty slices, unknown future enum strings are
preserved, and deprecated `additionalSpeedTiers` and `supportsPersonality` are
decoded as reported. The provider enforces authorization and runtime capability
checks.

[Codex 0.174.0](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server/README.md#mcp-server-capabilities)
accepts an optional `connectorId` on `mcpServerStatus/list`. Both Codex and
the SDK keep a tool when either `_meta.connector_id` or `_meta.connectorId`
matches the requested string exactly. The rule applies to metadata
reported by Codex. For example, that release
[removes `connector_id` from custom server tools](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/codex-mcp/src/rmcp_client.rs#L1160-L1191)
before filtering. Server selection, status fields and cursors are unchanged.

Both `mcpServerStatus/list` detail modes can carry nullable `pluginId`,
`httpOrigin`, `serverInfo`, `serverCapabilities` and `toolListMeta` in
[Codex 0.174.0](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server-protocol/schema/typescript/v2/McpServerStatus.ts).
The origin excludes credentials, path, query and fragment.
[Codex 0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/app-server-protocol/schema/typescript/v2/McpServerStatus.ts)
also reports optional `httpUrl`, the full configured HTTP endpoint.
See [MCP inventory](commands.md) for availability and privacy details.

Thread-scoped web search and reasoning defaults use
`config.web_search` and `config.model_reasoning_effort`. Start and fork also
support `config.sandbox_workspace_write.network_access` and
`config.sandbox_workspace_write.writable_roots`. Resume omits the
workspace-write object so the server can restore saved policy. See
[thread configuration](thread-options.md) for option precedence and reply checks.

Start, fork and resume use top-level `approvalsReviewer` in both directions.
The SDK omits the field unless explicitly set and verifies any explicit
selection against the reply. See [approval reviewer](thread-options.md#approval-reviewer)
for accepted values, aliases and legacy peers.

### Project trust guard

The [start-only option](thread-options.md#preventing-implicit-project-trust)
sends the top-level boolean `disableImplicitProjectTrust: true` on
`thread/start`. Other requests omit it.
[Codex 0.180.0-alpha.19](https://github.com/openai/codex/blob/rust-v0.180.0-alpha.19/codex-rs/app-server/README.md#project-trust)
exposes the field only in experimental schemas. Codex 0.179.0 lacks it.
Older providers can silently ignore unknown keys.

Before sending, the SDK requires the connection's `experimentalApi` opt-in
and verifies the optional boolean in both `v2/ThreadStartParams.json`
and the `ClientRequest.json` definition bound to `thread/start`. Successful
proof is cached for that connection and checked against its running
executable. A schema establishes the declared request shape. The provider
still decides effective permissions and enforces the guard.

### Thread policy readback

Start, fork and resume report top-level `sandbox` and `approvalPolicy`.
Resume sends neither option. The SDK's [opt-in creation check](thread-options.md#sandbox-and-approval-snapshots)
requires an exact supported [Codex 0.177.4 sandbox shape](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/app-server-protocol/schema/typescript/v2/SandboxPolicy.ts).

| Sent mode | Reply `type` | Other required fields |
| --- | --- | --- |
| `read-only` | `readOnly` | Boolean `networkAccess` |
| `workspace-write` | `workspaceWrite` | Absolute `writableRoots` array and booleans `networkAccess`, `excludeTmpdirEnvVar`, `excludeSlashTmp` |
| `danger-full-access` | `dangerFullAccess` | None |

`externalSandbox` has no matching request mode. Unknown members,
case variants and aliases cannot confirm a policy. Strict approval
matching accepts exact scalar `"untrusted"`, `"on-request"` and `"never"`.
Legacy `"on-failure"` has no strict mapping. `ApprovalGranular` sends
the following object when supported by the peer.

```json
{
  "granular": {
    "mcp_elicitations": true,
    "rules": true,
    "sandbox_approval": true
  }
}
```

The response must match all three flags. Codex [defaults the optional
`skill_approval` and `request_permissions` flags to false](https://github.com/openai/codex/blob/rust-v0.177.4/codex-rs/app-server-protocol/src/protocol/v2/shared.rs#L229-L244).
Strict matching accepts omitted or false for those two flags. A scalar
`"granular"` cannot confirm structured settings.

### Background terminals

Background terminal methods require the experimental app-server capability.
Callers must use `DiscoverRuntimeFeatures` and require each schema-proven
method before exposing its control; CLI versions are informational only.
The `processId` returned by `thread/backgroundTerminals/list` belongs to a
shell-tool command and correlates with `CommandExecution.ProcessID` plus the
same `itemId`. It does not correlate with `process/exited`: that notification
is reserved for the separate `process/spawn` API and its client-supplied
`processHandle`. Background-terminal exit is therefore provider-authoritative
when the thread inventory drains and the corresponding command item reaches a
terminal lifecycle state.

### Reading one page of turns

Use `Client.ListThreadTurnsPage` to read a long conversation incrementally.
Each call requests one page. It never resumes a thread, starts work or falls
back to a full `thread/read`. A limit bounds the number of turns. One large
turn can still exceed the [frame limit](#framing).
[Codex 0.174.0](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server/src/request_processors/thread_processor.rs#L6353-L6365)
defaults to 25 turns and clamps explicit limits to 1–100.

```go
limit := uint32(10)
opts := types.ThreadTurnsListOptions{
    Limit:         &limit,
    SortDirection: types.SortDirectionDesc,
    ItemsView:     types.TurnItemsViewNotLoaded,
}
page, err := client.ListThreadTurnsPage(ctx, threadID, &opts)
if err != nil {
    return err
}
if page.NextCursor != nil {
    opts.Cursor = page.NextCursor // Ready for the next call.
}
```

The default order is newest first. Continue with the exact `NextCursor`,
same thread, direction and view. A nil next cursor ends traversal. To
reverse, use `BackwardsCursor` with the opposite direction when available.
The [response contract](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server-protocol/schema/typescript/v2/ThreadTurnsListResponse.ts)
includes the anchor again so a caller can refresh an in-progress turn.

Check the returned `ThreadHistoryTurn.ItemsView` on each row. `notLoaded`
leaves items intentionally empty, `summary` (the default) returns display
data, and `full` returns the items available from persisted history.
An omitted or null view becomes an empty string, meaning unknown. An empty
items array alone cannot establish completeness.

The SDK keeps independent raw JSON on pages, turns and items. In
[Codex 0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/rollout/src/policy.rs#L300-L334),
paginated history can replace MCP arguments over 256 KiB with null, shorten
MCP errors over 64 KiB, and omit widget information when the discarded
arguments leave account selection ambiguous. These omissions cannot rule
out a call, error or account context. [Experimental summary metadata](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/app-server-protocol/src/protocol/v2/thread.rs#L2027-L2040)
stays in the raw turn when present. No metadata request is made. Keep raw
history, inputs and attachment paths out of logs.

### Reading one page of items

For paginated threads [Codex 0.178.0 deprecates full hydration](https://github.com/openai/codex/blob/rust-v0.178.0/codex-rs/app-server-protocol/schema/typescript/v2/ThreadReadParams.ts).
Use `ReadThread` with `IncludeTurns` false for metadata, then request
turns or items as needed. `GetThreadMessages` still reads the full history
before applying its local window.

`Client.ListThreadItemsPage` makes one read-only request. Omit `TurnID`
for a thread-wide page, where each entry identifies its own turn. To
start just after a known item in one turn, use an exclusive anchor.

```go
limit := uint32(10)
opts := types.ThreadItemsListOptions{
    TurnID:       &turnID,
    AnchorItemID: &itemID,
    Limit:        &limit,
}
page, err := client.ListThreadItemsPage(ctx, threadID, &opts)
if err != nil {
    return err
}
if page.NextCursor != nil {
    opts.AnchorItemID = nil
    opts.Cursor = page.NextCursor // Same turn and direction for the next call.
}
```

Ascending order (the default) returns newer items after the anchor.
Descending order returns older ones. An anchor requires a turn ID and
cannot be combined with `Cursor`. Pass opaque cursors unchanged. Nil
`NextCursor` ends traversal. To reverse, pass `BackwardsCursor` when
available and change direction. The [reverse page](https://github.com/openai/codex/blob/rust-v0.178.0/codex-rs/thread-store/src/local/thread_history/segment_paging.rs#L642-L680)
includes the first item of the previous page again.

The [server](https://github.com/openai/codex/blob/rust-v0.178.0/codex-rs/app-server/src/request_processors/thread_processor.rs#L3965-L4034)
defaults to 25 items and clamps explicit limits to 1–100. A limit counts
items. A single item can still exceed the [frame limit](#framing).
Unavailable methods or unsupported storage return errors. The SDK never
resumes the thread or falls back to a full read.

`StartedAtMS` and `CompletedAtMS` are nullable Unix milliseconds.
The page, entries and items retain independent raw JSON, including
unknown item variants. Missing details do not rule out execution.
[Saved MCP output](https://github.com/openai/codex/blob/rust-v0.178.0/codex-rs/app-server/README.md#L1143-L1175)
over 64 KiB may be a bounded preview. This API requests no image or
output deferral and never calls the experimental `thread/items/read`.

## Model inventory notification

[Codex 0.181.0-alpha.22](https://github.com/openai/codex/blob/rust-v0.181.0-alpha.22/codex-rs/app-server/README.md#model-catalog-provider-requirements)
declares `model/list/changed` with [a required string `modelProvider`](https://github.com/openai/codex/blob/rust-v0.181.0-alpha.22/codex-rs/app-server-protocol/schema/typescript/v2/ModelListChangedNotification.ts).
The [stable 0.180.0 schema](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/app-server-protocol/schema/json/codex_app_server_protocol.v2.schemas.json)
lacks this notification. The alpha broadcasts changes to initialized clients
after the first successful default-provider `model/list` unless opted out.
A default provider change or different model choices, including reasoning
levels or speeds, can trigger it. Changing only the ETag does not.

The SDK routes it to [model list subscriptions](commands.md#model-list-changes)
with the exact current default provider ID, even if extra fields include a
thread ID. Missing, blank, ambiguous or malformed IDs end those subscriptions
with a gap. Thread streams and their execution evidence are independent.

## Server-initiated notifications (→ ThreadEvent)

The SDK recognizes these method names. Unrecognized methods return
`*types.UnknownEvent` with raw params preserved and best-effort
`thread_id`/`turn_id`/`item_id` extraction so thread-scoped unknowns can
still be routed instead of silently dropped.

| Method | Go type |
|---|---|
| `thread/started` | `*types.ThreadStarted` |
| `thread/archived` | `*types.ThreadArchived` |
| `thread/unarchived` | `*types.ThreadUnarchived` |
| `thread/closed` | `*types.ThreadClosed` |
| `thread/name/updated` | `*types.ThreadNameUpdated` |
| `thread/status/changed` | `*types.ThreadStatusChanged` |
| `thread/compacted`, `compaction_event` | `*types.ContextCompacted` |
| `thread/tokenUsage/updated` | `*types.TokenUsageUpdated` |
| `thread/goal/updated` | `*types.ThreadGoalUpdated` |
| `thread/goal/cleared` | `*types.ThreadGoalCleared` |
| `turn/started` | `*types.TurnStarted` |
| `turn/completed` | `*types.TurnCompleted` |
| `turn/failed` | `*types.TurnFailed` |
| `turn/diff/updated` | `*types.TurnDiffUpdated` |
| `turn/plan/updated` | `*types.TurnPlanUpdated` |
| `item/started` | `*types.ItemStarted` |
| `item/updated` | `*types.ItemUpdated` |
| `item/agentMessage/delta` | `*types.ItemUpdated` (normalized, wrapping `AgentMessageDelta`) |
| `item/commandExecution/outputDelta` | `*types.ItemUpdated` (normalized, wrapping `CommandOutputDelta`) |
| `item/fileChange/outputDelta` | `*types.ItemUpdated` (normalized, wrapping `FileChangeOutputDelta`) |
| `item/fileChange/patchUpdated` | `*types.FileChangePatchUpdated` |
| `item/plan/delta` | `*types.ItemUpdated` (normalized, wrapping `PlanDelta`) |
| `item/reasoning/textDelta` | `*types.ItemUpdated` (normalized, wrapping `ReasoningTextDelta`) |
| `item/reasoning/summaryTextDelta` | `*types.ItemUpdated` (normalized, wrapping `ReasoningSummaryTextDelta`) |
| `item/reasoning/summaryPartAdded` | `*types.ItemUpdated` (normalized, wrapping `ReasoningSummaryPartAdded`) |
| `item/mcpToolCall/progress` | `*types.ItemUpdated` (normalized, wrapping `MCPToolCallProgress`) |
| `item/commandExecution/terminalInteraction` | `*types.ItemUpdated` (normalized, wrapping `TerminalInteraction`) |
| `item/autoApprovalReview/started` | `*types.ItemGuardianApprovalReviewStarted` |
| `item/autoApprovalReview/completed` | `*types.ItemGuardianApprovalReviewCompleted` |
| `item/completed` | `*types.ItemCompleted` |
| `thread/realtime/started` | `*types.ThreadRealtimeStarted` |
| `thread/realtime/closed` | `*types.ThreadRealtimeClosed` |
| `thread/realtime/error` | `*types.ThreadRealtimeError` |
| `thread/realtime/itemAdded` | `*types.ThreadRealtimeItemAdded` |
| `thread/realtime/outputAudio/delta` | `*types.ThreadRealtimeOutputAudioDelta` |
| `thread/realtime/sdp` | `*types.ThreadRealtimeSdp` |
| `thread/realtime/transcript/delta` | `*types.ThreadRealtimeTranscriptDelta` |
| `thread/realtime/transcript/done` | `*types.ThreadRealtimeTranscriptDone` |
| `mcpServer/startupStatus/updated` | `*types.MCPServerStartupStatusUpdated` |
| `mcpServer/oauthLogin/completed` | `*types.MCPServerOAuthLoginCompleted` |
| `account/login/completed` | `*types.AccountLoginCompleted` |
| `account/rateLimits/updated` | `*types.AccountRateLimitsUpdated` |
| `account/updated` | `*types.AccountUpdated` |
| `model/rerouted` | `*types.ModelRerouted` |
| `model/verification` | `*types.ModelVerification` |
| `command/exec/outputDelta` | `*types.CommandExecOutputDelta` |
| `process/outputDelta` | `*types.ProcessOutputDelta` |
| `process/exited` | `*types.ProcessExited` |
| `remoteControl/status/changed` | `*types.RemoteControlStatusChanged` |
| `externalAgentConfig/import/completed` | `*types.ExternalAgentConfigImportCompleted` |
| `configWarning` | `*types.ConfigWarning` |
| `warning` | `*types.Warning` |
| `guardianWarning` | `*types.GuardianWarning` |
| `deprecationNotice` | `*types.DeprecationNotice` |
| `fs/changed` | `*types.FsChanged` |
| `skills/changed` | `*types.SkillsChanged` |
| `app/list/updated` | `*types.AppListUpdated` |
| `serverRequest/resolved` | `*types.ServerRequestResolved` |
| `windows/worldWritableWarning` | `*types.WindowsWorldWritableWarning` |
| `windowsSandbox/setupCompleted` | `*types.WindowsSandboxSetupCompleted` |
| `fuzzyFileSearch/sessionUpdated` | `*types.FuzzyFileSearchSessionUpdated` |
| `fuzzyFileSearch/sessionCompleted` | `*types.FuzzyFileSearchSessionCompleted` |
| `hook/started` | `*types.HookStarted` |
| `hook/completed` | `*types.HookCompleted` |
| `error` | `*types.ErrorEvent` |

The ordinary CI gate checks notification routing, item coverage, and the
supported metadata against the pinned snapshot. New thread-scoped methods
can use `UnknownEvent`, retaining the source thread and raw payload. Global
notifications without a thread ID stay outside thread streams. Run
`make check-schema-drift` to compare an installed CLI with the baseline.

`Client.SubscribeThreadEvents` publishes these parsed events in FIFO order
for every provider thread, including child threads that do not have an SDK
`Thread` handle. A bounded subscriber that falls behind receives
`ErrThreadEventStreamGap` and closes, so callers cannot mistake a partial
stream for a complete transcript. An unexpected app-server event-source close
also emits a terminal gap after buffered notifications drain; `Client.Close`
closes subscriptions without a gap. For registered threads, local turn state
is updated before the event is published to client-wide subscribers.

## Server-initiated requests (approvals)

### Dynamic reviewer calls

The SDK handles `item/tool/call` only on a verified reviewer turn. The
[0.179.0 isolation protocol](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server/README.md#isolated-dynamic-tools-experimental)
requires a fresh thread. The SDK accepts nonblank `threadId`,
`turnId`, `callId`, `tool` and empty object `arguments`. Namespace must be
absent or null. An absent, null or `"structuredContent"` result-format hint
allows text replies. Other hints fail closed.

A successful reply echoes the **envelope ID** and carries
`{"contentItems":[{"type":"inputText","text":"…"}],"success":true}` as
its result. Rejections carry `{"contentItems":[],"success":false}` when
the connection can receive a reply. The SDK never responds to this method
with an approval decision.

### Approval requests

These are REQUESTS (with `id`), not notifications. The client MUST
respond. The SDK dispatches to `ApprovalCallback` and sends the encoded
decision back.

| Method | Go request type | Response shape |
|---|---|---|
| `item/commandExecution/requestApproval` | `*types.CommandExecutionApprovalRequest` | `{decision,reason?}` |
| `item/fileChange/requestApproval` | `*types.FileChangeApprovalRequest` | `{decision,reason?}` |
| `item/permissions/requestApproval` | `*types.PermissionsApprovalRequest` | `{permissions,scope,strictAutoReview?}` |
| `mcpServer/elicitation/request` | `*types.ElicitationRequest` | `{action,content?,_meta?}` |
| `item/tool/requestUserInput` | `*types.ToolRequestUserInputRequest` | `{answers:{[questionId]:{answers:[...]}}}` |

Codex 0.174.0 sends a boolean `isBlocking` on `item/tool/requestUserInput`.
The SDK accepts omission from older peers and rejects explicit null. The
deprecated `autoResolutionMs` accepts null or an unsigned 64-bit integer
in milliseconds. Malformed metadata produces a parse error before the
[structured question callback](approvals.md#structured-questions) runs.

The SDK echoes the provider's string or signed 64-bit request ID in its
reply. SDK-generated client request IDs continue to use unsigned integers.
An invalid ID is reported as a decode gap because it cannot be correlated.
See [approvals](approvals.md) for response scope, method-specific defaults,
and compatibility fields.

## Wire quirks (derived from real transcripts)

### Flat vs nested ID shapes

Some notifications use nested objects, others use flat keys. The parser
tries flat first, falls back to nested.

```json
// nested (thread/started real form)
{"method":"thread/started","params":{"thread":{"id":"019d…"}}}

// flat (alternative; used by some other methods)
{"method":"turn/started","params":{"threadId":"T1","turnId":"U1"}}
```

### Item discriminators are camelCase, not snake_case

Early design used `agent_message`, `user_message`, `command_execution`
etc. The real wire uses camelCase: `agentMessage`, `userMessage`,
`commandExecution`, `fileChange`, `mcpToolCall`, `webSearch`,
`memoryRead`, `memoryWrite`, `plan`, `reasoning`, `subAgentActivity`,
`systemError`. The
types package matches this ground truth.

### Field names are camelCase too

Same pattern in individual item fields — `aggregatedOutput` not
`aggregated_output`, `exitCode` not `exit_code`, `durationMs` not
`duration_ms`. TokenUsage uses `inputTokens`, `outputTokens`,
`cachedInputTokens`, `reasoningOutputTokens`, `totalTokens`.

### File change paths

[Codex 0.180.0-alpha.12](https://github.com/openai/codex/blob/rust-v0.180.0-alpha.12/codex-rs/app-server-protocol/src/protocol/v2/item.rs#L1302-L1331)
can include `pathUri` and `kind.movePathUri` in `fileChange` parts alongside
`path` and `kind.move_path`. [Codex 0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/src/protocol/v2/item.rs#L1240-L1257)
omits both URIs. The SDK preserves each supplied string as `FileChangePart.PathURI`
or `PatchChangeKind.MovePathURI`. Absent or null URIs decode to nil on new items.
Treat them as opaque provider data. The owner in `env://worker-a/project/a`
identifies an environment. Do not resolve it through DNS or use the URI as
a local path.

`item/started`, `item/completed` and buffered `Turn.Items` expose typed parts.
[File approvals](approvals.md#request-taxonomy) reflect the latest patch
update. `FileChangePatchUpdated.Changes` keeps the raw array. For a saved
`fileChange` item, decode `ThreadHistoryItem.Raw` into `types.FileChange`.

### Function output classification

[Codex 0.180.0](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/app-server-protocol/schema/typescript/v2/ThreadItem.ts#L52-L60)
adds two optional fields to `functionCallOutput`. Both are absent in the
[0.179.0 schema](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/schema/typescript/v2/ThreadItem.ts).

- `types.FunctionCallOutput.Kind` preserves `toolResult`, `delegation`,
  `automation` and unknown strings. Omitted or null kinds decode to nil.
  These labels help display and audit results. They do not authenticate
  the sender or grant permissions.
- A true `IsSteer` marks a delivery to an active turn. Even a prompt sent
  this way cannot open the turn summary. Explicit false stays distinct
  from nil. [Codex can omit false](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/app-server-protocol/src/protocol/v2/item.rs#L365-L372),
  so a missing flag alone does not identify an opening prompt.

`item/started`, `item/completed` and buffered `Turn.Items` carry the typed
item. For saved items of this type, unmarshal `ThreadHistoryItem.Raw` into
a fresh `types.FunctionCallOutput`. `Output` retains the original JSON string
or content array. Keep prompt contents out of logs. The SDK does not send
`turn/start.toolOutput` or generate turn summaries from these fields.

### Tool execution metadata

[Codex 0.179.0](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/schema/typescript/v2/ThreadItem.ts)
can report plugin and connector details on `item/started` and `item/completed`.
`Thread.Run` also exposes the completed items in `Turn.Items`.

- `types.CommandExecution` carries `PluginID` and a plugin-relative `ScriptPath`.
- `types.MCPToolCall` carries `PluginID`, `ReadOnlyHint` and `AppContext`.
  The context identifies the connector and can include a link ID, resource
  URI, app name and action name. `EnvironmentID` still identifies the
  registration scope.

Absent or null metadata yields nil pointers. A non-nil `ReadOnlyHint` can
explicitly report false. These fields describe the invocation. They grant
no permissions and establish no trust when absent. Keep link IDs, resource
URIs and raw history or error payloads out of logs. Saved items retain the
original JSON in `ThreadHistoryItem.Raw`.

### `AgentMessage.Text` not `AgentMessage.Content`

Wire field is `text`. The struct exposes `Text string` with JSON tag
`"text"`. `AgentMessage` additionally carries `ID`, `Phase`, and
`MemoryCitation`.

### Buffered final response

`Thread.Run` selects `Turn.FinalResponse` from completed agent messages.
It uses the last nonblank `final_answer`, then the last nonblank message
with an empty phase (including omitted and null phases on older peers).
If all candidates are blank, it uses the same phase order and takes the
last match. The returned text keeps its original whitespace.

[Codex 0.180.0 message phases](https://github.com/openai/codex/blob/rust-v0.180.0/codex-rs/app-server-protocol/schema/typescript/MessagePhase.ts)
also include `commentary` and `partial_answer`. Neither qualifies as a
final response. Unknown nonempty phases also stay out of the selection.
Without an eligible message, `FinalResponse` is empty. All delivered
messages retain their order in `Turn.Items` and `Turn.Events`.

### `UserMessage.Content` is an ARRAY of parts

```json
{"type":"userMessage","content":[{"type":"text","text":"Reply with exactly: OK"}]}
```

The Go type is `Content []UserMessagePart` — not a single string.

### Service tier selection

The optional top-level `serviceTier` preserves omission, null and string
values across start, fork, resume and turn requests. Lifecycle replies
carry a nullable `serviceTier`. [Codex 0.177.3](https://github.com/openai/codex/blob/rust-v0.177.3/codex-rs/core/src/config/mod.rs#L4477-L4492)
normalizes an explicit reset to `"default"` and recognizes the
[Fast alias](https://github.com/openai/codex/blob/rust-v0.177.3/codex-rs/protocol/src/config_types.rs#L545-L565).

`serviceTierForTurn` is absent in [0.150.1](https://github.com/openai/codex/blob/rust-v0.150.1/codex-rs/app-server-protocol/schema/typescript/v2/TurnStartParams.ts)
and present in [0.151.0](https://github.com/openai/codex/blob/rust-v0.151.0/codex-rs/app-server-protocol/schema/typescript/v2/TurnStartParams.ts).
The [0.177.3 processor](https://github.com/openai/codex/blob/rust-v0.177.3/codex-rs/app-server/src/request_processors/turn_processor.rs#L783-L819)
passes it separately when starting a new turn. See [service tiers](thread-options.md#service-tiers)
for scope, precedence and compatibility.

### Delegated turn attribution

On [Codex 0.174.0](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server-protocol/schema/typescript/v2/TurnStartParams.ts),
`parentTurnId` identifies the turn that delegated the work and `rootTurnId`
identifies the first turn in that chain. For a fresh turn, omitting the root
makes the turn its own root. Both fields are ignored when a request adds
input to an active turn. Older peers may ignore or reject them. The SDK
propagates errors and never retries a start to recover missing attribution.

`TurnStarted`, `TurnCompleted` and `ThreadHistoryTurn` expose the provider's
`RootTurnID`. They also expose `ClientTurnID` when present in newer replies
such as [Codex 0.177.0 Turn](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/app-server-protocol/schema/typescript/v2/Turn.ts).
Missing or null IDs are empty strings. The buffered `Turn` copies these values
from a matching completion. Check `Turn.Events` for start-only evidence.
Sending a request alone cannot confirm attribution.

These fields are advisory. They grant no authority and provide no
deduplication. The SDK never links parent and worker cancellation.
The SDK sends no `clientTurnId`.
[Turn execution](architecture.md#turn-execution) still requires the actual
thread and turn IDs. A shared root cannot prove ownership for automatic
interruption.

### `turn/completed` nests status inside `turn`

```json
{"threadId":"T1","turn":{"id":"U1","status":"completed","durationMs":2194}}
```

Status values observed: `"completed"` (success) and `"failed"`. The
parser tolerates BOTH the nested shape and a flat fallback.

Failed terminal turns can include `turn.error.message`. The SDK preserves
that message on `TurnCompleted.Error`; callers that present it to users must
apply their own redaction policy.

### Cumulative and buffered token usage

On the stable app-server, usage flows separately through
`thread/tokenUsage/updated`. A representative payload follows.

```json
{"threadId":"T1","turnId":"U1",
 "tokenUsage":{"total":{"totalTokens":12632,"inputTokens":12615,
                        "cachedInputTokens":4480,"outputTokens":17,
                        "reasoningOutputTokens":10},
               "last":{"totalTokens":12632,"inputTokens":12615,
                       "cachedInputTokens":4480,"outputTokens":17,
                       "reasoningOutputTokens":10},
               "modelContextWindow":258400}}
```

The SDK exposes the wire `last` and `total` fields as `LastUsage` and
`TotalUsage` on `TokenUsageUpdated`. For compatibility, streaming `Usage`
uses the cumulative thread `total` when present, then `last` or a flat
`usage` field. The reported window size is available as `ModelContextWindow`.
Dividing a lifetime total by that size mixes lifetime usage with context
occupancy.

The [Codex 0.121.0 capture](../internal/events/testdata/spike-transcript.jsonl)
shows a new turn replaying the previous turn's usage. It also shows a single
turn repeating one snapshot before the thread total increases again. Taking
only the final `last` can omit earlier work in that turn. Adding every
`last` can count a replay twice.

Check `Turn.UsageAvailable` for buffered accounting. `Thread.Run` accepts
explicit whole-turn terminal usage and otherwise requires a proven pre-turn
total and a matching closing total in the same accounting epoch. Threads
created by the Client start with a known zero baseline. Replays, gaps, missing
baselines, resets, and late-only evidence can leave usage unavailable. A silent
or replay-only turn discards the cumulative baseline because the next sample
might contain unreported work. An explicit zero on the matching terminal
counts as measured usage and can retain a known baseline.

`CacheWriteInputTokens` decodes `cacheWriteInputTokens` and defaults to zero
when absent. `CachedInputTokens` measures cache reads. Both counters are
retained in sums. `TotalTokens` keeps the provider's total.

### `item/agentMessage/delta` is a per-item-type delta method

Initial design assumed streaming text came via generic `item/updated`
with `{delta:{type:"agent_message_delta",text_chunk:"…"}}`. The real
wire uses a dedicated method with a FLAT string delta:

```json
{"method":"item/agentMessage/delta",
 "params":{"threadId":"T1","turnId":"U1","itemId":"msg_…","delta":"OK"}}
```

The parser normalizes this into `*types.ItemUpdated{Delta: *AgentMessageDelta{TextChunk: "OK"}}`
so callers see a single event shape.

Analogous per-item-type delta methods for command output, file-change
output, plans, reasoning text, reasoning summary text, reasoning summary
parts, MCP progress, and terminal interaction are normalized into the
same `*types.ItemUpdated` event shape.

### `reasoning.summary` / `reasoning.content` are arrays

Both fields are JSON arrays on the wire (often empty during streaming,
populated when complete). The SDK stores them as
`[]json.RawMessage` to preserve shape across CLI versions.

### Concurrent `turn/start` on one thread

The server can steer onto a running turn and return the same reply shape as
a fresh start. The SDK admits work one operation at a time by provider
thread ID and targets interruption only after correlating an owned root
start. See [turn execution](architecture.md#turn-execution) for the
cancellation and reuse contract.

## References

- Captured transcript: `internal/events/testdata/spike-transcript.jsonl`
  (523 lines, real `codex app-server` v0.121.0)
- Vendored schema: `internal/events/testdata/schema/codex_app_server_protocol.v2.schemas.json`
  (stable Codex 0.171.0, from `codex --enable hooks app-server generate-json-schema`).
  The aggregate matches the [official tagged schema](https://github.com/openai/codex/blob/rust-v0.171.0/codex-rs/app-server-protocol/schema/json/codex_app_server_protocol.v2.schemas.json).
  The separate `CommandExecutionRequestApprovalParams.json` fixture comes
  from native Codex 0.172.0 schema generation. Other split fixtures retain
  their original protocol shapes.
- `internal/jsonrpc/types.go` — envelope types
- `internal/events/parser.go` — method → event dispatch
- `internal/events/items.go` — item.type → ThreadItem dispatch
