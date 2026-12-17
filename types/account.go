package types

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// AccountReadResult is the response of `account/read`. Wraps the
// principal Account info and the requiresOpenaiAuth flag.
//
// Wire shape (verified live against codex 0.121.0):
//
//	{"account": {...}, "requiresOpenaiAuth": true}
type AccountReadResult struct {
	Account            Account `json:"account"`
	RequiresOpenaiAuth bool    `json:"requiresOpenaiAuth"`
}

// Account is the authenticated principal codex knows about.
type Account struct {
	// Type is the auth mode codex is using. Observed values:
	// "chatgpt" (ChatGPT subscription), "apikey" (OPENAI_API_KEY env).
	Type string `json:"type,omitempty"`
	// Email is the signed-in user's email when Type="chatgpt". Empty
	// for apikey auth.
	Email string `json:"email,omitempty"`
	// PlanType is the ChatGPT plan tier. Observed: "plus", "pro",
	// "team", "enterprise". Empty for apikey auth.
	PlanType string `json:"planType,omitempty"`
}

// AuthStatus is the response of `getAuthStatus`. Mirrors what the TUI's
// `/status` slash command displays at the top of its output.
//
// Wire shape (verified live):
//
//	{"authMethod": "chatgpt", "authToken": "<jwt>", "requiresOpenaiAuth": true}
//
// SECURITY: AuthToken is a live JWT or API key. Do not log or transmit
// it. Callers should treat AuthStatus as a local-process secret and
// never persist it.
type AuthStatus struct {
	AuthMethod         string `json:"authMethod,omitempty"`
	AuthToken          string `json:"authToken,omitempty"`
	RequiresOpenaiAuth bool   `json:"requiresOpenaiAuth"`
}

// RateLimitsReadResult is the response of `account/rateLimits/read`.
// codex returns BOTH a legacy single-bucket view and a new multi-bucket
// view keyed by limit ID. Callers should prefer RateLimitsByLimitID
// when present and fall back to RateLimits.
//
// Wire shape (verified live):
//
//	{"rateLimits": {...}, "rateLimitsByLimitId": {"codex": {...}, ...}}
type RateLimitsReadResult struct {
	RateLimits          *RateLimits            `json:"rateLimits,omitempty"`
	RateLimitsByLimitID map[string]*RateLimits `json:"rateLimitsByLimitId,omitempty"`
	// OrdinaryUsageAllowed is the provider's decision. Nil means unavailable.
	OrdinaryUsageAllowed  *bool                         `json:"ordinaryUsageAllowed,omitempty"`
	AccountID             *string                       `json:"accountId,omitempty"`
	RateLimitResetCredits *RateLimitResetCreditsSummary `json:"rateLimitResetCredits,omitempty"`
	// RateLimitUpsell is an opaque provider banner. It can contain private data.
	RateLimitUpsell json.RawMessage `json:"rateLimitUpsell,omitempty"`
}

// RateLimits is one bucket's snapshot.
type RateLimits struct {
	LimitID              string                     `json:"limitId,omitempty"`
	LimitName            *string                    `json:"limitName,omitempty"`
	PlanType             string                     `json:"planType,omitempty"`
	Credits              *Credits                   `json:"credits,omitempty"`
	Primary              *RateLimitWindow           `json:"primary,omitempty"`
	Secondary            *RateLimitWindow           `json:"secondary,omitempty"`
	NormalModelSlug      *string                    `json:"normalModelSlug,omitempty"`
	RateLimitReachedType *string                    `json:"rateLimitReachedType,omitempty"`
	IndividualLimit      *SpendControlLimitSnapshot `json:"individualLimit,omitempty"`
	// SpendControlReached is nil when unavailable. Only the provider reports recovery.
	SpendControlReached *bool `json:"spendControlReached,omitempty"`
	// Raw owns the exact JSON bucket, including unknown fields. Do not log it.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON keeps a private copy of each bucket in both response views.
func (r *RateLimits) UnmarshalJSON(data []byte) error {
	type fields RateLimits
	var bucket *fields
	if err := json.Unmarshal(data, &bucket); err != nil {
		return fmt.Errorf("decode rate-limit bucket: %w", err)
	}
	if bucket == nil {
		return fmt.Errorf("decode rate-limit bucket: expected an object")
	}
	*r = RateLimits(*bucket)
	r.Raw = bytes.Clone(data)
	return nil
}

// SpendControlUnit describes both amounts in a spend snapshot. Unknown values
// are preserved and must not be interpreted as either credits or dollars.
type SpendControlUnit string

const (
	SpendControlUnitCredit SpendControlUnit = "credit"
	SpendControlUnitUSD    SpendControlUnit = "usd"
)

// SpendControlLimitSnapshot is provider-reported spend. Amounts are exact
// decimal strings. ResetsAt is a Unix timestamp in seconds.
type SpendControlLimitSnapshot struct {
	Unit             SpendControlUnit `json:"unit"`
	Limit            string           `json:"limit"`
	Used             string           `json:"used"`
	RemainingPercent int32            `json:"remainingPercent"`
	ResetsAt         int64            `json:"resetsAt"`
}

// Unlimited reports an uncapped limit. Ignore RemainingPercent in this case.
func (s SpendControlLimitSnapshot) Unlimited() bool { return s.Limit == "unlimited" }

// UnmarshalJSON accepts pre-0.175 snapshots where the omitted unit means
// credits. A missing required value must not appear as zero spend or quota.
func (s *SpendControlLimitSnapshot) UnmarshalJSON(data []byte) error {
	unit := SpendControlUnitCredit
	wire := struct {
		Unit             *SpendControlUnit `json:"unit"`
		Limit            string            `json:"limit"`
		Used             string            `json:"used"`
		RemainingPercent *int32            `json:"remainingPercent"`
		ResetsAt         *int64            `json:"resetsAt"`
	}{Unit: &unit}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode individualLimit: %w", err)
	}
	if wire.Unit == nil || wire.Limit == "" || wire.Used == "" || wire.RemainingPercent == nil || wire.ResetsAt == nil {
		return fmt.Errorf("decode individualLimit: missing spend amount, unit, remainingPercent or resetsAt")
	}
	*s = SpendControlLimitSnapshot{
		Unit: *wire.Unit, Limit: wire.Limit, Used: wire.Used,
		RemainingPercent: *wire.RemainingPercent, ResetsAt: *wire.ResetsAt,
	}
	return nil
}

