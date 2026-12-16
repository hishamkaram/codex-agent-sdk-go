package events

import (
	"cmp"
	"encoding/json"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

func parseThreadStarted(raw json.RawMessage) (types.ThreadEvent, error) {
	var env identifiersEnvelope
	if err := unmarshalEnvelope(raw, &env); err != nil {
		return nil, err
	}
	threadID, _, _ := env.resolveIDs()
	return &types.ThreadStarted{ThreadID: threadID}, nil
}

type turnAttribution struct {
	RootTurnID   string `json:"rootTurnId"`
	ClientTurnID string `json:"clientTurnId"`
}

// Prefer the legacy flat fields when both shapes are present, like resolveIDs.
func (a turnAttribution) withFallback(nested turnAttribution) turnAttribution {
	return turnAttribution{
		RootTurnID:   cmp.Or(a.RootTurnID, nested.RootTurnID),
		ClientTurnID: cmp.Or(a.ClientTurnID, nested.ClientTurnID),
	}
}

func parseTurnStarted(raw json.RawMessage) (types.ThreadEvent, error) {
	var env struct {
		identifiersEnvelope
		turnAttribution
		Turn *struct {
			ID string `json:"id"`
			turnAttribution
		} `json:"turn"`
	}
	if err := unmarshalTo(raw, &env); err != nil {
		return nil, err
	}
	threadID, turnID, _ := env.resolveIDs()
	if env.Turn != nil {
		if turnID == "" {
			turnID = env.Turn.ID
		}
		env.turnAttribution = env.withFallback(env.Turn.turnAttribution)
	}
	return &types.TurnStarted{
		ThreadID: threadID, TurnID: turnID,
		RootTurnID: env.RootTurnID, ClientTurnID: env.ClientTurnID,
	}, nil
}

func parseTurnCompleted(raw json.RawMessage) (types.ThreadEvent, error) {
	// Real wire shape (CLI 0.121.0): params carries {"threadId","turn":
	// {"id","status","error":{"message":...},"startedAt","completedAt",
	// "durationMs","items":[]}}. Earlier design-time assumptions used
	// flat {"turnId","status","usage"} — we tolerate both for
	// forward-compat.
	type terminalError struct {
		Message string `json:"message"`
	}
	var env struct {
		ThreadID string `json:"threadId"`
		TurnID   string `json:"turnId"`
		turnAttribution
		Turn *struct {
			turnAttribution
			ID     string         `json:"id"`
			Status string         `json:"status"`
			Error  *terminalError `json:"error,omitempty"`
		} `json:"turn,omitempty"`
		Status string            `json:"status,omitempty"`
		Error  *terminalError    `json:"error,omitempty"`
		Usage  *types.TokenUsage `json:"usage,omitempty"`
	}
	if err := unmarshalTo(raw, &env); err != nil {
		return nil, err
	}
	turnID := env.TurnID
	status := env.Status
	errorMessage := ""
	if env.Error != nil {
		errorMessage = env.Error.Message
	}
	if env.Turn != nil {
		if turnID == "" {
			turnID = env.Turn.ID
		}
		env.turnAttribution = env.withFallback(env.Turn.turnAttribution)
		if status == "" {
			status = env.Turn.Status
		}
		if env.Turn.Error != nil {
			errorMessage = env.Turn.Error.Message
		}
	}
	ev := &types.TurnCompleted{
		ThreadID:     env.ThreadID,
		TurnID:       turnID,
		RootTurnID:   env.RootTurnID,
		ClientTurnID: env.ClientTurnID,
		Status:       status,
		Error:        errorMessage,
	}
	if env.Usage != nil {
		ev.Usage = *env.Usage
		ev.UsagePresent = true
	}
	return ev, nil
}

func parseTurnFailed(raw json.RawMessage) (types.ThreadEvent, error) {
	var env identifiersEnvelope
	if err := unmarshalEnvelope(raw, &env); err != nil {
		return nil, err
	}
	threadID, turnID, _ := env.resolveIDs()
	return &types.TurnFailed{
		ThreadID: threadID,
		TurnID:   turnID,
		Code:     env.Code,
		Message:  env.Message,
	}, nil
}

func parseItemStarted(raw json.RawMessage) (types.ThreadEvent, error) {
	var env identifiersEnvelope
	if err := unmarshalEnvelope(raw, &env); err != nil {
		return nil, err
	}
	threadID, turnID, itemID := env.resolveIDs()
	if len(env.ItemObj) == 0 {
		return nil, types.NewMessageParseError("item/started missing item field", string(raw))
	}
	item, err := ParseItem(env.ItemObj)
	if err != nil {
		return nil, err
	}
	// If the item itself carries an id and the outer didn't, fall back to it.
	if itemID == "" {
		itemID = extractItemID(env.ItemObj)
	}
	return &types.ItemStarted{
		ThreadID: threadID,
		TurnID:   turnID,
		ItemID:   itemID,
		Item:     item,
	}, nil
}

func parseItemUpdated(raw json.RawMessage) (types.ThreadEvent, error) {
	var env identifiersEnvelope
	if err := unmarshalEnvelope(raw, &env); err != nil {
		return nil, err
	}
	threadID, turnID, itemID := env.resolveIDs()
	if len(env.DeltaObj) == 0 {
		return nil, types.NewMessageParseError("item/updated missing delta field", string(raw))
	}
	delta, err := ParseItemDelta(env.DeltaObj)
	if err != nil {
		return nil, err
	}
	return &types.ItemUpdated{
		ThreadID: threadID,
		TurnID:   turnID,
		ItemID:   itemID,
		Delta:    delta,
	}, nil
}

func parseItemCompleted(raw json.RawMessage) (types.ThreadEvent, error) {
	var env identifiersEnvelope
	if err := unmarshalEnvelope(raw, &env); err != nil {
		return nil, err
	}
	threadID, turnID, itemID := env.resolveIDs()
	if len(env.ItemObj) == 0 {
		return nil, types.NewMessageParseError("item/completed missing item field", string(raw))
	}
	item, err := ParseItem(env.ItemObj)
	if err != nil {
		return nil, err
	}
	if itemID == "" {
		itemID = extractItemID(env.ItemObj)
	}
	return &types.ItemCompleted{
		ThreadID: threadID,
		TurnID:   turnID,
		ItemID:   itemID,
		Item:     item,
	}, nil
}

func parseTokenUsageUpdated(raw json.RawMessage) (types.ThreadEvent, error) {
	// Real wire shape (CLI 0.121.0): params has
	//   {"threadId","turnId","tokenUsage":{"last":{…},"total":{…},
	//    "modelContextWindow":258400}}
	// "last" is the provider's most recent sample and can be replayed.
	// The SDK keeps "total" as the canonical Usage for compatibility.
	// Also accept the flat shape {"usage":{…}} for forward-compat.
	var env struct {
		ThreadID   string `json:"threadId"`
		TurnID     string `json:"turnId"`
		TokenUsage *struct {
			Total              *types.TokenUsage `json:"total,omitempty"`
			Last               *types.TokenUsage `json:"last,omitempty"`
			ModelContextWindow int64             `json:"modelContextWindow,omitempty"`
		} `json:"tokenUsage,omitempty"`
		Usage *types.TokenUsage `json:"usage,omitempty"`
	}
	if err := unmarshalTo(raw, &env); err != nil {
		return nil, err
	}
	var usage types.TokenUsage
	var lastUsage types.TokenUsage
	var totalUsage types.TokenUsage
	switch {
	case env.TokenUsage != nil && env.TokenUsage.Total != nil:
		totalUsage = *env.TokenUsage.Total
		usage = totalUsage
		if env.TokenUsage.Last != nil {
			lastUsage = *env.TokenUsage.Last
		}
	case env.TokenUsage != nil && env.TokenUsage.Last != nil:
		lastUsage = *env.TokenUsage.Last
		usage = lastUsage
	case env.Usage != nil:
		usage = *env.Usage
	}
	var modelContextWindow int64
	if env.TokenUsage != nil {
		modelContextWindow = env.TokenUsage.ModelContextWindow
	}
	return &types.TokenUsageUpdated{
		ThreadID:           env.ThreadID,
		TurnID:             env.TurnID,
		Usage:              usage,
		LastUsage:          lastUsage,
		TotalUsage:         totalUsage,
		LastUsagePresent:   env.TokenUsage != nil && env.TokenUsage.Last != nil,
		TotalUsagePresent:  env.TokenUsage != nil && env.TokenUsage.Total != nil,
		ModelContextWindow: modelContextWindow,
	}, nil
}
