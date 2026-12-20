package events

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

type schemaVariant struct {
	Title         string                     `json:"title"`
	Required      []string                   `json:"required"`
	Properties    map[string]json.RawMessage `json:"properties"`
	Discriminator string                     `json:"-"`
}

func threadItemVariants(t *testing.T, doc schemaDoc) []schemaVariant {
	t.Helper()

	var union struct {
		OneOf []schemaVariant `json:"oneOf"`
	}
	if err := json.Unmarshal(doc.Definitions["ThreadItem"], &union); err != nil {
		t.Fatalf("unmarshal schema ThreadItem: %v", err)
	}
	if len(union.OneOf) == 0 {
		t.Fatal("schema ThreadItem.oneOf is empty")
	}

	discriminators := make(map[string]bool, len(union.OneOf))
	for i := range union.OneOf {
		item := &union.OneOf[i]
		var discriminator struct {
			Enum []string `json:"enum"`
		}
		if err := json.Unmarshal(item.Properties["type"], &discriminator); err != nil {
			t.Fatalf("unmarshal schema %s.type: %v", item.Title, err)
		}
		if item.Title == "" || len(discriminator.Enum) != 1 || discriminator.Enum[0] == "" {
			t.Fatalf("invalid ThreadItem variant %q with discriminator %v", item.Title, discriminator.Enum)
		}
		item.Discriminator = discriminator.Enum[0]
		if discriminators[item.Discriminator] {
			t.Fatalf("duplicate ThreadItem discriminator %q", item.Discriminator)
		}
		discriminators[item.Discriminator] = true
	}
	return union.OneOf
}

// TestSchemaCoverage guards required wire fields against the concrete types
// returned by ParseItem. The discriminator itself lives in the envelope.
// Sleep has a raw policy and is checked by the item dispatch coverage test.
func TestSchemaCoverage(t *testing.T) {
	t.Parallel()

	for _, variant := range threadItemVariants(t, readSchemaDoc(t, vendoredV2Schema)) {
		payload := schemaItemPayload(t, variant.Discriminator)
		item, err := ParseItem(payload)
		if err != nil {
			t.Fatalf("ParseItem %q: %v", variant.Discriminator, err)
		}
		if variant.Discriminator == "sleep" {
			continue
		}
		if _, raw := item.(*types.UnknownItem); raw {
			t.Fatalf("missing typed parser for %q", variant.Discriminator)
		}
		goType := reflect.TypeOf(item).Elem()
		gotTags := make(map[string]bool, goType.NumField())
		for i := 0; i < goType.NumField(); i++ {
			name, _, _ := strings.Cut(goType.Field(i).Tag.Get("json"), ",")
			gotTags[name] = true
		}
		for _, property := range variant.Required {
			if property != "type" && !gotTags[property] {
				t.Errorf("missing Go field for required property %q on %s", property, variant.Title)
			}
		}
	}
}

// TestSchemaMetadataContracts pins the optional nullable fields surfaced by
// supported SDK APIs independently of JSON parser regressions.
func TestSchemaMetadataContracts(t *testing.T) {
	t.Parallel()

	doc := readSchemaDoc(t, vendoredV2Schema)
	metadata := map[string][]string{
		"CollabAgentToolCallThreadItem":      {"model", "reasoningEffort"},
		"SubAgentActivityThreadItem":         {"model", "reasoningEffort"},
		"McpToolCallThreadItem":              {"environmentId"},
		"FunctionCallOutputThreadItem":       {"namespace"},
		"McpServerStatus":                    {"environmentId"},
		"McpServerStatusUpdatedNotification": {"environmentId"},
	}
	for _, variant := range threadItemVariants(t, doc) {
		if properties, ok := metadata[variant.Title]; ok {
			assertOptionalNullableProperties(t, variant, properties)
			delete(metadata, variant.Title)
		}
	}
	for definition, properties := range metadata {
		var variant schemaVariant
		if err := json.Unmarshal(doc.Definitions[definition], &variant); err != nil {
			t.Fatalf("unmarshal schema %s: %v", definition, err)
		}
		variant.Title = definition
		assertOptionalNullableProperties(t, variant, properties)
	}
}

