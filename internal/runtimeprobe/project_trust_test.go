package runtimeprobe

import (
	"strings"
	"testing"
)

func TestProjectTrustGuardSchemas(t *testing.T) {
	t.Parallel()
	// Minimal experimental output from Codex 0.180.0-alpha.19.
	const shape = `{"type":"object","properties":{"disableImplicitProjectTrust":{"description":"guard","type":"boolean"}}}`
	const binding = `{"type":"object","required":["id","method","params"],"properties":{
		"id":{"$ref":"#/definitions/RequestId"},"method":{"enum":["thread/start"],"type":"string"},
		"params":{"$ref":"#/definitions/ThreadStartParams"}}}`
	const legacy = `{"type":"object","properties":{"cwd":{"type":["string","null"]}}}`
	for _, tc := range []struct {
		name, split, bound, method string
		want                       bool
	}{
		{"exact", shape, shape, binding, true},
		{"0.179.0 experimental", legacy, legacy, binding, false},
		{"missing split", "", shape, binding, false},
		{"missing definition field", shape, legacy, binding, false},
		{"nested only", `{"type":"object","properties":{"config":` + shape + `}}`, shape, binding, false},
		{"wrong case", strings.Replace(shape, "disable", "Disable", 1), shape, binding, false},
		{"ambiguous type", shape, strings.Replace(shape, `"type":"boolean"`, `"type":"string","type":"boolean"`, 1), binding, false},
		{"nullable", shape, strings.Replace(shape, `"boolean"`, `["boolean","null"]`, 1), binding, false},
		{"required", strings.Replace(shape, `"properties"`, `"required":["disableImplicitProjectTrust"],"properties"`, 1), shape, binding, false},
		{"false only", shape, strings.Replace(shape, `"boolean"`, `"boolean","const":false`, 1), binding, false},
		{"other method", shape, shape, strings.Replace(binding, "thread/start", "thread/fork", 1), false},
		{"unbound", shape, shape, strings.Replace(binding, "ThreadStartParams", "OtherParams", 1), false},
		{"duplicate binding", shape, shape, binding + "," + binding, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.split != "" {
				writeRuntimeFeatureSchema(t, root, "v2/ThreadStartParams.json", tc.split)
			}
			request := `{"oneOf":[` + tc.method + `],"definitions":{"ThreadStartParams":` + tc.bound + `}}`
			writeRuntimeFeatureSchema(t, root, "ClientRequest.json", request)
			if got, err := SupportsProjectTrustGuard(root); err != nil || got != tc.want {
				t.Fatalf("support = %t, want %t, err=%v", got, tc.want, err)
			}
		})
	}
}
