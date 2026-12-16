package threadhistory

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func validHistoryID(id string) bool {
	return utf8.ValidString(id) && strings.TrimSpace(id) != ""
}

func validatePageOptions(threadID string, cursor *string, direction types.SortDirection) error {
	if !validHistoryID(threadID) {
		return types.NewThreadHistoryError(types.ThreadHistoryInvalidThreadID, threadID, "thread id must be nonblank UTF-8", nil)
	}
	if cursor != nil && !utf8.ValidString(*cursor) {
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "cursor must be valid UTF-8", nil)
	}
	switch direction {
	case "", types.SortDirectionAsc, types.SortDirectionDesc:
	default:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "invalid history sort direction", nil)
	}
	return nil
}

func pageRPCError(method, threadID string, rpc *jsonrpc.RPCError) error {
	switch {
	case MethodRejected(method, rpc):
		return types.NewThreadHistoryError(types.ThreadHistoryFeatureUnavailable, threadID, method+" unavailable", types.NewRPCError(rpc.Code, rpc.Message, rpc.Data))
	case rpc.Code == -32600 && rpc.Message == "no rollout found for thread id "+threadID:
		return types.NewThreadHistoryError(types.ThreadHistoryNotFound, threadID, rpc.Message, types.NewRPCError(rpc.Code, rpc.Message, rpc.Data))
	case rpc.Message == "ephemeral threads do not support "+method:
		return types.NewThreadHistoryError(types.ThreadHistoryUnsupportedPaging, threadID, "paging requires persisted history", types.NewRPCError(rpc.Code, rpc.Message, rpc.Data))
	default:
		return threadHistoryRPCError(method, threadID, rpc.Code, rpc.Message, rpc.Data)
	}
}

// Turns and items share a page envelope. Each method decodes and validates
// its own rows. Rollback retains its stricter progress and terminal checks.
type historyPage struct {
	Data            []json.RawMessage `json:"data"`
	NextCursor      *string           `json:"nextCursor"`
	BackwardsCursor *string           `json:"backwardsCursor"`
}

func decodeHistoryPage(raw json.RawMessage, limit *uint32) (*historyPage, error) {
	var page historyPage
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	// Codex clamps an explicit zero page size to one.
	if page.Data == nil || limit != nil && uint64(len(page.Data)) > uint64(max(1, *limit)) {
		return nil, errors.New("invalid history data page")
	}
	return &page, nil
}

func validateListedItem(item types.ThreadHistoryItem) error {
	if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Type) == "" {
		return errors.New("missing item ID or type")
	}
	return nil
}
