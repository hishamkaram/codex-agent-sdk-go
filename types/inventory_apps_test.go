package types

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestAppInfoEnablementCompatibility(t *testing.T) {
	t.Parallel()
	accessible, inaccessible := true, false
	for _, tc := range []struct {
		name, payload string
		enabled       bool
		isAccessible  *bool
	}{
		{name: "both unreported", payload: `{}`},
		{name: "all null", payload: `{"isEnabled":null,"enabled":null,"isAccessible":null}`},
		{name: "legacy", payload: `{"enabled":true}`, enabled: true},
		{name: "legacy with null canonical", payload: `{"isEnabled":null,"enabled":true}`, enabled: true},
		{name: "canonical disabled", payload: `{"isEnabled":false,"enabled":true,"isAccessible":true}`, isAccessible: &accessible},
		{name: "canonical enabled", payload: `{"isEnabled":true,"enabled":false,"isAccessible":false}`, enabled: true, isAccessible: &inaccessible},
		{name: "canonical supersedes legacy representation", payload: `{"isEnabled":true,"enabled":{"future":true}}`, enabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var app AppInfo
			if err := json.Unmarshal([]byte(tc.payload), &app); err != nil {
				t.Fatal(err)
			}
			if app.Enabled != tc.enabled || !reflect.DeepEqual(app.IsAccessible, tc.isAccessible) {
				t.Fatalf("app enabled = %t and accessibility = %v", app.Enabled, app.IsAccessible)
			}
		})
	}
}

func TestAppInfoKeepsLegacyJSONAndOwnsRaw(t *testing.T) {
	t.Parallel()

	const payload = `{"id":"fixture","source":"local","version":"legacy-version","isEnabled":true,"appMetadata":{"version":"catalog-version"},"privateExtension":42}`
	input := []byte(payload)
	var app AppInfo
	if err := json.Unmarshal(input, &app); err != nil {
		t.Fatal(err)
	}
	for i := range input {
		input[i] = ' '
	}
	if string(app.Raw) != payload {
		t.Fatal("app raw snapshot did not retain the original object")
	}
	if app.Source != "local" || app.Version != "legacy-version" || app.AppMetadata == nil ||
		app.AppMetadata.Version == nil || *app.AppMetadata.Version != "catalog-version" {
		t.Fatalf("legacy and canonical versions = %q, %#v", app.Version, app.AppMetadata)
	}
	marshaled, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(marshaled, []byte(`"enabled":true`)) ||
		bytes.Contains(marshaled, []byte(`"isEnabled"`)) ||
		bytes.Contains(marshaled, []byte(`"privateExtension"`)) {
		t.Fatalf("legacy JSON or raw snapshot boundary changed: %s", marshaled)
	}
}
