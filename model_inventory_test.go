package codex

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestListModelsAndPageProjectCapabilityMetadata(t *testing.T) {
	t.Parallel()

	const cursor = "cap /+ page-2=="
	c, server := setupMockClient(t, types.NewCodexOptions(), func(req jsonrpc.Request) jsonrpc.Response {
		var params struct {
			Cursor *string `json:"cursor"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "invalid params"}}
		}
		switch {
		case params.Cursor == nil:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{
				"data":[{"id":"first","multiAgentVersion":"v1"}],"nextCursor":"cap /+ page-2=="
			}`)}
		case *params.Cursor == cursor:
			return jsonrpc.Response{ID: req.ID, Result: json.RawMessage(`{
				"data":[{"id":"second","availableAccessPrograms":{"cyber":["standard"],"daybreakAvailability":"available"}}],
				"nextCursor":null
			}`)}
		default:
			return jsonrpc.Response{ID: req.ID, Error: &jsonrpc.RPCError{Code: -32602, Message: "unexpected cursor"}}
		}
	})

	full, err := c.ListModels(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.ListModelsPage(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.ListModelsPage(t.Context(), &types.ModelListOptions{Cursor: first.NextCursor})
	if err != nil {
		t.Fatal(err)
	}

	for _, models := range [][]types.ModelInfo{full, slices.Concat(first.Data, second.Data)} {
		if len(models) != 2 || models[0].ID != "first" || models[1].ID != "second" {
			t.Fatalf("inventory = %#v, want first and second model in server order", models)
		}
		if version := models[0].MultiAgentVersion; version == nil || *version != types.MultiAgentVersionV1 {
			t.Fatalf("first model multi-agent version = %v, want v1", version)
		}
		access := models[1].AvailableAccessPrograms
		if access == nil || !slices.Equal(access.Cyber, []types.CyberAccessProgram{types.CyberAccessProgramStandard}) ||
			access.DaybreakAvailability == nil || *access.DaybreakAvailability != types.DaybreakAvailabilityAvailable {
			t.Fatalf("second model access programs = %#v, want advertised availability and program", access)
		}
	}

	wire := observedThreadRequests(t, server)
	assertThreadRequestMethods(t, wire, "model/list", "model/list", "model/list", "model/list")
	assertThreadConfigJSON(t, wire[0].Params, `{}`)
	assertThreadConfigJSON(t, wire[1].Params, `{"cursor":"cap /+ page-2=="}`)
	assertThreadConfigJSON(t, wire[2].Params, `{}`)
	assertThreadConfigJSON(t, wire[3].Params, `{"cursor":"cap /+ page-2=="}`)
}
