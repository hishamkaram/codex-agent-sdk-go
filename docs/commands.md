# Slash-command-equivalent typed methods (v0.4.0)

Codex's TUI slash commands (e.g., `/compact`, `/model`, `/review`,
`/status`) are all **client-side text parsing** — there is no
`slashCommand/execute` JSON-RPC method. The operations they trigger
ARE exposed as individual app-server methods though. v0.4.0 maps
every wireable slash command to a typed Go method so callers never
need to construct raw JSON-RPC frames.

The v0.4.0 command matrix was verified live against Codex 0.121.0. The
current parser baseline uses the stable Codex 0.171.0 schema. See the
[coverage matrix](../tests/coverage_matrix.md) for targeted live checks.

## Mid-session controls

### `/compact` → `Thread.Compact` / `Thread.Summarize`

```go
result, err := thread.Compact(ctx, nil)  // hybrid sync/async
if err != nil { return err }

// Fire-and-forget: just ignore result — the notification is teed
// to the normal event stream anyway.

// OR block for completion (codex 0.121.0 quirk: see caveat):
ev, err := result.Wait(ctx)
```

`Thread.Summarize(ctx)` is a discoverable alias for
`Thread.Compact(ctx, nil)`.

**Upstream caveat (codex 0.121.0, verified 2026-04-19):** the RPC
ACK is reliable, but the `thread/compacted` notification that Wait
depends on is NOT reliably emitted on populated threads. After a
Wait timeout the subprocess transport may enter an unresponsive
state ("write: file already closed"). Prefer fire-and-forget OR
short-timeout Wait with "might have worked" semantics.

Subsequent work shares the compaction reservation. After five seconds
without correlated completion, starting another operation returns
`ErrThreadExecutionUnconfirmed`. The admission limit leaves
`CompactResult.Wait(ctx)` under its caller's context. A matching legacy
`thread/compacted` can complete its operation directly. The canonical
`contextCompaction` item needs the matching turn terminal.

### `/model` → `Client.SetModel` (+ `ListModels` for discovery)

```go
models, _ := client.ListModels(ctx)
for _, m := range models {
    if m.IsDefault { fmt.Println("default:", m.ID) }
}
if len(models) > 0 {
    if err := client.SetModel(ctx, models[0].ID); err != nil {
        return err
    }
}
```

Both list methods expose provider catalog metadata through `types.ModelInfo`.

- `MultiAgentVersion` reports `"disabled"`, `"v1"`, `"v2"`, or a future
  wire string. `nil` stays distinct from explicit `"disabled"`.
- `ServiceTiers` preserves provider order and each tier's ID, name, and
  description. An explicit `[]` decodes as a non-nil empty slice.
- `DefaultServiceTier` and `ModelSpecialty` are optional catalog strings.
- `AvailableAccessPrograms` lists provider-advertised `Cyber` values and
  optional `DaybreakAvailability` from the Codex 0.172.0 schema. `nil` stays
  distinct from explicit `"default"`. The SDK retains future enum strings.

`AdditionalSpeedTiers` (deprecated in favor of `ServiceTiers`) and
`SupportsPersonality` (deprecated and always `false` in the Codex 0.171.0
and 0.172.0 schemas) preserve reported values for compatibility. The app-server
enforces authorization and runtime turn-selection rules and capability checks.

### `/permissions` → `Client.SetApprovalPolicy`

```go
if err := client.SetApprovalPolicy(ctx, types.ApprovalOnRequest); err != nil {
    return err
}
```

`types.ApprovalGranular` uses the same typed API, but the SDK encodes it
to Codex's structured wire object when writing `approval_policy`.

`SetModel`, `SetReasoningEffort`, and `SetApprovalPolicy` write configured
defaults. When Codex reports an override, use `errors.As` to inspect
`*types.ConfigWriteOverriddenError` and its `KeyPath`. The config file
may already contain the requested value. Use `ReadConfig` to inspect
effective configuration. Use thread options to select policy when starting
a thread, since a running thread can retain its current policy.

