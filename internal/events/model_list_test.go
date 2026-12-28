package events

import (
	"encoding/json"
	"testing"
)

// The vendored baseline predates this client-level route. Pin the separate
// rust-v0.181.0-alpha.22 ServerNotification contract independently of it.
func TestModelListChangedRoute(t *testing.T) {
	t.Parallel()
	const method = "model/list/changed"
	if ModelListChangedMethod != method || eventParsers[method] != nil || rawEventBuilders[method] != nil {
		t.Fatal("model/list/changed must use the dedicated client route")
	}
	for _, tc := range []struct{ input, want string }{
		{`{"modelProvider":" Company ","future":1}`, " Company "},
		{`{"modelProvider":"\ud83d\ude42\uFFFD�"}`, "🙂��"},
		{`{"modelProvider":"\\ud83d"}`, `\ud83d`},
	} {
		got, err := ParseModelListChanged(json.RawMessage(tc.input))
		if err != nil || got != tc.want {
			t.Errorf("parse %s: got %q, %v, want %q", tc.input, got, err, tc.want)
		}
	}
}

func TestModelListChangedRejectsAmbiguousProvider(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{
		`null`, `{}`, `{"modelProvider":null}`, `{"modelProvider":false}`,
		`{"modelProvider":""}`, `{"modelProvider":" \t"}`, `{"ModelProvider":"x"}`,
		`{"modelProvider":"a","modelProvider":"b"}`, `{"modelProvider":"a","MODELPROVIDER":"b"}`,
		`{"modelProvider":"a\ud800"}`, `{"modelProvider":"\udfff\uFFFD"}`, `{"modelProvider":"\ud800\u0061"}`,
		"{\"modelProvider\":\"a\xff\"}",
	} {
		if got, err := ParseModelListChanged(json.RawMessage(raw)); err == nil || got != "" {
			t.Errorf("parse %q: got %q, %v, want no provider and an error", raw, got, err)
		}
	}
}