func assertOptionalNullableProperties(t *testing.T, variant schemaVariant, propertyNames []string) {
	t.Helper()
	for _, name := range propertyNames {
		var property struct {
			Type  []string `json:"type"`
			AnyOf []struct {
				Type string `json:"type"`
			} `json:"anyOf"`
		}
		if err := json.Unmarshal(variant.Properties[name], &property); err != nil {
			t.Errorf("unmarshal schema %s.%s: %v", variant.Title, name, err)
			continue
		}
		allowsNull := slices.Contains(property.Type, "null") || slices.ContainsFunc(property.AnyOf, func(member struct {
			Type string `json:"type"`
		},
		) bool {
			return member.Type == "null"
		})
		if !allowsNull || slices.Contains(variant.Required, name) {
			t.Errorf("schema %s.%s must be optional and nullable", variant.Title, name)
		}
	}
}

// These definitions in the aggregate fixture match the stable Codex 0.179.0
// ThreadItem variants and McpToolCallAppContext, including optionality.
// https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/app-server-protocol/schema/json/codex_app_server_protocol.v2.schemas.json
func TestToolExecutionFieldsCodex0179(t *testing.T) {
	t.Parallel()

	doc := readSchemaDoc(t, vendoredV2Schema)
	var app schemaVariant
	if err := json.Unmarshal(doc.Definitions["McpToolCallAppContext"], &app); err != nil {
		t.Fatal(err)
	}
	app.Title = "McpToolCallAppContext"
	if !slices.Equal(app.Required, []string{"connectorId"}) {
		t.Fatalf("required connector fields = %v", app.Required)
	}
	assertOptionalNullableProperties(t, app, []string{"linkId", "resourceUri", "appName", "actionName"})

	variants := make(map[string]schemaVariant)
	for _, variant := range threadItemVariants(t, doc) {
		variants[variant.Discriminator] = variant
	}
	type alternative struct {
		Ref string `json:"$ref"`
	}
	var contextField struct {
		AnyOf []alternative `json:"anyOf"`
	}
	if err := json.Unmarshal(variants["mcpToolCall"].Properties["appContext"], &contextField); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(contextField.AnyOf, func(entry alternative) bool {
		return entry.Ref == "#/definitions/McpToolCallAppContext"
	}) {
		t.Fatal("mcpToolCall.appContext lost its McpToolCallAppContext reference")
	}

	for _, tc := range []struct {
		kind   string
		fields []string
		wire   string
	}{
		{
			"commandExecution",
			[]string{"pluginId", "scriptPath"},
			`{"type":"commandExecution","id":"cmd","command":"fixture","cwd":"/tmp","commandActions":[],"status":"completed","pluginId":"plugin@market","scriptPath":"scripts/check.sh"}`,
		},
		{
			"mcpToolCall",
			[]string{"pluginId", "readOnlyHint", "appContext"},
			`{"type":"mcpToolCall","id":"call","server":"fixture","tool":"list","arguments":{},"status":"completed","pluginId":"plugin@market","readOnlyHint":false,` +
				`"appContext":{"connectorId":"connector","linkId":"link","resourceUri":"app://fixture","appName":"App","actionName":"List"}}`,
		},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			t.Parallel()
			assertOptionalNullableProperties(t, variants[tc.kind], tc.fields)

			// Decoding alone tolerates case differences in struct tags.
			item, err := ParseItem(json.RawMessage(tc.wire))
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(item)
			if err != nil {
				t.Fatal(err)
			}
			// Compare heterogeneous JSON values structurally, independent of key order.
			var got, want map[string]any
			if err := json.Unmarshal(encoded, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.wire), &want); err != nil {
				t.Fatal(err)
			}
			for _, key := range tc.fields {
				if want[key] == nil || !reflect.DeepEqual(got[key], want[key]) {
					t.Errorf("%s.%s = %v, want %v", tc.kind, key, got[key], want[key])
				}
			}
		})
	}
}
