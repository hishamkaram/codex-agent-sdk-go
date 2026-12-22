package runtimeprobe

import (
	"path/filepath"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
)

// SupportsProjectTrustGuard requires the experimental field in both the
// standalone params and the definition bound to thread/start.
func SupportsProjectTrustGuard(root string) (bool, error) {
	var params runtimeObjectSchema
	if found, err := readRuntimeSchema(filepath.Join(root, "v2", "ThreadStartParams.json"), &params); err != nil || !found {
		return false, err
	}
	if !guardedStartParams(params) {
		return false, nil
	}
	var requests methodSchema
	if found, err := readRuntimeSchema(filepath.Join(root, "ClientRequest.json"), &requests); err != nil || !found {
		return false, err
	}
	return requests.binds("thread/start", "ThreadStartParams", guardedStartParams), nil
}

func guardedStartParams(params runtimeObjectSchema) bool {
	const name = "disableImplicitProjectTrust"
	if len(params.Required) != 0 || !schemaTypesEqual(params.Type, "object") || jsonrpc.HasAlias(params.Properties, name) {
		return false
	}
	field, ok := jsonrpc.UniqueObject(params.Properties[name])
	if !ok || !schemaTypesEqual(field["type"], "boolean") {
		return false
	}
	// Additional constraints (for example const:false or a conflicting
	// reference) cannot establish that true is supported.
	for key := range field {
		switch key {
		case "type", "description", "title", "default":
		default:
			return false
		}
	}
	return true
}
