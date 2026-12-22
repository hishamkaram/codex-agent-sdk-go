package codex

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Reduced from 0.180.0-alpha.19's experimental schema. The peer itself
// reports an older CLI version and always starts one ordinary thread.
func projectTrustSchemas() map[string]string {
	const params = `{"type":"object","properties":{"disableImplicitProjectTrust":{"type":"boolean"}}}`
	return map[string]string{
		"v2/ThreadStartParams.json": params,
		"ClientRequest.json": `{"oneOf":[{"type":"object","required":["method","id","params"],"properties":{
			"method":{"type":"string","enum":["thread/start"]},"id":{"$ref":"#/definitions/RequestId"},
			"params":{"$ref":"#/definitions/ThreadStartParams"}}}],
			"definitions":{"ThreadStartParams":` + params + `}}`,
	}
}

func TestProjectTrustGuardRequiresConnectedProof(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"disabled", "old", "wrong executable", "unreadable", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			schemas := projectTrustSchemas()
			switch mode {
			case "old":
				schemas["v2/ThreadStartParams.json"] = `{"type":"object","properties":{}}`
			case "unreadable":
				schemas["ClientRequest.json"] = `{"oneOf":"PRIVATE"}`
			}
			var launch *types.CodexOptions
			client, peer := connectReviewerPeer(t, "trust", mode != "disabled", schemas, func(o *types.CodexOptions) {
				launch = o
				if mode == "wrong executable" {
					wrapper := filepath.Join(t.TempDir(), "PRIVATE")
					writeClientExecutable(t, wrapper, fmt.Sprintf("#!/bin/sh\nexec %q \"$@\"\n", o.CLIPath))
					o.WithCLIPath(wrapper)
				}
			})
			// Changing launch options cannot retroactively negotiate the feature.
			launch.WithExperimentalAPI(true)
			ctx, cancel := context.WithCancel(approvedPlanContext(t))
			defer cancel()
			if mode == "canceled" {
				cancel()
			}
			got, err := client.StartThread(ctx, &types.ThreadOptions{Cwd: "/PRIVATE", DisableImplicitProjectTrust: true})
			if got != nil || err == nil || strings.Contains(err.Error(), "PRIVATE") || client.SessionID() != "ordinary" {
				t.Fatalf("unverified start: %v, session %q", err, client.SessionID())
			}
			var unsupported *types.UnsupportedProjectTrustGuardError
			switch mode {
			case "disabled":
				if !types.IsFeatureNotEnabledError(err) || readProgramProbeCount(t, peer.probes) != 0 {
					t.Fatal(err)
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) || errors.As(err, &unsupported) {
					t.Fatal(err)
				}
			default:
				if !errors.As(err, &unsupported) || !errors.Is(err, ErrRuntimeControlsUnsupported) {
					t.Fatalf("unclassified schema failure: %v", err)
				}
			}
			starts := approvedPlanPeerCalls(t, peer, "thread/start")
			if len(starts) != 1 {
				t.Fatalf("unexpected start or fallback: %s", starts)
			}
			assertThreadConfigJSON(t, starts[0], `{"sandbox":"read-only","approvalPolicy":"on-request"}`)
		})
	}
}

func TestProjectTrustGuardWireAndRegistration(t *testing.T) {
	t.Parallel()
	client, peer := connectReviewerPeer(t, "trust", true, projectTrustSchemas(), nil)
	ctx := approvedPlanContext(t)
	if readProgramProbeCount(t, peer.probes) != 0 {
		t.Fatal("ordinary start probed an experimental schema")
	}
	opts := &types.ThreadOptions{
		Cwd: "/project", Sandbox: types.SandboxDangerFullAccess,
		DisableImplicitProjectTrust: true, VerifyPolicy: true,
	}
	got, err := client.StartThread(ctx, opts)
	var rpc *types.RPCError
	if got != nil || !errors.As(err, &rpc) || rpc.Code != -32600 || rpc.Message != "thread start would implicitly trust the project" ||
		string(rpc.Data) != `{"reason":"fixture"}` || strings.Contains(err.Error(), rpc.Message) || client.SessionID() != "ordinary" {
		t.Fatalf("provider rejection lost or registered: %v, session %q", err, client.SessionID())
	}
	if fork, result, forkErr := client.ForkThread(ctx, "ordinary", opts); fork != nil || result != nil || forkErr == nil {
		t.Fatal("guarded fork accepted")
	}
	if forks := approvedPlanPeerCalls(t, peer, "thread/fork"); len(forks) != 0 {
		t.Fatalf("sent unsupported fork: %s", forks)
	}

	opts.Sandbox = types.SandboxReadOnly
	opts.ApprovalPolicy = types.ApprovalNever
	mismatch, err := client.StartThread(ctx, opts)
	if mismatch != nil || client.SessionID() != "ordinary" {
		t.Fatal("policy mismatch registered")
	}
	assertThreadPolicyMismatch(t, err, "guarded", "approvalPolicy")
	opts.ApprovalPolicy = types.ApprovalOnRequest
	thread, err := client.StartThread(ctx, opts)
	if err != nil || thread == nil || thread.ID() != "guarded" || client.SessionID() != "guarded" ||
		thread.Policy().Sandbox.Type != types.SandboxPolicyReadOnly {
		t.Fatalf("verified start: %v, session %q", err, client.SessionID())
	}
	if calls := readProgramProbeCount(t, peer.probes); calls != 1 {
		t.Fatalf("experimental schema calls: %d", calls)
	}
	starts := approvedPlanPeerCalls(t, peer, "thread/start")
	if len(starts) != 4 {
		t.Fatalf("unexpected start count or fallback: %s", starts)
	}
	assertThreadConfigJSON(t, starts[0], `{"sandbox":"read-only","approvalPolicy":"on-request"}`)
	assertThreadConfigJSON(t, starts[1], `{"cwd":"/project","sandbox":"danger-full-access","approvalPolicy":"on-request","disableImplicitProjectTrust":true}`)
	assertThreadConfigJSON(t, starts[2], `{"cwd":"/project","sandbox":"read-only","approvalPolicy":"never","disableImplicitProjectTrust":true}`)
	assertThreadConfigJSON(t, starts[3], `{"cwd":"/project","sandbox":"read-only","approvalPolicy":"on-request","disableImplicitProjectTrust":true}`)

	// A new connection must prove support even when it runs the same binary.
	older, oldPeer := connectReviewerPeer(t, "trust", true, reviewerPeerSchemas(), nil)
	if got, err := older.StartThread(ctx, opts); got != nil || !errors.Is(err, ErrRuntimeControlsUnsupported) {
		t.Fatalf("accepted a different connection's proof: %v", err)
	}
	if calls := approvedPlanPeerCalls(t, oldPeer, "thread/start"); len(calls) != 1 || readProgramProbeCount(t, oldPeer.probes) != 1 {
		t.Fatal("older connection sent a guarded start or failed to probe")
	}
}