`WriteConfigValue` and `WriteConfigBatch` return the provider's write status
and optional `OverriddenMetadata`, including the overriding layer and
effective value. Treat these diagnostics as potentially sensitive.

### Managed policy

`Client.ReadConfigRequirements(ctx)` returns the provider's current
`*types.ConfigRequirements`, or `nil` when it reports no requirements.
This read neither installs hooks nor changes runtime settings.

- `AllowManagedHooksOnly`, `AllowedPermissionProfiles`, `DefaultPermissions`,
  and `FeatureRequirements` describe managed hooks, profiles and features.
  Check map membership to distinguish a missing flag from explicit `false`.
- `AllowLocal` stays nil when omitted. Codex defaults to true for older
  servers. [Codex 0.177.0](https://github.com/openai/codex/blob/rust-v0.177.0/codex-rs/app-server/README.md#local-codex-policy)
  rejects new sessions and unloaded resumes when false. Already loaded
  sessions and saved history reads can remain available.
- An empty `AllowedModelProviders` slice permits no inference. A nil slice
  means the provider omitted the field or returned null.

The provider decides what can run. Neither an omitted constraint nor a
reported profile guarantees access or readiness. Runtime control discovery
still filters approval and sandbox choices using the existing allowlists.

`Raw` preserves all fields inside `requirements`, including unknown keys
and explicit nulls. It excludes response metadata such as
`supportsIndependentSpeedModes`. Treat it as sensitive, read-only evidence.
Do not log it or replay it as configuration.

### Persist the sandbox default with `Client.SetSandbox`

```go
if err := client.SetSandbox(ctx, types.SandboxReadOnly); err != nil {
    return err
}
```

The setter writes `sandbox_mode`, the configured default used when a new
thread inherits server configuration. Use `ReadConfig` to check the effective
configuration value and thread options to choose per-thread enforcement. An
overridden write returns `ErrSandboxConfigOverridden`. The configuration
file may already contain the requested value.

### `/experimental` → `Client.ListExperimentalFeatures` and `Client.ListExperimentalFeaturesPage`

`ListExperimentalFeatures(ctx)` reads the global inventory in server order.
It follows up to 100 pages. A failed page returns an error and no partial
data. Use `errors.Is(err, codex.ErrExperimentalFeaturePagination)` to detect
a repeated cursor or an inventory exceeding the page limit.

```go
features, err := client.ListExperimentalFeatures(ctx)
if err != nil { return err }
for _, f := range features {
    fmt.Printf("%s: enabled=%v stage=%s\n", f.Name, f.Enabled, f.Stage)
}
```

For a loaded thread, request one page at a time. On
[Codex 0.174.0](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/app-server-protocol/schema/typescript/v2/ExperimentalFeatureListParams.ts),
`ThreadID` asks the provider to refresh the thread's configuration, including
project-local settings. Keep the same thread and limit on subsequent calls.
Only a nil cursor ends the list. An empty page or empty cursor can have a
continuation.

```go
limit := uint32(10)
opts := &types.ExperimentalFeatureListOptions{ThreadID: thread.ID(), Limit: &limit}
page, err := client.ListExperimentalFeaturesPage(ctx, opts)
if err != nil { return err }
if page.NextCursor != nil {
    opts.Cursor = page.NextCursor
    // Pass opts to ListExperimentalFeaturesPage for the next page.
}
```

Older providers can reject or ignore `threadId`. The SDK returns provider
errors without retrying globally. A successful response does not confirm
that the thread filter was applied. A missing feature leaves support
unknown. Neither schema presence nor `Enabled` establishes authorization or
runtime availability.

#### Change enablement with `Client.SetExperimentalFeature(s)`

```go
// Single feature:
_ = client.SetExperimentalFeature(ctx, "tool_search", true)

// Bulk:
_ = client.SetExperimentalFeatures(ctx, map[string]bool{
    "tool_search":  true,
    "tool_suggest": true,
})
```

**Note (codex 0.121.0):** only 5 features are runtime-toggleable via
this RPC — `apps`, `plugins`, `tool_search`, `tool_suggest`,
`tool_call_mcp_elicitation`. Others (e.g., `shell_tool`) error with
`unsupported feature enablement` — edit `~/.codex/config.toml`
directly for those.

### `/review` → `Thread.StartReview`

```go
events, err := client.SubscribeThreadEvents(ctx, 128)
if err != nil { return err }

result, err := thread.StartReview(ctx, types.ReviewOptions{
    Target:   types.ReviewTargetUncommittedChanges(),
    Delivery: types.ReviewDetached, // returns a new thread id
})
if err != nil { return err }

// Match events from result.ReviewThreadID. The review can emit events
// before its acknowledgment, so subscribe before starting.
for event := range events {
    if event.Err != nil { return event.Err }
    if event.ThreadID != result.ReviewThreadID { continue }
    if terminal, ok := event.Event.(*types.TurnCompleted); ok && terminal.TurnID == result.Turn.ID {
        break
    }
}
```

On Codex versions that only accept inline review, detached review forks the
source's persisted history and starts the review on the fork. The provider's
normal fork rules determine which thread settings are inherited.

ReviewTarget variants:
- `ReviewTargetUncommittedChanges()` — staged + unstaged + untracked
- `ReviewTargetBaseBranch("main")` — diff current branch vs base
- `ReviewTargetCommit("abc123", "optional-label")` — one commit
- `ReviewTargetCustom("arbitrary reviewer instructions")` — free-form

## Rate limits and spend

`client.ReadRateLimits(ctx)` keeps the empty request for the default provider.
Use `client.ReadRateLimitsForThread(ctx, thread.ID())` to select the provider
of a thread loaded on this connection. The result covers the whole account.
This requires the stable `threadId` field introduced in Codex 0.175.0.
The SDK checks the running executable's generated schema on first use.
That proof has a 30-second limit. A shorter caller deadline takes precedence.
Use a native CLI on Linux with readable `/proc/<pid>/exe` for that proof.
An unsupported selector fails with `codex.ErrRuntimeControlsUnsupported`.
A rejected thread or unavailable provider returns the provider error. Neither
case retries against the default provider. Both reads leave automatic reserve
fallback disabled on the request.

Prefer `RateLimitsByLimitID` when present and use `RateLimits` for the
single-bucket view. A provider can report `IndividualLimit` with both usage
windows absent. `Used` and `Limit` preserve decimal strings. An omitted unit
means `credit`, `usd` means dollars, and future unit strings retain their
original value. When `IndividualLimit.Unlimited()` is true, ignore the
compatibility percentage of 100.

Only the provider reports `OrdinaryUsageAllowed` and `SpendControlReached`.
A nil pointer means unknown. Percentages and reset times cannot establish
permission to spend or recovery. Rolling `account/rateLimits/updated`
notifications are sparse. Keep known values when an update omits or nulls
them, or refetch. The SDK does not cache these snapshots. Reset-credit details
can be absent or capped even when an available count is known. A summary
without a count or with incomplete credit records fails decoding. Treat account
IDs, credit details, banners and each bucket's independent `Raw` bytes as
private. Keep them out of logs.

## Inventory / discovery

| Slash command | Typed method | Notes |
|---|---|---|
| `/status` — account | `Client.ReadAccount()` | Returns auth type, email (chatgpt), plan tier |
| `/status` — usage | `Client.ReadRateLimits(ctx)`, `Client.ReadRateLimitsForThread(ctx, threadID)` | Account-wide snapshot for the default or loaded thread’s provider |
| `/status` — auth | `Client.GetAuthStatus()` | **SECURITY:** AuthToken is a live JWT — don't log |
| `/mcp` | `Client.ListMCPServerStatus(ctx)` | First page. Tools are keyed by name within each server registration; `RuntimeStatus` and `ToolsError` reflect peer-reported thread-runtime state. |
| Model picker | `Client.ListModels(ctx)` | Complete inventory in server order, up to 100 pages. |
| `/ps` | `Client.ListBackgroundTerminals(ctx, threadID)` | Complete bounded pagination; requires the schema-proven experimental inventory capability |
| `/apps` | `Client.ListApps(ctx)` | Complete experimental app inventory in server order, up to 100 pages. |
| `/plugins` | `Client.ListSkills(ctx)` / `Client.ListSkillsWithOptions(ctx, opts)` | Grouped by cwd; iterate `[]SkillsCwdGroup` |
| `/debug-config` | `Client.ReadConfig()` | Wrapped under `config.*`; use `Config.Raw` map for fields the SDK doesn't curate. Object-form `approval_policy` is normalized to curated `"granular"` while the raw JSON stays in `Config.Raw["approval_policy"]` |

Use `ListModelsPage(ctx, opts)` and `ListMCPServerStatusPage(ctx, opts)`
to direct pagination. Copy the returned `NextCursor` into the next request
and keep its filters and page limit. A nil cursor ends the list. For a
specific MCP environment, supply both the thread and server name. Two server
rows can share a name while reporting distinct environment IDs. Each
`MCPServerStatus` entry preserves the optional, peer-reported
`RuntimeStatus` and `ToolsError`. A tool catalog can contain cached tools
while the connection is unavailable. An inventory request can also start
a dormant server if the provider needs a live connection to answer.

To narrow tool discovery, pass a pointer to a connector ID in
`MCPServerStatusListOptions.ConnectorID` on each `ListMCPServerStatusPage`
request. A nil pointer leaves tools unfiltered. A non-nil pointer requires
an exact string match, including case and whitespace. Servers stay on the
page even when their tool maps are empty. This filter never changes which
tools a caller may invoke.

The SDK also checks the returned tool metadata locally because older
servers can ignore the request field. A successful page does not establish
native support. If the server rejects the request, the SDK returns the
error without retrying. See the [wire rules](wire-protocol.md) for the
metadata keys.

Both MCP list methods also expose optional `PluginID` and `HTTPOrigin`.
The origin describes the endpoint without authenticating the server.
`HTTPURL` can include a sensitive path or query. Read it only when exact
endpoint identification is necessary. Never log it or the raw metadata.

`ServerInfo`, `ServerCapabilities` and `ToolListMeta` are owned JSON bytes.
An omitted field is nil. JSON `null` means unavailable, while `{}` in
`ServerCapabilities` means an initialized server advertised an empty set.
Use the reported capabilities separately from the tool catalog and its
first-page metadata. The SDK omits these three fields and `HTTPURL` when
encoding a status as JSON.

`ListModels` returns an error with nil inventory if a page fails, a cursor
repeats, or the 100-page bound is exceeded.

For app inventory, opt into experimental methods with
`WithExperimentalAPI(true)` before connecting. Use `ListAppsPage(ctx, opts)`
to set a thread ID for feature scoping, set a page limit, or request a cache
refresh with `ForceRefetch`. Pass the same options and exact `NextCursor`
to continue. `ListApps` follows every page with default filters and returns nil
inventory if any page fails. A repeated cursor or more than 100 pages returns
an error matching `ErrAppPagination`. Provider errors such as upstream 403
remain inspectable as `*types.RPCError`.

`Enabled` reports configuration enablement and `IsAccessible` reports
provider accessibility separately. A nil accessibility field means it was
unreported. Canonical `isEnabled` takes precedence over legacy `enabled`;
if neither is reported, `Enabled` retains its legacy false value. Catalog
version is available at `AppMetadata.Version`. The legacy `Source` and
`Version` fields keep their existing meanings.

Use `ListSkillsWithOptions(ctx, opts)` to query one or more working
directories in caller order or to bypass Codex's skills cache with
`ForceReload`. Nil or zero options omit `cwds` so Codex uses the provider's
default working directory, while `ListSkills(ctx)` preserves
`CodexOptions.DefaultCwd`. `Skill` preserves optional provider-reported
`PluginID` and legacy `ShortDescription`, and `SkillInterface` preserves
optional `IconSmallURL` and `IconLargeURL` alongside local icon paths,
dependencies, and per-group parse errors.

## Model list changes

After connecting, subscribe with `changes, err := client.SubscribeModelListChanges(ctx, 8)`.
Check `err` before listing the default provider. The [alpha notification](wire-protocol.md#model-inventory-notification)
is optional. Keep polling where freshness matters. Registration is local
and does not reverse `WithOptOutNotificationMethods("model/list/changed")`.
An opted-out peer may stay silent. If it sends a change, the SDK delivers it.

For each `change` with a nil `Err`, invalidate the default list and any
cached list for `change.ModelProvider`. Use each list's original filters.
Restart at page one, even if the previous refresh stopped mid-page.

```go
func firstPage(ctx context.Context, client *codex.Client, filters types.ModelListOptions) (*types.ModelListResult, error) {
    filters.Cursor = nil
    return client.ListModelsPage(ctx, &filters)
}
```

Follow `NextCursor` with the same filters until it is nil. Bound pagination
and reject repeated cursors. On any error, return the error and keep the
cache stale. Only publish a complete successful refresh. Process subsequent
changes in order. The SDK does not own the cache or switch models.

The buffer accepts 1 to 4096 notifications. On overflow, malformed changes,
undecodable frames or unexpected disconnects, the reader receives a final
`change.Err` matching `codex.ErrModelListStreamGap` before closure. Resubscribe on a
ready connection and refresh every cached list, since a provider ID may
be missing. Cancellation and `Client.Close` close the channel cleanly.

## Thread lifecycle

| Slash command | Typed method | Notes |
|---|---|---|
| `/new` | `Client.StartThread()` | Already available pre-v0.4.0 |
| `/resume` | `Client.ResumeThread()` | Thread.Cwd() returns the app-server's effective cwd at resume |
| `/fork` | `Client.ForkThread()` | Already available |
| `/stop` (one background terminal) | `Client.TerminateBackgroundTerminal(ctx, threadID, processID)` | Requests termination of one schema-proven live process; verify a fresh inventory |
| `/stop` (all background terminals) | `Client.CleanBackgroundTerminals(ctx, threadID)` or `Thread.CleanBackgroundTerminals()` | Requests cleanup in one provider thread; verify the inventory drains |
| — (rollback) | `Thread.Rollback(ctx, numTurns)` | Drops last N turns; does NOT revert file changes |
| — (rename) | `Thread.SetName(ctx, name)` | Emits `thread/name/updated` notification |
| — (steer) | `Thread.Steer(ctx, text)` | Appends to in-flight turn; errors with "no active turn" otherwise |

## Destructive operations

| Slash command | Typed method | Guard |
|---|---|---|
| `/logout` | `Client.Logout(ctx)` | **Invalidates ~/.codex/auth.json.** Call `Close()` after Logout. See `CODEX_SDK_LOGOUT_OK=1` test gating. |
| `/feedback` | `Client.UploadFeedback(ctx, report)` | Sends data to OpenAI servers. `IncludeLogs=true` bundles transcript logs; SDK logs a WARN in that case. |

## Local helpers (no wire method)

These mirror slash commands whose behavior is entirely client-side
(`git diff`, scaffold files) — codex exposes no JSON-RPC equivalent.

### `/diff` → `Thread.GitDiff` (local) or `Client.GitDiffToRemote` (wire)

Two distinct operations:

| Helper | Backing | Diff against |
|---|---|---|
| `Thread.GitDiff(ctx, opts)` | `os/exec git -C <cwd>` | Working tree (staged/unstaged/HEAD, configurable) |
| `Client.GitDiffToRemote(ctx, cwd)` | `gitDiffToRemote` wire method | Remote tracking branch |

`Thread.GitDiff` requires a usable absolute path in the SDK host's filesystem. It takes the path from [the thread's cwd snapshot](thread-options.md#working-directory) and validates host path syntax before invoking Git. Use it when the app-server and SDK refer to the same checkout.

```go
// Local working-tree diff (matches TUI /diff default):
result, _ := thread.GitDiff(ctx, &types.GitDiffOptions{
    Staged:     false,  // unstaged by default
    MaxBytes:   1 << 20, // 1 MiB cap
})
fmt.Println(result.Stdout)

// Remote tracking branch diff (what changed since last push):
remote, _ := client.GitDiffToRemote(ctx, "/abs/path/to/repo")
fmt.Println("HEAD:", remote.Sha)
fmt.Println("vs remote:", remote.Diff)
```

### `/init` → `Client.InitAgentsMD`

```go
_ = client.InitAgentsMD(ctx, "/abs/path/to/repo", nil)
// Refuses to overwrite existing AGENTS.md; pass &InitAgentsMDOptions{Overwrite: true} to force.
// Pass Template: "..." to use custom content.
```

## TUI-only slash commands (no SDK equivalent)

These are interactive-TUI behaviors that have no programmatic
mapping. Callers compose them locally if needed.

| Slash | Why TUI-only |
|---|---|
| `/clear` | TUI screen reset — callers call `ArchiveThread` + `StartThread` |
| `/copy` | Clipboard (TUI-specific) |
| `/exit`, `/quit` | TUI process exit |
| `/mention` | File picker UI; equivalent is `RunOptions.Images` or including file path in prompt text |
| `/plan` | Narrative instruction; compose into prompt text |
| `/personality` | Config write of personality key; use `Client.WriteConfigValue` |
| `/statusline`, `/title` | Config writes; use `Client.WriteConfigValue` |
| `/sandbox-add-read-dir` | Windows-sandbox config; use `Client.WriteConfigValue` |
| `/agent` | Multi-thread TUI switcher; SDK already exposes thread switching via StartThread |

Background terminal methods require `WithExperimentalAPI(true)` on the
client and must be exposed only after `DiscoverRuntimeFeatures` reports the
corresponding inventory, terminate, or clean capability. This prevents a CLI
version guess from becoming a misleading control. Method success is only a
provider acknowledgement; user-visible terminal state remains inventory- or
event-authoritative.

## Design principle: TUI helpers

The SDK ships local-command helpers ONLY for slash commands codex
itself ships. `GitDiff` ↔ `/diff`, `InitAgentsMD` ↔ `/init`.
Anything else (e.g., `git branch`, `git stash`) goes into the
caller's own code — the SDK's scope stays tied to codex's surface.

## Error handling

Three new typed errors in v0.4.0:

```go
// Returned when an RPC requires a capability not negotiated at handshake.
// Example: thread/backgroundTerminals/clean requires WithExperimentalAPI(true).
types.IsFeatureNotEnabledError(err)

// Returned by inventory methods when an MCP server needs OAuth (rare).
types.IsMCPServerOAuthRequiredError(err)

// Returned by Client.InitAgentsMD when AGENTS.md already exists and
// Overwrite=false.
types.IsAGENTSMDExistsError(err)
```

All other errors flow through the existing `*types.RPCError` or
wrapped `fmt.Errorf` chain.

## Version & testing

The [coverage matrix](../tests/coverage_matrix.md) records the historical
command matrix and the focused runtime checks for Codex 0.171.0.

To re-verify schema/parser compatibility against a newer codex release,
run:

```bash
make check-schema-drift
make test-codex-livecli
```

`make test-codex-livecli` requires Codex authentication and runs the strict
schema turn five times. Before spending quota, its integration test verifies that
`codex sandbox -c 'sandbox_mode="workspace-write"' /bin/true` can start the
explicit `workspace-write` sandbox. A failed sandbox preflight is a hard
failure, not a skipped live test; the preflight is bounded, and on Linux the
target reports the known Bubblewrap loopback permission error separately. Its
subprocess wait is also bounded when a sandbox descendant retains output pipes.

To re-capture the v0.4.0 command fixtures, run the opt-in probe:

```bash
CODEX_SDK_PROBE=1 go test -tags=integration -count=1 -p 1 \
  -run TestProbeV040Shapes . -timeout=180s
```

Captured fixtures land under `tests/fixtures/v040_probes/` (PII
redacted, committed to git).
