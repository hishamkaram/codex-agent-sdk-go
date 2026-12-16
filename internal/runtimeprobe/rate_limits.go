package runtimeprobe

import "path/filepath"

// SupportsThreadRateLimits checks the nullable params schema generated for
// account/rateLimits/read. Older servers may silently ignore an unknown field.
func SupportsThreadRateLimits(root string) (bool, error) {
	var schema struct {
		AnyOf       []runtimePropertySchema        `json:"anyOf"`
		Definitions map[string]runtimeObjectSchema `json:"definitions"`
	}
	found, err := readRuntimeSchema(filepath.Join(root, "v2", "NullableGetAccountRateLimitsParams.json"), &schema)
	if err != nil || !found {
		return false, err
	}
	const definition = "GetAccountRateLimitsParams"
	params := schema.Definitions[definition]
	return hasNullableReference(schema.AnyOf, "#/definitions/"+definition) &&
		len(params.Required) == 0 &&
		objectSchemaMatches(params, optionalTypedProperty("threadId", "string", "null")), nil
}
