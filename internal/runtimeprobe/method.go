package runtimeprobe

import (
	"encoding/json"
	"slices"
)

// methodSchema describes the generated request union and the definitions
// it references. Standalone params alone cannot establish a method binding.
type methodSchema struct {
	runtimeObjectSchema
	OneOf       []runtimeObjectSchema   `json:"oneOf"`
	AnyOf       []runtimePropertySchema `json:"anyOf"`
	Definitions map[string]struct {
		runtimeObjectSchema
		OneOf []runtimeObjectSchema `json:"oneOf"`
	} `json:"definitions"`
}

func (s methodSchema) binds(method, params string, valid func(runtimeObjectSchema) bool) bool {
	if !valid(s.Definitions[params].runtimeObjectSchema) {
		return false
	}
	found := false
	for _, variant := range s.OneOf {
		var name runtimePropertySchema
		if json.Unmarshal(variant.Properties["method"], &name) != nil || !slices.Contains(name.Enum, method) {
			continue
		}
		if found || !equalStringSet(variant.Required, []string{"id", "method", "params"}) || !objectSchemaMatches(variant,
			runtimePropertyExpectation{name: "id", required: true, ref: "#/definitions/RequestId"},
			runtimePropertyExpectation{name: "method", required: true, types: []string{"string"}, enum: []string{method}},
			runtimePropertyExpectation{name: "params", required: true, ref: "#/definitions/" + params},
		) {
			return false
		}
		found = true
	}
	return found
}
