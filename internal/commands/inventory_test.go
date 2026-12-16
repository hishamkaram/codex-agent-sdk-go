package commands

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListSkillsUsesDefaultCwd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		cwd  string
		want string
	}{
		{
			name: "empty options",
			want: `{}`,
		},
		{
			name: "default cwd",
			cwd:  "/repo/subdir",
			want: `{"cwds":["/repo/subdir"]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var called bool
			send := func(_ context.Context, callerName, method string, params any) (json.RawMessage, error) {
				called = true
				if callerName != "ListSkills" || method != "skills/list" {
					t.Fatalf("caller/method = %q/%q, want ListSkills/skills/list", callerName, method)
				}
				got, err := json.Marshal(params)
				if err != nil || string(got) != tt.want {
					t.Fatalf("params = %s, %v, want %s", got, err, tt.want)
				}
				return json.RawMessage(`{"data":[]}`), nil
			}
			if _, err := ListSkills(t.Context(), send, tt.cwd); err != nil {
				t.Fatal(err)
			}
			if !called {
				t.Fatal("ListSkills did not send its request")
			}
		})
	}
}

func TestListSkillsWithOptionsSnapshotsCallerOptions(t *testing.T) {
	t.Parallel()
	forceReload := true
	opts := &types.SkillsListOptions{Cwds: []string{"/proj/b", "/proj/a"}, ForceReload: &forceReload}
	send := func(_ context.Context, _, _ string, params any) (json.RawMessage, error) {
		opts.Cwds[0] = "/mutated"
		forceReload = false
		got, err := json.Marshal(params)
		const want = `{"cwds":["/proj/b","/proj/a"],"forceReload":true}`
		if err != nil || string(got) != want {
			t.Fatalf("params after caller mutation = %s, %v, want %s", got, err, want)
		}
		return json.RawMessage(`{"data":[]}`), nil
	}
	if _, err := ListSkillsWithOptions(t.Context(), send, opts); err != nil {
		t.Fatal(err)
	}
}

func TestListMCPServerStatusPageSnapshotsConnector(t *testing.T) {
	t.Parallel()
	id := "finder"
	send := func(_ context.Context, _, _ string, params any) (json.RawMessage, error) {
		id = "changed"
		got, err := json.Marshal(params)
		if err != nil || string(got) != `{"connectorId":"finder"}` {
			t.Fatalf("connector changed before send: %s, %v", got, err)
		}
		return json.RawMessage(`{"data":[{"name":"shared","tools":{"search":{"_meta":{"connector_id":"finder"}}}}]}`), nil
	}
	page, err := ListMCPServerStatusPage(t.Context(), send, &types.MCPServerStatusListOptions{ConnectorID: &id})
	if err != nil || len(page.Data) != 1 || page.Data[0].Tools["search"] == nil {
		t.Fatalf("connector changed during request: %v", err)
	}
}
