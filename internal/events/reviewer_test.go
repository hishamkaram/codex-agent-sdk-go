package events

import (
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func TestParseReviewerCall(t *testing.T) {
	t.Parallel()
	const valid = `"threadId":"t","turnId":"u","callId":"c","tool":"get_evidence"`
	want := types.ReviewerCall{ThreadID: "t", TurnID: "u", CallID: "c", Tool: "get_evidence"}
	for _, fields := range []string{
		`"arguments":{}`,
		`"arguments":{},"namespace":null,"supportedResultFormat":null`,
		`"arguments":{},"supportedResultFormat":"structuredContent"`,
	} {
		got, ok := ParseReviewerCall([]byte("{" + valid + "," + fields + "}"))
		if !ok || got != want {
			t.Errorf("rejected valid call %s", fields)
		}
	}
	for _, fields := range []string{
		valid, valid + `,"arguments":null`, valid + `,"arguments":[]`, valid + `,"arguments":{"file":"private"}`,
		valid + `,"arguments":{},"namespace":""`, valid + `,"arguments":{},"namespace":"other"`,
		valid + `,"arguments":{},"supportedResultFormat":"other"`, valid + `,"arguments":{},"supportedResultFormat":{}`,
		valid + `,"arguments":{},"threadId":"other"`,
		`"threadId":"t","turnId":"u","tool":"get_evidence","arguments":{}`,
		`"threadId":"t","turnId":null,"tool":"get_evidence","callId":"c","arguments":{}`,
		`"threadId":"t","turnId":"u","tool":"get_evidence","callId":"   ","arguments":{}`,
	} {
		if _, ok := ParseReviewerCall([]byte("{" + fields + "}")); ok {
			t.Errorf("accepted malformed call %s", fields)
		}
	}
}
