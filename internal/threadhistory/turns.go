package threadhistory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
		return nil, pageRPCError(listTurnsMethod, threadID, resp.Error)
	}
	page, err := decodeTurnsPage(resp.Result, params.Limit)
	if err != nil {
		return nil, types.NewThreadHistoryError(types.ThreadHistoryMalformed, threadID, "malformed thread/turns/list response", err)
	}
	return page, nil
}

func (p turnsListParams) validate() error {
	if err := validatePageOptions(p.ThreadID, p.Cursor, p.SortDirection); err != nil {
		return err
	}
	switch p.ItemsView {
	case "", types.TurnItemsViewNotLoaded, types.TurnItemsViewSummary, types.TurnItemsViewFull:
	default:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, p.ThreadID, "invalid turn items view", nil)
	}
	return nil
}

func decodeTurnsPage(raw json.RawMessage, limit *uint32) (*types.ThreadTurnsPage, error) {
	page, err := decodeHistoryPage(raw, limit)
	if err != nil {
		return nil, err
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
		if itemErr := validateListedItem(item); itemErr != nil {
			return types.ThreadHistoryTurn{}, itemErr
		}
	}
	return turn, nil
}
