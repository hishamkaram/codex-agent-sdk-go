package types

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFileChangePartUnmarshalPreservesOmittedFields(t *testing.T) {
	t.Parallel()

	part := FileChangePart{Path: "/tmp/original.txt", Operation: "create", Diff: "old"}
	if err := json.Unmarshal([]byte(`{"diff":"new"}`), &part); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if part.Path != "/tmp/original.txt" || part.Operation != "create" || part.Diff != "new" {
		t.Fatalf("partial unmarshal cleared omitted fields: %#v", part)
	}
}

func TestFileChangePartUnmarshalRefreshesKindProjection(t *testing.T) {
	t.Parallel()

	part := FileChangePart{Operation: "create"}
	if err := json.Unmarshal([]byte(`{"kind":{"type":"update"}}`), &part); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if part.Kind == nil || part.Kind.Type != "update" || part.Operation != "modify" {
		t.Fatalf("current kind did not refresh compatibility projection: %#v", part)
	}
}

func TestFileChangePartUnmarshalNullKindClearsProjection(t *testing.T) {
	t.Parallel()

	part := FileChangePart{Kind: &PatchChangeKind{Type: "add"}, Operation: "create"}
	if err := json.Unmarshal([]byte(`{"kind":null}`), &part); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if part.Kind != nil || part.Operation != "" {
		t.Fatalf("null kind left a stale compatibility projection: %#v", part)
	}
}

func TestFileChangePartEnvironmentPaths(t *testing.T) {
	t.Parallel()

	// Codex 0.180.0-alpha.12 FileUpdateChange and PatchChangeKind.Update.
	// A move keeps the older move_path spelling alongside both URI fields.
	const raw = `{"path":"/project/a b","pathUri":"env://worker-a/project/a%20b","kind":{"type":"update","move_path":"/project/c#d","movePathUri":"env://worker-a/project/c%23d"},"diff":"+fixture"}`
	var part FileChangePart
	if err := json.Unmarshal([]byte(raw), &part); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(part)
	if err != nil {
		t.Fatal(err)
	}
	wire := string(encoded)
	if !strings.Contains(wire, `"pathUri":"env://worker-a/project/a%20b"`) ||
		!strings.Contains(wire, `"movePathUri":"env://worker-a/project/c%23d"`) {
		t.Error("file change lost or rewrote environment paths")
	}
	if !strings.Contains(wire, `"move_path":"/project/c#d"`) || part.Operation != "modify" || strings.Contains(wire, `"operation"`) {
		t.Error("file change lost the move path or changed the legacy operation projection")
	}

	if err := json.Unmarshal([]byte(`{"diff":"+updated"}`), &part); err != nil {
		t.Fatal(err)
	}
	if part.PathURI == nil || *part.PathURI != "env://worker-a/project/a%20b" ||
		part.Kind == nil || part.Kind.MovePathURI == nil || *part.Kind.MovePathURI != "env://worker-a/project/c%23d" {
		t.Fatal("partial update cleared omitted URI fields")
	}
	if err := json.Unmarshal([]byte(`{"pathUri":null,"kind":{"movePathUri":null}}`), &part); err != nil {
		t.Fatal(err)
	}
	if part.PathURI != nil || part.Kind == nil || part.Kind.MovePathURI != nil || part.Kind.MovePath == nil {
		t.Fatal("explicit null should clear only the URI fields")
	}
}
