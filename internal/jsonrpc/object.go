package jsonrpc

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// ObjectFields keeps the last value for existing metadata readers. A map
// unmarshal alone would let a repeated key hide conflicting policy evidence.
func ObjectFields(raw json.RawMessage) (fields map[string]json.RawMessage, duplicates map[string]bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return nil, nil
	}
	fields = make(map[string]json.RawMessage)
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok {
			return nil, nil
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return nil, nil
		}
		if _, exists := fields[name]; exists {
			if duplicates == nil {
				duplicates = make(map[string]bool)
			}
			duplicates[name] = true
		}
		fields[name] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') || len(bytes.TrimSpace(raw[dec.InputOffset():])) > 0 {
		return nil, nil
	}
	return fields, duplicates
}

// HasAlias reports a key spelled differently from its wire name. A Go
// struct decoder could treat it as the same field as the exact key.
func HasAlias(fields map[string]json.RawMessage, key string) bool {
	for name := range fields {
		if name != key && strings.EqualFold(name, key) {
			return true
		}
	}
	return false
}

// UniqueObject rejects duplicate keys and alternate spellings of fields
// whose exact identity controls access to reviewer functions or evidence.
func UniqueObject(raw json.RawMessage, exact ...string) (map[string]json.RawMessage, bool) {
	if !utf8.Valid(raw) {
		return nil, false
	}
	fields, duplicates := ObjectFields(raw)
	if fields == nil || len(duplicates) != 0 {
		return nil, false
	}
	for _, key := range exact {
		if HasAlias(fields, key) {
			return nil, false
		}
	}
	return fields, true
}
