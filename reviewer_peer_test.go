package codex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// Reduced from the experimental JSON schemas of 0.179.0. The test
// binary advertises its usual older version, so version gating cannot pass.
func reviewerPeerSchemas() map[string]string {
	const start = `{"type":"object","properties":{
 "isolatedDynamicTools":{"type":"boolean"},"ephemeral":{"type":["boolean","null"]},
 "environments":{"type":["array","null"]},"baseInstructions":{"type":["string","null"]},
 "developerInstructions":{"type":["string","null"]},
 "dynamicTools":{"type":["array","null"],"items":{"$ref":"#/definitions/DynamicToolSpec"}}},
 "definitions":{"DynamicToolSpec":{"oneOf":[{"type":"object","required":["description","name","type","inputSchema"],
 "properties":{"description":{"type":"string"},"name":{"type":"string"},"type":{"type":"string","enum":["function"]},"inputSchema":true}}]}}}`
	const reply = `{"type":"object","required":["thread"],"properties":{
 "isolatedDynamicTools":{"type":"boolean"},"thread":{"$ref":"#/definitions/Thread"}},
 "definitions":{"Thread":{"type":"object","required":["id","ephemeral"],"properties":{"id":{"type":"string"},"ephemeral":{"type":"boolean"}}}}}`
	const call = `{"type":"object","required":["threadId","turnId","callId","tool","arguments"],"properties":{
 "arguments":true,"threadId":{"type":"string"},"turnId":{"type":"string"},"callId":{"type":"string"},"tool":{"type":"string"}}}`
	const response = `{"anyOf":[{"$ref":"#/definitions/DynamicToolCallContentItems"}],"definitions":{
 "DynamicToolCallContentItems":{"type":"object","required":["contentItems","success"],"properties":{
 "success":{"type":"boolean"},"contentItems":{"type":"array","items":{"$ref":"#/definitions/DynamicToolCallOutputContentItem"}}}},
 "DynamicToolCallOutputContentItem":{"oneOf":[{"type":"object","required":["text","type"],"properties":{
 "type":{"type":"string","enum":["inputText"]},"text":{"type":"string"}}}]}}}`
	binding := func(method, definition, shape string) string {
		return fmt.Sprintf(`{"oneOf":[{"type":"object","required":["method","params","id"],"properties":{
  "id":{"$ref":"#/definitions/RequestId"},"method":{"type":"string","enum":[%q]},"params":{"$ref":"#/definitions/%s"}}}],
  "definitions":{%q:%s}}`, method, definition, definition, shape)
	}
	return map[string]string{
		"ClientRequest.json":        binding("thread/start", "ThreadStartParams", start),
		"v2/ThreadStartParams.json": start, "v2/ThreadStartResponse.json": reply,
		"ServerRequest.json":         binding("item/tool/call", "DynamicToolCallParams", call),
		"DynamicToolCallParams.json": call, "DynamicToolCallResponse.json": response,
	}
}

func connectReviewerPeer(t *testing.T, mode string, experimental bool, schemas map[string]string, configure func(*types.CodexOptions)) (*Client, turnProgramFixture) {
	t.Helper()
	fixture := writeApprovedPlanCLI(t, nil)
	writeApprovedPlanPeerSchemas(t, filepath.Join(filepath.Dir(fixture.executable), "reviewer"), schemas)
	opts := approvedPlanCLIOptions(fixture, experimental).WithEnvReplacement("GORACE=atexit_sleep_ms=0", "SDK_TEST_ISOLATED_REVIEWER="+mode)
	if configure != nil {
		configure(opts)
	}
	client, _ := connectTurnProgramFixture(t, opts)
	return client, fixture
}

type reviewerFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		ThreadID string `json:"threadId"`
		Isolated bool   `json:"isolatedDynamicTools"`
		Guarded  bool   `json:"disableImplicitProjectTrust"`
		Sandbox  string `json:"sandbox"`
	} `json:"params"`
}

