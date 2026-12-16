# v0.4.0 Coverage Matrix

One row per (method × variant/error-path) per
`feedback_integration_tests_complete.md` — every code path in the
v0.4.0 surface has a live-CLI integration test or an explicit
`TEST-DEFERRED-vX.Y` annotation with rationale.

The full command matrix was verified against **codex 0.121.0** on
**2026-04-19**. Historical parser validation covered Codex 0.144.1 on
**2026-07-12**. See the [Codex 0.171.0 contracts](#codex-01710-contracts)
for the pinned schema baseline and the [Codex 0.172.0 runtime checks](#codex-01720-runtime-checks)
for newer provider behavior.

## Legend

| Symbol | Meaning |
|---|---|
| ✅ | Test exists, passes 5-consecutive stress runs |
| 🔒 | Gated on `CODEX_SDK_RUN_TURNS=1` (quota) |
| 🔐 | Gated on destructive env (e.g., `CODEX_SDK_LOGOUT_OK=1`) |
| 🟡 | Test exists but documents an upstream quirk (skip path) |
| ⏭ | `TEST-DEFERRED-vX.Y` with rationale |

## Read-only client methods (Batch 2)

| Method | Variant / Path | Test | Status |
|---|---|---|---|
| `ReadConfig` | happy path | `TestIntCmd_ReadConfig_Happy` | ✅ |
| `ReadConfig` | closed client | `TestIntCmd_ReadConfig_ClosedClient` | ✅ |
| `ReadConfig` | concurrent with other op | `TestIntCmd_ReadConfig_ConcurrentDuringTurn` | ✅ |
| `ListModels` | happy path | `TestIntCmd_ListModels_Happy` | ✅ |
| `ListModels` | closed client | `TestIntCmd_ListModels_ClosedClient` | ✅ |
| `ListModels` | 8-goroutine race | `TestIntCmd_ListModels_RaceUnderConcurrency` | ✅ |
| `ListExperimentalFeatures` | happy path | `TestIntCmd_ListExperimentalFeatures_Happy` | ✅ |
| `ListExperimentalFeatures` | closed client | `TestIntCmd_ListExperimentalFeatures_ClosedClient` | ✅ |
| `ListMCPServerStatus` | happy path | `TestIntCmd_ListMCPServerStatus_Happy` | ✅ |
| `ListMCPServerStatus` | closed client | `TestIntCmd_ListMCPServerStatus_ClosedClient` | ✅ |
| `ListMCPServerStatus` | OAuth-pending server (`authStatus=notLoggedIn`) | `TestIntCmd_ListMCPServerStatus_OAuthPending` | ✅ |
| `ListApps` | Native app metadata projection when available, typed provider errors otherwise | `TestIntCmd_ListApps_HappyOrAuthError` | ✅ |
| `ListApps` / `ListAppsPage` | Controlled peer coverage for app metadata, cursor/filters, bounds, and failed pages | `TestListApps*` | ✅ |
| `ListApps` | closed client | `TestIntCmd_ListApps_ClosedClient` | ✅ |
| `ListSkills` | happy path | `TestIntCmd_ListSkills_Happy` | ✅ |
| `ListSkills` | closed client | `TestIntCmd_ListSkills_ClosedClient` | ✅ |
| `ReadAccount` | happy path | `TestIntCmd_ReadAccount_Happy` | ✅ |
| `ReadAccount` | closed client | `TestIntCmd_ReadAccount_ClosedClient` | ✅ |
| `ReadRateLimits` | happy path | `TestIntCmd_ReadRateLimits_Happy` | ✅ |
| `ReadRateLimits` | closed client | `TestIntCmd_ReadRateLimits_ClosedClient` | ✅ |
| `GetAuthStatus` | happy path | `TestIntCmd_GetAuthStatus_Happy` | ✅ |
| `GetAuthStatus` | closed client | `TestIntCmd_GetAuthStatus_ClosedClient` | ✅ |

## Mutating client methods (Batch 3)

| Method | Variant / Path | Test | Status |
|---|---|---|---|
| `WriteConfigValue` | round-trip (model) | `TestIntCmd_WriteConfigValue_RoundTrip` | ✅ |
| `WriteConfigValue` | unknown key | `TestIntCmd_WriteConfigValue_UnknownKey` | ✅ |
| `WriteConfigValue` | empty keyPath | `TestIntCmd_WriteConfigValue_EmptyKeyPath` | ✅ |
| `SetModel` | round-trip | `TestIntCmd_SetModel_RoundTrip` | ✅ |
| `SetApprovalPolicy` | round-trip | `TestIntCmd_SetApprovalPolicy_RoundTrip` | ✅ |
| `SetSandbox` | round-trip | `TestIntCmd_SetSandbox_RoundTrip` | ✅ |
| `WriteConfigBatch` | 2-key happy | `TestIntCmd_WriteConfigBatch_Happy` | ✅ |
| `WriteConfigBatch` | empty edits | `TestIntCmd_WriteConfigBatch_EmptyEdits` | ✅ |
| `SetExperimentalFeature` | toggle on/off | `TestIntCmd_SetExperimentalFeature_ToggleOnOff` | ✅ |
| `SetExperimentalFeature` | formerly unsupported feature | `TestIntCmd_SetExperimentalFeature_FormerlyUnsupportedFeature` | ✅ |
| `SetExperimentalFeature` | empty name | `TestIntCmd_SetExperimentalFeature_EmptyName` | ✅ |
| `SetExperimentalFeatures` | bulk toggle + restore | `TestIntCmd_SetExperimentalFeatures_Bulk` | ✅ |
| `SetExperimentalFeatures` | empty map (no-op probe) | `TestIntCmd_SetExperimentalFeatures_EmptyMap` | ✅ |
| `UploadFeedback` | minimal | `TestIntCmd_UploadFeedback_Minimal` | 🔐 gated `CODEX_SDK_FEEDBACK_OK=1` |
| `UploadFeedback` | empty Classification | `TestIntCmd_UploadFeedback_EmptyClassification` | ✅ |
| `Logout` | happy + post-auth check | `TestIntCmd_Logout_Behavior` | 🔐 gated `CODEX_SDK_LOGOUT_OK=1` |
| `Thread.Rollback` | numTurns=0 (input validation) | `TestIntCmd_ThreadRollback_NumTurnsZero` | ✅ |
| `Thread.Rollback` | larger-than-history | `TestIntCmd_ThreadRollback_LargerThanHistory` | ✅ |
| `Thread.SetName` | happy path | `TestIntCmd_ThreadSetName_Happy` | ✅ |
| `Thread.SetName` | empty name | `TestIntCmd_ThreadSetName_EmptyName` | ✅ |
| `Thread.Steer` | no active turn | `TestIntCmd_ThreadSteer_NoActiveTurn` | ✅ |
| `Thread.Steer` | happy with active turn | `TestIntCmd_ThreadSteer_ActiveRunStreamed` | 🔒 |
| `Thread.CleanBackgroundTerminals` | feature not enabled | `TestIntCmd_CleanBackgroundTerminals_FeatureNotEnabled` | ✅ |
| `Thread.CleanBackgroundTerminals` | happy with capability | `TestIntCmd_CleanBackgroundTerminals_HappyWithCapability` | ✅ |

## Async pair — Compact + Review (Batch 4)

| Method | Variant / Path | Test | Status |
|---|---|---|---|
| `Thread.Compact` | empty-thread ack | `TestIntCmd_Compact_EmptyThreadAckSucceeds` | ✅ |
| `Thread.Compact` | in-flight second call rejected | `TestIntCmd_Compact_InFlightSecondCallRejected` | ✅ |
| `CompactResult.Wait` | ctx-cancel + re-enter | `TestIntCmd_CompactResult_WaitCtxCancelAndReEnter` | ✅ |
| `Thread.Summarize` | alias for Compact | `TestIntCmd_Summarize_IsAliasForCompact` | ✅ |
| `Thread.Compact` | populated thread, Wait success | — | 🟡 codex 0.121.0 does NOT reliably emit `thread/compacted` — see `TestIntInteract_CompactThenRun` for graceful-skip test |
| `Thread.StartReview` | target required | `TestIntCmd_StartReview_TargetRequired` | ✅ |
| `Thread.StartReview` | commit target (invalid SHA) | `TestIntCmd_StartReview_CommitTarget` | ✅ |
| `Thread.StartReview` | uncommittedChanges detached | `TestIntCmd_StartReview_UncommittedChanges_Detached` | 🔒 |

## TUI parity helpers (Batch 5)

| Method | Variant / Path | Test | Status |
|---|---|---|---|
| `Thread.GitDiff` | clean repo | `TestThread_GitDiff_CleanRepoIsEmpty` | ✅ (unit) |
| `Thread.GitDiff` | unstaged change | `TestThread_GitDiff_UnstagedChange` | ✅ (unit) |
| `Thread.GitDiff` | staged only | `TestThread_GitDiff_StagedOnly` | ✅ (unit) |
| `Thread.GitDiff` | IncludeAll (HEAD) | `TestThread_GitDiff_IncludeAll` | ✅ (unit) |
| `Thread.GitDiff` | StatusOnly (porcelain) | `TestThread_GitDiff_StatusOnly` | ✅ (unit) |
| `Thread.GitDiff` | MaxBytes truncation | `TestThread_GitDiff_MaxBytesTruncation` | ✅ (unit) |
| `Thread.GitDiff` | non-git cwd | `TestThread_GitDiff_NonGitCwd` | ✅ (unit) |
| `Thread.GitDiff` | empty cwd | `TestThread_GitDiff_EmptyCwdErrors` | ✅ (unit) |
| `Thread.GitDiff` | closed thread | `TestThread_GitDiff_ClosedThreadErrors` | ✅ (unit) |
| `Client.GitDiffToRemote` | empty cwd | `TestIntCmd_GitDiffToRemote_EmptyCwd` | ✅ |
| `Client.GitDiffToRemote` | non-git dir | `TestIntCmd_GitDiffToRemote_NonGitDir` | ✅ |
| `Client.GitDiffToRemote` | real repo | `TestIntCmd_GitDiffToRemote_RealRepo` | ✅ |
| `Client.InitAgentsMD` | fresh dir | `TestInitAgentsMD_FreshDir` | ✅ (unit) |
| `Client.InitAgentsMD` | refuses existing | `TestInitAgentsMD_RefusesExistingDefault` | ✅ (unit) |
| `Client.InitAgentsMD` | Overwrite=true | `TestInitAgentsMD_OverwriteTrue` | ✅ (unit) |
| `Client.InitAgentsMD` | custom template | `TestInitAgentsMD_CustomTemplate` | ✅ (unit) |
| `Client.InitAgentsMD` | nonexistent dir | `TestInitAgentsMD_NonExistentDir` | ✅ (unit) |
| `Client.InitAgentsMD` | file-not-dir | `TestInitAgentsMD_NotADirectory` | ✅ (unit) |
| `Client.InitAgentsMD` | empty dir | `TestInitAgentsMD_EmptyDirErrors` | ✅ (unit) |

## Cross-cutting interactions (Batch 6)

| Scenario | Test | Status |
|---|---|---|
| Concurrent reads across 4 RPCs × 4 goroutines | `TestIntInteract_ConcurrentReads_NoRace` | ✅ |
| WriteConfig during concurrent reads | `TestIntInteract_WriteConfig_DuringConcurrentReads` | ✅ |
| ReadConfig → Write → ReadConfig round-trip | `TestIntInteract_ConfigReadWriteRoundTrip` | ✅ |
| Rollback → Run new turn | `TestIntInteract_RollbackThenRun` | 🔒 |
| Compact → Run new turn | `TestIntInteract_CompactThenRun` | 🟡 codex 0.121.0 quirk — graceful skip |
| Interrupt with no active turn → subsequent op works | `TestIntInteract_InterruptNoActiveTurn` | ✅ |
| Batch write vs serial write equivalence | `TestIntInteract_BatchVsSerialEquivalence` | ✅ |
| Effective thread cwd, legacy fallback, and unusable local paths | `TestClient_EffectiveThreadCwd`, `TestClient_LegacyResumeDoesNotUseLaunchCwd`, `TestThread_GitDiffUsesProviderCwd`, `TestThread_GitDiffRejectsUnusableCwdBeforeGit` | ✅ (unit) |
| Persisted resume and fork checkout, loaded resume cwd readback, and local diff | `TestIntInteract_ThreadCwd_ProviderReadback` | 🔒 (one seed turn) |
| WriteConfigValue(`hooks.*`) while HookCallback active | `TestIntegration_HookCallbackBlocksHooksConfigWrites` | ✅ |

## Summary

- **Total integration tests**: 78 (across 4 test files)
- **Total unit tests added for v0.4.0**: 52
- **Stress**: every batch passes 3-5 consecutive `-count=5` runs clean
- **Upstream quirks documented**: 3 (Compact notification, ListApps 403, Detached review needs rollout)
- **Deferred with rationale**: 0

## How to run

```bash
# No-quota subset (every read-only + most mutating methods, ~70 tests, ~60s)
go test -tags=integration -race -count=1 -p 1 ./tests/... -timeout=300s

# With quota (adds Compact, Steer, Review, Rollback+Run, ~5 more tests, ~500 tokens)
CODEX_SDK_RUN_TURNS=1 go test -tags=integration -race -count=1 -p 1 ./tests/... -timeout=600s

# Full stress (5-clean per stress-test-flake-fixes rule)
go test -tags=integration -race -count=5 -p 1 ./tests/... -timeout=900s

# Destructive (only when you want to validate Logout / Feedback wire)
CODEX_SDK_LOGOUT_OK=1 CODEX_SDK_FEEDBACK_OK=1 \
  go test -tags=integration -race -count=1 -p 1 ./tests/... -timeout=300s

# Wire-shape probe (regenerate fixtures; opt-in)
CODEX_SDK_PROBE=1 go test -tags=integration -count=1 -p 1 -run TestProbeV040Shapes . -timeout=180s
```

## Native MCP startup readiness

`TestCodex0172MCPStartupReadiness` uses an isolated Codex home and local
stdio fixtures. It checks the warm-cache optional and required startup paths
and the optional server's first tool call. It runs without authentication.

```bash
CODEX_SDK_0172_CLI=/absolute/path/to/codex \
  GOWORK=off go test -race -v -tags=integration -count=1 . -run '^TestCodex0172MCPStartupReadiness$'
```

`TestCodexMCPStartupReadinessEpochs` checks the compatibility guard and
required-only behavior on 0.144.1 and 0.157.1, and explicit readiness on
0.158.0 and 0.171.0. Supply the available native binaries individually with
`CODEX_SDK_0144_CLI`, `CODEX_SDK_0157_CLI`, `CODEX_SDK_0158_CLI`, or
`CODEX_SDK_0171_CLI`.

## Codex 0.171.0 contracts

`make verify` checks the pinned stable v2 schema and deterministic protocol
fixtures. `make check-schema-drift` compares a matching installed CLI with
the vendored snapshot.

| Behavior | Evidence |
|---|---|
| Persisted sandbox default | `TestCodex0171SandboxConfiguration` reads the typed and raw configuration before and after a write and after restart. |
| MCP start configuration | `TestCodex0171MCPConfiguration` discovers tools from inert local stdio and HTTP servers that require a sentinel env value and synthetic HTTP headers and token. |
| Inventory pagination | Strict peers verify opaque cursors, both pages, and atomic failure. |
| Approved-plan handoff | `TestCodex0171ApprovedPlanHandoff` uses one benign authenticated turn on a fresh destination. |

Run the isolated config and MCP checks against a directly launched native
binary. Set `CODEX_SDK_0171_AUTH_FILE` to an existing Codex auth file only when
running the handoff test. That test stages a private copy in its disposable
Codex home.

```bash
CODEX_SDK_0171_CLI=/absolute/path/to/codex \
  GOWORK=off go test -tags=integration -count=1 ./tests -run '^TestCodex0171(SandboxConfiguration|MCPConfiguration|ApprovedPlanHandoff)$' -v
```

## Codex 0.172.0 runtime checks

### Config write overrides

`TestCodex0172ConfigWriteOverride` uses a native Codex 0.172.0 executable and a
disposable `HOME` and `CODEX_HOME` without authentication. It verifies that
`WriteConfigValue` returns the session override metadata, both writes persist,
`SetModel` returns a typed override error, and `ReadConfig` still reports the
effective session model.

```bash
CODEX_SDK_0172_CLI=/absolute/path/to/codex \
  GOWORK=off go test -race -v -tags=integration -count=1 ./tests -run '^TestCodex0172ConfigWriteOverride$'
```

### Model capability inventory

Unit and peer fixtures (`types/models_test.go` and `model_inventory_test.go`)
cover the 0.171.0 and 0.172.0 metadata shapes, older omissions, deprecated
fields, unknown enum values, nulls and explicit empty lists. Both public list
methods preserve metadata across pages. Existing `commands_test.go` tests
cover legacy terminal replies, pagination limits, order, and RPC and
cancellation errors.

| Behavior | Evidence |
|---|---|
| Model capability inventory projection | `TestCodex0172ModelInventoryWireProjection` compares a raw first page of `model/list` metadata against `Client.ListModels` and `Client.ListModelsPage` by model ID on native Codex 0.172.0 and records fields absent from the sample as unobserved. |

Run the read-only comparison against Codex 0.172.0. Set
`CODEX_SDK_0172_AUTH_FILE` for an authenticated catalog sample in the
disposable Codex home.

```bash
CODEX_SDK_0172_CLI=/absolute/path/to/codex \
  GOWORK=off go test -tags=integration -count=1 . -run '^TestCodex0172ModelInventoryWireProjection$' -v
```

### Scoped skill inventory

| Behavior | Evidence |
|---|---|
| Scoped skill inventory and reload | `TestCodex0172SkillInventoryAndReload` queries two isolated local projects with inert fixture skills over one SDK connection, edits one skill on disk, calls `ListSkillsWithOptions` with `ForceReload: true`, confirms updated contents and project association, and confirms `ListSkills` preserves `DefaultCwd`. Plugin-owned metadata (`pluginId`, legacy `shortDescription`, `iconSmallUrl`, `iconLargeUrl`), nullable/omitted legacy fields, duplicate names across groups, dependencies, and independent parse errors are verified separately through independent Codex 0.172.0 schema fixtures without requiring external plugin installation. |

Run the isolated skill inventory check against a directly launched native
Codex 0.172.0 binary:

```bash
CODEX_SDK_0172_CLI=/absolute/path/to/codex \
  GOWORK=off go test -tags=integration -count=1 ./tests -run '^TestCodex0172SkillInventoryAndReload$' -v
```

## Codex 0.177.3 service tiers

`TestCodex01773ServiceTier` requires an authenticated ChatGPT account using
the OpenAI provider. Opt in only when authorized to consume two standard
turns. The test uses a temporary working directory, checks native reset
normalization and the provider catalog, requests standard speed and
checks the loaded thread's tier after each turn. It archives the persisted
test thread. It does not request an accelerated tier or verify billing.

```bash
CODEX_SDK_0177_3_CLI=/absolute/path/to/codex \
CODEX_SDK_LIVE_STANDARD_TURNS=1 \
go test -tags=integration -count=1 -run '^TestCodex01773ServiceTier$' -v .
```

Independent fake-peer tests cover distinct IDs, per-turn scope, old peers
and rejected lifecycle overrides. See [service tiers](../docs/thread-options.md#service-tiers).
