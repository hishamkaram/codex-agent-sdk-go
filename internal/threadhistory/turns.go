package threadhistory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const listTurnsMethod = "thread/turns/list"

type turnsListParams struct {
	ThreadID string `json:"threadId"`
	types.ThreadTurnsListOptions
}

// ListThreadTurnsPage requests exactly one page. Rollback uses the same wire
// request but requires separate evidence before it can mutate history.
func ListThreadTurnsPage(ctx context.Context, send Send, threadID string, opts *types.ThreadTurnsListOptions) (*types.ThreadTurnsPage, error) {
	params := turnsListParams{ThreadID: threadID}
	if opts != nil {
		params.ThreadTurnsListOptions = *opts
	}
	if err := params.validate(); err != nil {
		return nil, err
	}
	resp, err := send(ctx, listTurnsMethod, params)
	if err != nil {
		return nil, fmt.Errorf("codex.Client.ListThreadTurnsPage: %w", err)
	}
	if resp.Error != nil {
		return nil, turnsListRPCError(threadID, resp.Error)
	}
	page, err := decodeTurnsPage(resp.Result, params.Limit)
	if err != nil {
		return nil, types.NewThreadHistoryError(types.ThreadHistoryMalformed, threadID, "malformed thread/turns/list response", err)
	}
	return page, nil
}

func (p turnsListParams) validate() error {
	if strings.TrimSpace(p.ThreadID) == "" || !utf8.ValidString(p.ThreadID) {
		return types.NewThreadHistoryError(types.ThreadHistoryInvalidThreadID, p.ThreadID, "thread id must be nonblank UTF-8", nil)
	}
	if p.Cursor != nil && !utf8.ValidString(*p.Cursor) {
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, p.ThreadID, "cursor must be valid UTF-8", nil)
	}
	switch p.SortDirection {
	case "", types.SortDirectionAsc, types.SortDirectionDesc:
	default:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, p.ThreadID, "invalid turn sort direction", nil)
	}
	switch p.ItemsView {
	case "", types.TurnItemsViewNotLoaded, types.TurnItemsViewSummary, types.TurnItemsViewFull:
	default:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, p.ThreadID, "invalid turn items view", nil)
	}
	return nil
}

func turnsListRPCError(threadID string, rpc *jsonrpc.RPCError) error {
	switch {
	case MethodRejected(listTurnsMethod, rpc):
		return types.NewThreadHistoryError(types.ThreadHistoryFeatureUnavailable, threadID, listTurnsMethod+" unavailable", types.NewRPCError(rpc.Code, rpc.Message, rpc.Data))
	case rpc.Message == "ephemeral threads do not support "+listTurnsMethod:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "turn paging requires persisted history", types.NewRPCError(rpc.Code, rpc.Message, rpc.Data))
	default:
		return threadHistoryRPCError(listTurnsMethod, threadID, rpc.Code, rpc.Message, rpc.Data)
	}
}

func decodeTurnsPage(raw json.RawMessage, limit *uint32) (*types.ThreadTurnsPage, error) {
	var page struct {
		Data            []json.RawMessage `json:"data"`
		NextCursor      *string           `json:"nextCursor"`
		BackwardsCursor *string           `json:"backwardsCursor"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	// Codex clamps an explicit zero page size to one.
	if page.Data == nil || limit != nil && uint64(len(page.Data)) > uint64(max(1, *limit)) {
		return nil, errors.New("invalid turns data page")
	}
	turns := make([]types.ThreadHistoryTurn, 0, len(page.Data))
	for i, row := range page.Data {
		turn, err := decodeListedTurn(row)
		if err != nil {
			return nil, fmt.Errorf("turn %d: %w", i, err)
		}
		turns = append(turns, turn)
	}
	return &types.ThreadTurnsPage{
		Turns:           turns,
		NextCursor:      page.NextCursor,
		BackwardsCursor: page.BackwardsCursor,
		Raw:             cloneRaw(raw),
	}, nil
}

// A listed Turn requires id, status, and an items array even when the view
// is notLoaded. Keep thread/read's more permissive legacy shape separate.
func decodeListedTurn(raw json.RawMessage) (types.ThreadHistoryTurn, error) {
	var row historyTurnRow
	if err := json.Unmarshal(raw, &row); err != nil {
		return types.ThreadHistoryTurn{}, err
	}
	if strings.TrimSpace(row.ID) == "" || strings.TrimSpace(row.Status) == "" || row.Items == nil {
		return types.ThreadHistoryTurn{}, errors.New("missing turn ID, status, or items")
	}
	turn, err := row.project(raw)
	if err != nil {
		// The legacy decoder includes item bytes in JSONDecodeError.Error.
		// Keep the cause without echoing private inputs in paging diagnostics.
		var decode *types.JSONDecodeError
		if errors.As(err, &decode) {
			return types.ThreadHistoryTurn{}, types.NewJSONDecodeError("", decode.Cause)
		}
		return types.ThreadHistoryTurn{}, err
	}
	for _, item := range turn.Items {
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Type) == "" {
			return types.ThreadHistoryTurn{}, errors.New("missing item ID or type")
		}
	}
	return turn, nil
}
