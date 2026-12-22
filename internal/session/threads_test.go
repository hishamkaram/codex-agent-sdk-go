package session

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestExtractThreadModel(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"thread":{"id":"thread-1"},"model":"provider-model"}`)
	if got := extractThreadModel(raw); got != "provider-model" {
		t.Fatalf("extractThreadModel() = %q, want provider-model", got)
	}
}

func TestGuardedStartRejectionRedactsDiagnostics(t *testing.T) {
	t.Parallel()
	rpc := types.NewRPCError(-32600, "PRIVATE project", []byte(`{"config":"PRIVATE"}`))
	err := &guardedStartError{rpc: rpc}
	var got *types.RPCError
	if !errors.As(err, &got) || got != rpc || strings.Contains(err.Error(), "PRIVATE") {
		t.Fatal("guarded start rejection lost error identity or exposed provider data")
	}
}
