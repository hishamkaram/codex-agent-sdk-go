package threadhistory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const listItemsMethod = "thread/items/list"

type itemsListParams struct {
	ThreadID      string              `json:"threadId"`
	TurnID        *string             `json:"turnId,omitempty"`
	Limit         *uint32             `json:"limit,omitempty"`
	SortDirection types.SortDirection `json:"sortDirection,omitempty"`
	Cursor        json.RawMessage     `json:"cursor,omitempty"`
}

func ListThreadItemsPage(ctx context.Context, send Send, threadID string, opts *types.ThreadItemsListOptions) (*types.ThreadItemsPage, error) {
	var query types.ThreadItemsListOptions
	if opts != nil {
		query = *opts
	}
	params, err := buildItemsListParams(threadID, query)
	if err != nil {
		return nil, err
	}
	resp, err := send(ctx, listItemsMethod, params)
	if err != nil {
		return nil, fmt.Errorf("codex.Client.ListThreadItemsPage: %w", err)
	}
	if resp.Error != nil {
		return nil, pageRPCError(listItemsMethod, threadID, resp.Error)
	}
	page, err := decodeItemsPage(resp.Result, query)
	if err != nil {
		return nil, types.NewThreadHistoryError(types.ThreadHistoryMalformed, threadID, "malformed thread/items/list response", err)
	}
	return page, nil
}

func buildItemsListParams(threadID string, opts types.ThreadItemsListOptions) (itemsListParams, error) {
	if err := validatePageOptions(threadID, opts.Cursor, opts.SortDirection); err != nil {
		return itemsListParams{}, err
	}
	if opts.TurnID != nil && !validHistoryID(*opts.TurnID) {
		return itemsListParams{}, types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "turn id must be nonblank UTF-8", nil)
	}
	if opts.AnchorItemID != nil && (opts.Cursor != nil || opts.TurnID == nil || !validHistoryID(*opts.AnchorItemID)) {
		return itemsListParams{}, types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "an item anchor requires a nonblank UTF-8 item id, a turn id and no opaque cursor", nil)
	}
	cursor, err := encodeItemCursor(opts)
	if err != nil {
		return itemsListParams{}, fmt.Errorf("encode item cursor: %w", err)
	}
	return itemsListParams{
		ThreadID:      threadID,
		TurnID:        opts.TurnID,
		Limit:         opts.Limit,
		SortDirection: opts.SortDirection,
		Cursor:        cursor,
	}, nil
}

// The wire cursor is either an opaque JSON string or an exclusive anchor.
func encodeItemCursor(opts types.ThreadItemsListOptions) (json.RawMessage, error) {
	switch {
	case opts.AnchorItemID != nil:
		return json.Marshal(struct {
			Type   string `json:"type"`
			ItemID string `json:"itemId"`
		}{Type: "item", ItemID: *opts.AnchorItemID})
	case opts.Cursor != nil:
		return json.Marshal(*opts.Cursor)
	default:
		return nil, nil
	}
}

func decodeItemsPage(raw json.RawMessage, opts types.ThreadItemsListOptions) (*types.ThreadItemsPage, error) {
	page, err := decodeHistoryPage(raw, opts.Limit)
	if err != nil {
		return nil, err
	}
	items := make([]types.ThreadItemEntry, 0, len(page.Data))
	for i, row := range page.Data {
		item, decodeErr := decodeItemEntry(row)
		if decodeErr != nil {
			return nil, fmt.Errorf("entry %d: %w", i, decodeErr)
		}
		if opts.TurnID != nil && item.TurnID != *opts.TurnID {
			return nil, fmt.Errorf("entry %d is outside the requested turn", i)
		}
		if opts.AnchorItemID != nil && item.Item.ID == *opts.AnchorItemID {
			return nil, fmt.Errorf("entry %d repeats the exclusive anchor", i)
		}
		items = append(items, item)
	}
	return &types.ThreadItemsPage{
		Items:           items,
		NextCursor:      page.NextCursor,
		BackwardsCursor: page.BackwardsCursor,
		Raw:             cloneRaw(raw),
	}, nil
}

func decodeItemEntry(raw json.RawMessage) (types.ThreadItemEntry, error) {
	var entry struct {
		TurnID        string          `json:"turnId"`
		Item          json.RawMessage `json:"item"`
		StartedAtMS   *int64          `json:"startedAtMs"`
		CompletedAtMS *int64          `json:"completedAtMs"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return types.ThreadItemEntry{}, err
	}
	if strings.TrimSpace(entry.TurnID) == "" {
		return types.ThreadItemEntry{}, errors.New("missing item turn ID")
	}
	item, err := decodeHistoryItem(entry.Item)
	if err != nil {
		return types.ThreadItemEntry{}, err
	}
	if err := validateListedItem(item); err != nil {
		return types.ThreadItemEntry{}, err
	}
	return types.ThreadItemEntry{
		TurnID:        entry.TurnID,
		Item:          item,
		StartedAtMS:   entry.StartedAtMS,
		CompletedAtMS: entry.CompletedAtMS,
		Raw:           cloneRaw(raw),
	}, nil
}