func serveReviewerPeer(dir string, args []string, mode string) error {
	if len(args) > 0 && args[0] == "generate-json-schema" {
		if err := generateTurnProgramPeerSchema(dir, args[1:]); err != nil || len(args) != 4 {
			return err
		}
		return os.CopyFS(args[3], os.DirFS(filepath.Join(dir, "reviewer")))
	}
	scanner := bufio.NewScanner(os.Stdin)
	starts := 0
	for scanner.Scan() {
		line := scanner.Text()
		if err := appendPeerLog(filepath.Join(dir, "calls.jsonl"), line+"\n"); err != nil {
			return err
		}
		var f reviewerFrame
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			return err
		}
		if f.Method == "thread/start" {
			starts++
		}
		if output := replyReviewerPeer(mode, starts, f); output != "" {
			if _, err := fmt.Fprintln(os.Stdout, output); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func replyReviewerPeer(mode string, starts int, f reviewerFrame) string {
	switch f.Method {
	case "initialize":
		return fmt.Sprintf(`{"id":%s,"result":{"userAgent":"sdk-peer","codexHome":"/fixture","platformFamily":"unix","platformOs":"linux"}}`, f.ID)
	case "thread/start":
		if mode == "trust" && f.Params.Guarded {
			if f.Params.Sandbox == "danger-full-access" {
				return fmt.Sprintf(`{"id":%s,"error":{"code":-32600,"message":"thread start would implicitly trust the project","data":{"reason":"fixture"}}}`, f.ID)
			}
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"guarded"},"sandbox":{"type":"readOnly","networkAccess":false},"approvalPolicy":"on-request"}}`, f.ID)
		}
		if !f.Params.Isolated {
			if mode == "overflow" && starts > 1 {
				var requests strings.Builder
				for i := range 17 {
					fmt.Fprintf(&requests, `{"id":%d,"method":"item/tool/call","params":{"threadId":"t2","turnId":"turn-t2","tool":"get_evidence","arguments":{},"callId":"blocked"}}
`, i+1)
				}
				return requests.String() + fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"ordinary"}}}`, f.ID)
			}
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"ordinary"}}}`, f.ID)
		}
		switch mode {
		case "reject":
			return fmt.Sprintf(`{"id":%s,"error":{"code":-32600,"message":"PRIVATE managed hook failure","data":"PRIVATE detail"}}`, f.ID)
		case "reused":
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"ordinary","ephemeral":true},"isolatedDynamicTools":true}}`, f.ID)
		case "conflicting isolation":
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"rejected","ephemeral":true},"isolatedDynamicTools":true,"IsolatedDynamicTools":false}}`, f.ID)
		case "conflicting identity":
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"rejected","ID":"ordinary","ephemeral":true},"isolatedDynamicTools":true}}`, f.ID)
		case "missing":
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"rejected","ephemeral":true}}}`, f.ID)
		case "false", "null", `"true"`:
			return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"rejected","ephemeral":true},"isolatedDynamicTools":%s}}`, f.ID, mode)
		}
		return fmt.Sprintf(`{"id":%s,"result":{"thread":{"id":"t%d","ephemeral":true},"isolatedDynamicTools":true,"instructionSources":[]}}`, f.ID, starts)
	case "thread/unsubscribe":
		return fmt.Sprintf(`{"id":%s,"result":{"status":"unsubscribed"}}`, f.ID)
	case "turn/start":
		id := f.Params.ThreadID
		prefix := fmt.Sprintf(`{"method":"turn/started","params":{"threadId":%q,"turn":{"id":"turn-%s"}}}
{"id":%s,"result":{"turn":{"id":"turn-%s"}}}
`, id, id, f.ID, id)
		if mode == "mixed" {
			prefix += `{"id":-9007199254740993,"method":"item/tool/call","params":{"threadId":"t2","turnId":"turn-t2","callId":"c0","tool":"PRIVATE","arguments":{}}}
{"id":42,"method":"item/tool/call","params":{"threadId":"t2","turnId":"wrong","callId":"c1","tool":"get_evidence","arguments":{}}}
{"id":43,"method":"item/tool/call","params":{"threadId":"t2","turnId":"turn-t2","callId":"c2","tool":"get_evidence","arguments":{},"supportedResultFormat":"PRIVATE"}}
{"id":44,"method":"item/tool/call","params":{"threadId":"t2","turnId":"turn-t2","callId":"c3","tool":"get_evidence","arguments":{"PRIVATE":1}}}
{"id":45,"method":"item/tool/call","params":{"threadId":"t2","ThreadId":"ordinary","turnId":"turn-t2","callId":"c4","tool":"get_evidence","arguments":{}}}
{"id":46,"method":"item/tool/call","params":{"threadId":"t2","turnId":"turn-t2","callId":"c5","tool":"get_evidence","arguments":{},"SupportedResultFormat":"PRIVATE"}}
`
		}
		return prefix + fmt.Sprintf(`{"id":"request-%s","method":"item/tool/call","params":{"threadId":%q,"turnId":"turn-%s","tool":"get_evidence","arguments":{},"callId":"call-%s","supportedResultFormat":"structuredContent"}}`, id, id, id, id)
	case "turn/interrupt":
		return fmt.Sprintf(`{"id":%s,"result":{}}`, f.ID)
	case "":
		if mode == "overflow" && string(f.ID) == "17" {
			return `{"method":"fixture/reviewerDenied","params":{"threadId":"t2"}}`
		}
		if strings.HasPrefix(string(f.ID), `"request-`) {
			id := strings.TrimSuffix(strings.TrimPrefix(string(f.ID), `"request-`), `"`)
			return fmt.Sprintf(`{"method":"turn/completed","params":{"threadId":%q,"turn":{"id":"turn-%s","status":"completed"}}}`, id, id)
		}
	}
	return ""
}
