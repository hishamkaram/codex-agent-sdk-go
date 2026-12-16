package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func ReadAccount(ctx context.Context, send Send) (*types.AccountReadResult, error) {
	resp, err := send(ctx, "ReadAccount", "account/read", map[string]any{})
	if err != nil {
		return nil, err
	}
	var result types.AccountReadResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.ReadAccount: decode response: %w", err)
	}
	return &result, nil
}

// RateLimitsReadMethod identifies the request whose scope the Client proves.
const RateLimitsReadMethod = "account/rateLimits/read"

func ReadRateLimits(ctx context.Context, send Send) (*types.RateLimitsReadResult, error) {
	return readRateLimits(ctx, send, "ReadRateLimits", "")
}

// ReadRateLimitsForThread sends only after the connected runtime proves that it
// honors the provider selector. An invalid or unsupported scope is never omitted.
func ReadRateLimitsForThread(ctx context.Context, send Send, threadID string, requireScope func(context.Context) error) (*types.RateLimitsReadResult, error) {
	const caller = "ReadRateLimitsForThread"
	if ctx == nil {
		return nil, fmt.Errorf("codex.Client.%s: context is required", caller)
	}
	if strings.TrimSpace(threadID) == "" || !utf8.ValidString(threadID) {
		return nil, fmt.Errorf("codex.Client.%s: threadID must be a nonempty UTF-8 string", caller)
	}
	if err := requireScope(ctx); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: %w", caller, err)
	}
	return readRateLimits(ctx, send, caller, threadID)
}

func readRateLimits(ctx context.Context, send Send, caller, threadID string) (*types.RateLimitsReadResult, error) {
	params := struct {
		ThreadID string `json:"threadId,omitempty"`
	}{ThreadID: threadID}
	resp, err := send(ctx, caller, RateLimitsReadMethod, params)
	if err != nil {
		return nil, err
	}
	var result types.RateLimitsReadResult
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.%s: decode response: %w", caller, err)
	}
	if result.RateLimits == nil && len(result.RateLimitsByLimitID) == 0 {
		return nil, fmt.Errorf("codex.Client.%s: decode response: missing rate-limit snapshot", caller)
	}
	for _, bucket := range result.RateLimitsByLimitID {
		if bucket == nil {
			return nil, fmt.Errorf("codex.Client.%s: decode response: null rate-limit bucket", caller)
		}
	}
	return &result, nil
}

func GetAuthStatus(ctx context.Context, send Send) (*types.AuthStatus, error) {
	resp, err := send(ctx, "GetAuthStatus", "getAuthStatus", map[string]any{})
	if err != nil {
		return nil, err
	}
	var result types.AuthStatus
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("codex.Client.GetAuthStatus: decode response: %w", err)
	}
	return &result, nil
}

func Logout(ctx context.Context, send Send) error {
	_, err := send(ctx, "Logout", "account/logout", map[string]any{})
	return err
}

func UploadFeedback(ctx context.Context, send Send, report types.FeedbackReport, warn func(classification string)) (*types.FeedbackReceipt, error) {
	if report.Classification == "" {
		return nil, fmt.Errorf("codex.Client.UploadFeedback: report.Classification is required")
	}
	if report.IncludeLogs {
		warn(report.Classification)
	}
	resp, err := send(ctx, "UploadFeedback", "feedback/upload", report)
	if err != nil {
		return nil, err
	}
	var receipt types.FeedbackReceipt
	if err := json.Unmarshal(resp, &receipt); err != nil {
		return nil, fmt.Errorf("codex.Client.UploadFeedback: decode response: %w", err)
	}
	return &receipt, nil
}