// RateLimitResetCreditsSummary keeps the available count separate from the
// possibly capped details. Nil Credits means details were not provided.
type RateLimitResetCreditsSummary struct {
	AvailableCount int64                  `json:"availableCount"`
	Credits        []RateLimitResetCredit `json:"credits"`
}

// UnmarshalJSON distinguishes a reported zero from a missing count.
// Detail length cannot substitute for the count because providers may cap it.
func (s *RateLimitResetCreditsSummary) UnmarshalJSON(data []byte) error {
	var wire struct {
		AvailableCount *int64                 `json:"availableCount"`
		Credits        []RateLimitResetCredit `json:"credits"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode rateLimitResetCredits: %w", err)
	}
	if wire.AvailableCount == nil {
		return fmt.Errorf("decode rateLimitResetCredits: missing availableCount")
	}
	*s = RateLimitResetCreditsSummary{AvailableCount: *wire.AvailableCount, Credits: wire.Credits}
	return nil
}

// RateLimitResetCredit describes one provider reset credit. Times are Unix seconds.
type RateLimitResetCredit struct {
	ID          string  `json:"id"`
	ResetType   string  `json:"resetType"`
	Status      string  `json:"status"`
	GrantedAt   int64   `json:"grantedAt"`
	ExpiresAt   *int64  `json:"expiresAt,omitempty"`
	Title       *string `json:"title,omitempty"`
	Description *string `json:"description,omitempty"`
}

// UnmarshalJSON requires complete detail rows and preserves unknown enum values.
func (c *RateLimitResetCredit) UnmarshalJSON(data []byte) error {
	var wire struct {
		ID          *string `json:"id"`
		ResetType   *string `json:"resetType"`
		Status      *string `json:"status"`
		GrantedAt   *int64  `json:"grantedAt"`
		ExpiresAt   *int64  `json:"expiresAt"`
		Title       *string `json:"title"`
		Description *string `json:"description"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return fmt.Errorf("decode reset credit: %w", err)
	}
	if wire.ID == nil || wire.ResetType == nil || wire.Status == nil || wire.GrantedAt == nil {
		return fmt.Errorf("decode reset credit: missing id, resetType, status or grantedAt")
	}
	*c = RateLimitResetCredit{
		ID: *wire.ID, ResetType: *wire.ResetType, Status: *wire.Status, GrantedAt: *wire.GrantedAt,
		ExpiresAt: wire.ExpiresAt, Title: wire.Title, Description: wire.Description,
	}
	return nil
}

// Credits is a credit-balance snapshot. Balance is a string because
// codex serializes it as a stringified integer (preserves precision for
// large balances).
type Credits struct {
	Balance    string `json:"balance,omitempty"`
	HasCredits bool   `json:"hasCredits"`
	Unlimited  bool   `json:"unlimited"`
}

// RateLimitWindow describes one time-window bucket (primary = short
// window, secondary = long window).
type RateLimitWindow struct {
	// ResetsAt is the Unix epoch seconds when this window resets to 0.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// UsedPercent is 0..100, the fraction of the window already
	// consumed. Codex returns this as an integer, NOT a float.
	UsedPercent int `json:"usedPercent"`
	// WindowDurationMins is the rolling-window length in minutes.
	WindowDurationMins int `json:"windowDurationMins,omitempty"`
}
