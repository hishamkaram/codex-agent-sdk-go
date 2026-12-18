package events

import (
	"encoding/json"
	"strings"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

const ReviewerCallMethod = "item/tool/call"

// ParseReviewerCall accepts only the standalone, no-argument function shape.
// In 0.179.0 structuredContent advertises an additional option.
// A text contentItems reply is still valid. Other formats are unknown.
func ParseReviewerCall(raw json.RawMessage) (types.ReviewerCall, bool) {
	fields, ok := jsonrpc.UniqueObject(raw,
		"threadId", "turnId", "callId", "tool", "arguments", "namespace", "supportedResultFormat")
	if !ok || !absentOrNull(fields["namespace"]) || !supportsReviewerText(fields["supportedResultFormat"]) {
		return types.ReviewerCall{}, false
	}
	if args, valid := jsonrpc.UniqueObject(fields["arguments"]); !valid || len(args) != 0 {
		return types.ReviewerCall{}, false
	}
	var call types.ReviewerCall
	for key, dst := range map[string]*string{"threadId": &call.ThreadID, "turnId": &call.TurnID, "callId": &call.CallID, "tool": &call.Tool} {
		if err := json.Unmarshal(fields[key], dst); err != nil || strings.TrimSpace(*dst) == "" {
			return types.ReviewerCall{}, false
		}
	}
	return call, true
}

func absentOrNull(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

func supportsReviewerText(raw json.RawMessage) bool {
	if absentOrNull(raw) {
		return true
	}
	var hint string
	return json.Unmarshal(raw, &hint) == nil && hint == "structuredContent"
}

type reviewerText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type ReviewerReply struct {
	Items   []reviewerText `json:"contentItems"`
	Success bool           `json:"success"`
}

// ReviewerFailure never includes provider data or callback errors.
func ReviewerFailure() ReviewerReply { return ReviewerReply{Items: []reviewerText{}} }

func ReviewerSuccess(result types.ReviewerResult) ReviewerReply {
	return ReviewerReply{Success: true, Items: []reviewerText{{Type: "inputText", Text: result.Text}}}
}
