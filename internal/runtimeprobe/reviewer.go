package runtimeprobe

import (
	"path/filepath"
	"slices"
)

// SupportsIsolatedReviewer checks both method bindings and the experimental
// startup, standalone function and text reply shapes of 0.179.0.
func SupportsIsolatedReviewer(root string) (bool, error) {
	for _, check := range []struct {
		path    string
		matches func(methodSchema) bool
	}{
		{"v2/ThreadStartParams.json", func(s methodSchema) bool { return reviewerParams(s.runtimeObjectSchema) && s.hasFunction() }},
		{"v2/ThreadStartResponse.json", reviewerStartResponse},
		{"ClientRequest.json", func(s methodSchema) bool { return s.binds("thread/start", "ThreadStartParams", reviewerParams) }},
		{"ServerRequest.json", func(s methodSchema) bool {
			return s.binds("item/tool/call", "DynamicToolCallParams", reviewerCallParams)
		}},
		{"DynamicToolCallParams.json", func(s methodSchema) bool { return reviewerCallParams(s.runtimeObjectSchema) }},
		{"DynamicToolCallResponse.json", reviewerCallResponse},
	} {
		var schema methodSchema
		if found, err := readRuntimeSchema(filepath.Join(root, check.path), &schema); err != nil || !found {
			return false, err
		}
		if !check.matches(schema) {
			return false, nil
		}
	}
	return true, nil
}

func reviewerParams(p runtimeObjectSchema) bool {
	return len(p.Required) == 0 && objectSchemaMatches(p,
		optionalTypedProperty("isolatedDynamicTools", "boolean"),
		optionalTypedProperty("ephemeral", "boolean", "null"),
		optionalTypedProperty("baseInstructions", "string", "null"),
		optionalTypedProperty("developerInstructions", "string", "null"),
		optionalTypedProperty("environments", "array", "null"),
		runtimePropertyExpectation{name: "dynamicTools", types: []string{"array", "null"}, itemsRef: "#/definitions/DynamicToolSpec"},
	)
}

func (s methodSchema) hasFunction() bool {
	for _, fn := range s.Definitions["DynamicToolSpec"].OneOf {
		if equalStringSet(fn.Required, []string{"description", "inputSchema", "name", "type"}) && string(fn.Properties["inputSchema"]) == "true" &&
			objectSchemaMatches(fn, requiredTypedProperty("name", "string"), requiredTypedProperty("description", "string"),
				runtimePropertyExpectation{name: "type", required: true, types: []string{"string"}, enum: []string{"function"}}) {
			return true
		}
	}
	return false
}

func reviewerStartResponse(s methodSchema) bool {
	return objectSchemaMatches(s.runtimeObjectSchema,
		optionalTypedProperty("isolatedDynamicTools", "boolean"),
		runtimePropertyExpectation{name: "thread", required: true, ref: "#/definitions/Thread"}) &&
		objectSchemaMatches(s.Definitions["Thread"].runtimeObjectSchema, requiredTypedProperty("id", "string"), requiredTypedProperty("ephemeral", "boolean"))
}

func reviewerCallParams(p runtimeObjectSchema) bool {
	return equalStringSet(p.Required, []string{"arguments", "callId", "threadId", "turnId", "tool"}) && string(p.Properties["arguments"]) == "true" &&
		objectSchemaMatches(p, requiredTypedProperty("threadId", "string"), requiredTypedProperty("turnId", "string"), requiredTypedProperty("callId", "string"), requiredTypedProperty("tool", "string"))
}

func reviewerCallResponse(s methodSchema) bool {
	const name = "DynamicToolCallContentItems"
	if !slices.ContainsFunc(s.AnyOf, func(v runtimePropertySchema) bool { return v.Ref == "#/definitions/"+name }) {
		return false
	}
	result := s.Definitions[name].runtimeObjectSchema
	if !equalStringSet(result.Required, []string{"contentItems", "success"}) || !objectSchemaMatches(result, requiredTypedProperty("success", "boolean"),
		runtimePropertyExpectation{name: "contentItems", required: true, types: []string{"array"}, itemsRef: "#/definitions/DynamicToolCallOutputContentItem"}) {
		return false
	}
	for _, item := range s.Definitions["DynamicToolCallOutputContentItem"].OneOf {
		if equalStringSet(item.Required, []string{"text", "type"}) && objectSchemaMatches(item,
			requiredTypedProperty("text", "string"),
			runtimePropertyExpectation{name: "type", required: true, types: []string{"string"}, enum: []string{"inputText"}}) {
			return true
		}
	}
	return false
}
