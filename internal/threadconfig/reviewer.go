package threadconfig

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// ReviewerRequest deliberately cannot be used for a fork or resume. Only
// Params go on the wire. Functions is a private copy of the callback bindings.
type ReviewerRequest struct {
	Params    map[string]any
	Functions map[string]types.ReviewerCallback
}

var reviewerFunctionName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func BuildReviewer(defaults *types.CodexOptions, opts types.IsolatedReviewerOptions) (ReviewerRequest, error) {
	if err := checkReviewerDefaults(defaults); err != nil {
		return ReviewerRequest{}, err
	}
	if !reviewerTextValid(opts.BaseInstructions) || !reviewerTextValid(opts.DeveloperInstructions) {
		return ReviewerRequest{}, errors.New("explicit base and developer instructions are required")
	}
	if len(opts.Functions) == 0 {
		return ReviewerRequest{}, errors.New("at least one reviewer function is required")
	}
	functions := make(map[string]types.ReviewerCallback, len(opts.Functions))
	tools := make([]map[string]any, 0, len(opts.Functions))
	for _, fn := range opts.Functions {
		if !reviewerFunctionName.MatchString(fn.Name) || !reviewerTextValid(fn.Description) || fn.Call == nil || functions[fn.Name] != nil {
			return ReviewerRequest{}, errors.New("reviewer functions require unique names, descriptions and callbacks")
		}
		functions[fn.Name] = fn.Call
		tools = append(tools, map[string]any{
			"type": "function", "name": fn.Name, "description": fn.Description,
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		})
	}
	params := map[string]any{
		"isolatedDynamicTools": true, "ephemeral": true, "environments": []string{},
		"baseInstructions": opts.BaseInstructions, "developerInstructions": opts.DeveloperInstructions,
		"dynamicTools": tools,
	}
	if defaults.DefaultModel != "" {
		params["model"] = defaults.DefaultModel
	}
	if defaults.DefaultSandbox != "" {
		params["sandbox"] = defaults.DefaultSandbox
	}
	if defaults.DefaultApprovalPolicy != "" {
		params["approvalPolicy"] = defaults.DefaultApprovalPolicy
	}
	return ReviewerRequest{Params: params, Functions: functions}, nil
}

func reviewerTextValid(s string) bool { return utf8.ValidString(s) && strings.TrimSpace(s) != "" }

func checkReviewerDefaults(o *types.CodexOptions) error {
	switch {
	case len(o.DefaultMCPServers) != 0 || o.DefaultWebSearchMode != "" || o.DefaultReasoningEffort != "":
		return errors.New("isolated reviewers do not support inherited thread configuration")
	case o.HooksEnabled || o.HookCallback != nil || len(o.ExtraArgs) != 0 || len(o.OptOutNotificationMethods) != 0:
		return errors.New("isolated reviewers do not support SDK hooks, extra CLI arguments or notification opt-outs")
	case o.DefaultSandbox != "" && o.DefaultSandbox != types.SandboxReadOnly:
		return errors.New("isolated reviewers require a read-only sandbox or no sandbox override")
	case o.DefaultApprovalPolicy != "" && o.DefaultApprovalPolicy != types.ApprovalOnRequest:
		return errors.New("isolated reviewers require on-request approvals or no approval override")
	default:
		return nil
	}
}

// ReviewerReadback returns an unambiguous ID on a rejected response only
// for unsubscribing. Never infer isolation from request echo or omission.
func ReviewerReadback(raw json.RawMessage) (string, error) {
	fields, ok := jsonrpc.UniqueObject(raw, "thread")
	if !ok {
		return "", types.ErrReviewerUnverified
	}
	thread, valid := jsonrpc.UniqueObject(fields["thread"], "id")
	var id string
	if !valid || json.Unmarshal(thread["id"], &id) != nil || strings.TrimSpace(id) == "" || strings.TrimSpace(id) != id {
		return "", types.ErrReviewerUnverified
	}
	// A clear ID permits cleanup even when the isolation evidence conflicts.
	if jsonrpc.HasAlias(fields, "isolatedDynamicTools") || jsonrpc.HasAlias(fields, "instructionSources") || jsonrpc.HasAlias(thread, "ephemeral") {
		return id, types.ErrReviewerUnverified
	}
	if string(fields["isolatedDynamicTools"]) != "true" || string(thread["ephemeral"]) != "true" {
		return id, types.ErrReviewerUnverified
	}
	if sources, present := fields["instructionSources"]; present {
		var paths []json.RawMessage
		if json.Unmarshal(sources, &paths) != nil || paths == nil || len(paths) != 0 {
			return id, types.ErrReviewerUnverified
		}
	}
	return id, nil
}
