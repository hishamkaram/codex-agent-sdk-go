// with_approvals demonstrates handling server-initiated approval requests.
//
// The callback shows how to distinguish command approval contexts and
// deny requests when the example has no reviewer to authorize the action.
//
// Run: go run ./examples/with_approvals
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	codex "github.com/hishamkaram/codex-agent-sdk-go"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve working directory: %w", err)
	}
	opts := types.NewCodexOptions().
		WithCwd(cwd).
		WithSandbox(types.SandboxWorkspaceWrite).
		WithApprovalPolicy(types.ApprovalUntrusted).
		WithApprovalCallback(func(_ context.Context, req types.ApprovalRequest) types.ApprovalDecision {
			switch r := req.(type) {
			case *types.CommandExecutionApprovalRequest:
				switch {
				case r.NetworkApprovalContext != nil:
					return types.ApprovalDeny{Reason: "network destination requires separate review"}
				case r.EnvironmentID != nil:
					return types.ApprovalDeny{Reason: "provider environment requires explicit review"}
				case r.Kind == types.CommandApprovalWriteStdin:
					return types.ApprovalDeny{Reason: "terminal input requires separate review"}
				case r.Kind == types.CommandApprovalHumanCommand:
					return types.ApprovalDeny{Reason: "human review is unavailable in this example"}
				case r.Kind == types.CommandApprovalCommand:
					return types.ApprovalDeny{Reason: "command requires explicit review"}
				default:
					return types.ApprovalDeny{Reason: "unsupported command approval kind"}
				}
			case *types.FileChangeApprovalRequest:
				return types.ApprovalDeny{Reason: "file changes require separate review"}
			default:
				return types.ApprovalDeny{Reason: "unsupported request type"}
			}
		})

	client, err := codex.NewClient(ctx, opts)
	if err != nil {
		return err
	}
	if connErr := client.Connect(ctx); connErr != nil {
		return connErr
	}
	defer func() {
		if closeErr := client.Close(context.Background()); closeErr != nil {
			log.Printf("close client: %v", closeErr)
		}
	}()

	thread, err := client.StartThread(ctx, &types.ThreadOptions{
		ApprovalsReviewer: types.ApprovalsReviewerUser,
	})
	if err != nil {
		return err
	}
	turn, err := thread.Run(ctx, "Run `ls` and summarize what files are here.", nil)
	if err != nil {
		return err
	}
	fmt.Println(turn.FinalResponse)
	return nil
}
