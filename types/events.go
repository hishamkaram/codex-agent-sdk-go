package types

import "encoding/json"

// ThreadEvent is the interface implemented by every streamed event yielded
// by thread.RunStreamed() and codex.Query(). The interface is sealed via
// the unexported isThreadEvent() marker.
//
// Server-initiated approval requests do NOT flow through this channel —
// they go to the ApprovalCallback configured on CodexOptions. Only events
// that don't require a client response appear here.
type ThreadEvent interface {
	isThreadEvent()
	// EventMethod returns the wire-level JSON-RPC method that produced
	// this event (e.g., "turn/started"). UnknownEvent returns its own
	// Method field.
	EventMethod() string
}

// ThreadStarted is emitted once when thread/start completes successfully.
// It carries the server-assigned thread ID.
type ThreadStarted struct {
	ThreadID string `json:"thread_id"`
}

func (*ThreadStarted) isThreadEvent()      {}
func (*ThreadStarted) EventMethod() string { return "thread/started" }

// TurnStarted is emitted after turn/start is accepted and the agent begins
// working.
type TurnStarted struct {
	ThreadID     string `json:"thread_id"`
	TurnID       string `json:"turn_id"`
	RootTurnID   string `json:"root_turn_id,omitempty"`   // Empty if unknown.
	ClientTurnID string `json:"client_turn_id,omitempty"` // Optional correlation metadata.
}

func (*TurnStarted) isThreadEvent()      {}
func (*TurnStarted) EventMethod() string { return "turn/started" }

// TurnCompleted is emitted when the turn reaches a terminal state. Status
// is "success" | "failed" | "canceled". Error is the provider-supplied
// terminal failure message when available. Usage is the final per-turn
// accounting when UsagePresent is true.
type TurnCompleted struct {
	ThreadID     string     `json:"thread_id"`
	TurnID       string     `json:"turn_id"`
	RootTurnID   string     `json:"root_turn_id,omitempty"`   // Empty if unknown.
	ClientTurnID string     `json:"client_turn_id,omitempty"` // Optional correlation metadata.
	Status       string     `json:"status"`
	Error        string     `json:"error,omitempty"`
	Usage        TokenUsage `json:"usage"`
	UsagePresent bool       `json:"-"`
}

func (*TurnCompleted) isThreadEvent()      {}
func (*TurnCompleted) EventMethod() string { return "turn/completed" }

// TurnFailed is emitted if the server reports a terminal turn failure
// through a dedicated method (as opposed to TurnCompleted{Status:"failed"}).
// Both forms are observed in the wild.
type TurnFailed struct {
	ThreadID string `json:"thread_id"`
	TurnID   string `json:"turn_id"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
}

func (*TurnFailed) isThreadEvent()      {}
func (*TurnFailed) EventMethod() string { return "turn/failed" }

// ItemStarted is emitted when the server begins emitting a new item inside
// the current turn. Item is a concrete ThreadItem (see items.go).
type ItemStarted struct {
	ThreadID string     `json:"thread_id"`
	TurnID   string     `json:"turn_id"`
	ItemID   string     `json:"item_id"`
	Item     ThreadItem `json:"item"`
}

func (*ItemStarted) isThreadEvent()      {}
func (*ItemStarted) EventMethod() string { return "item/started" }

// ItemUpdated is emitted for each delta of a streaming item. Delta is a
// concrete ItemDelta (see items.go).
type ItemUpdated struct {
	ThreadID string    `json:"thread_id"`
	TurnID   string    `json:"turn_id"`
	ItemID   string    `json:"item_id"`
	Delta    ItemDelta `json:"delta"`
}

func (*ItemUpdated) isThreadEvent()      {}
func (*ItemUpdated) EventMethod() string { return "item/updated" }

// ItemCompleted is emitted when an item reaches its terminal state. The
// Item payload is the fully-populated version (e.g., a complete
// AgentMessage, or a CommandExecution with exit_code/stdout/stderr).
type ItemCompleted struct {
	ThreadID string     `json:"thread_id"`
	TurnID   string     `json:"turn_id"`
	ItemID   string     `json:"item_id"`
	Item     ThreadItem `json:"item"`
}

func (*ItemCompleted) isThreadEvent()      {}
func (*ItemCompleted) EventMethod() string { return "item/completed" }

// TokenUsageUpdated is emitted periodically with token-usage snapshots.
//
// LastUsage is the most recent provider sample and may be replayed or
// represent only part of a turn. TotalUsage is cumulative. Usage retains
// the cumulative total when present and the legacy fallback otherwise.
type TokenUsageUpdated struct {
	ThreadID           string     `json:"thread_id"`
	TurnID             string     `json:"turn_id,omitempty"`
	Usage              TokenUsage `json:"usage"`
	LastUsage          TokenUsage `json:"last_usage,omitempty"`
	TotalUsage         TokenUsage `json:"total_usage,omitempty"`
	LastUsagePresent   bool       `json:"-"`
	TotalUsagePresent  bool       `json:"-"`
	ModelContextWindow int64      `json:"model_context_window,omitempty"`
}

func (*TokenUsageUpdated) isThreadEvent()      {}
func (*TokenUsageUpdated) EventMethod() string { return "thread/tokenUsage/updated" }

// ErrorEvent is emitted for any non-fatal server-side error that the server
// wants the client to observe without terminating the turn.
type ErrorEvent struct {
	ThreadID          string          `json:"thread_id,omitempty"`
	TurnID            string          `json:"turn_id,omitempty"`
	WillRetry         bool            `json:"will_retry,omitempty"`
	Code              string          `json:"code,omitempty"`
	Message           string          `json:"message"`
	AdditionalDetails *string         `json:"additional_details,omitempty"`
	CodexErrorInfo    json.RawMessage `json:"codex_error_info,omitempty"`
	Context           json.RawMessage `json:"context,omitempty"`
}

func (*ErrorEvent) isThreadEvent()      {}
func (*ErrorEvent) EventMethod() string { return "error" }

// UnknownEvent is the forward-compat hatch for method names the parser
// doesn't recognize. Callers that care MUST type-switch on UnknownEvent
// to inspect the raw payload.
type UnknownEvent struct {
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params,omitempty"`
	ThreadID string          `json:"thread_id,omitempty"`
	TurnID   string          `json:"turn_id,omitempty"`
	ItemID   string          `json:"item_id,omitempty"`
}

func (*UnknownEvent) isThreadEvent()        {}
func (u *UnknownEvent) EventMethod() string { return u.Method }
