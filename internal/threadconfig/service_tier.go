package threadconfig

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

// A missing map key inherits. A present nil value sends JSON null.
func setServiceTier(params map[string]any, key string, tier types.ServiceTier) error {
	switch {
	case !tier.IsSet():
		return nil
	case tier.IsNull():
		params[key] = nil
	case !utf8.ValidString(tier.ID()) || strings.TrimSpace(tier.ID()) == "":
		return fmt.Errorf("%s must be null or a nonblank UTF-8 tier ID", key)
	default:
		params[key] = tier.ID()
	}
	return nil
}

func reportedServiceTier(raw json.RawMessage) types.ServiceTier {
	var id *string
	if len(raw) == 0 || json.Unmarshal(raw, &id) != nil {
		return types.ServiceTier{}
	}
	if id == nil {
		return types.NullServiceTier()
	}
	if strings.TrimSpace(*id) == "" {
		return types.ServiceTier{}
	}
	return types.ServiceTierID(*id)
}

func matchesServiceTier(requested, reported types.ServiceTier) bool {
	if !requested.IsSet() || requested == reported {
		return true
	}
	// Codex 0.177.3 normalizes an explicit reset to "default" and the
	// historical "fast" selector to its provider ID, "priority".
	return (requested.IsNull() && reported.ID() == "default") ||
		(requested.ID() == "fast" && reported.ID() == "priority")
}
