package events

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/hishamkaram/codex-agent-sdk-go/internal/jsonrpc"
)

// ModelListChangedMethod is scoped to the client, independent of any thread.
const ModelListChangedMethod = "model/list/changed"

// ParseModelListChanged returns the exact provider ID for invalidation.
func ParseModelListChanged(params json.RawMessage) (string, error) {
	fields, ok := jsonrpc.UniqueObject(params, "modelProvider")
	if !ok {
		return "", errors.New("invalid model/list/changed object")
	}
	raw := fields["modelProvider"]
	var provider string
	if err := json.Unmarshal(raw, &provider); err != nil {
		return "", fmt.Errorf("decode modelProvider: %w", err)
	}
	if strings.TrimSpace(provider) == "" {
		return "", errors.New("empty modelProvider")
	}
	if strings.ContainsRune(provider, utf8.RuneError) && !validSurrogatePairs(raw) {
		return "", errors.New("unpaired surrogate in modelProvider")
	}
	return provider, nil
}

// encoding/json silently replaces unpaired surrogates with U+FFFD. Distinguish
// that repair from an actual replacement character in a valid provider ID.
// The caller has already checked the JSON string syntax, including escape widths.
func validSurrogatePairs(raw []byte) bool {
	for {
		i := bytes.IndexByte(raw, '\\')
		if i < 0 {
			return true
		}
		raw = raw[i:]
		if raw[1] != 'u' {
			raw = raw[2:]
			continue
		}
		first, err := strconv.ParseUint(string(raw[2:6]), 16, 16)
		if err != nil {
			return false
		}
		raw = raw[6:]
		if !utf16.IsSurrogate(rune(first)) {
			continue
		}
		if len(raw) < 6 || !bytes.HasPrefix(raw, []byte(`\u`)) {
			return false
		}
		second, err := strconv.ParseUint(string(raw[2:6]), 16, 16)
		if err != nil || utf16.DecodeRune(rune(first), rune(second)) == utf8.RuneError {
			return false
		}
		raw = raw[6:]
	}
}
