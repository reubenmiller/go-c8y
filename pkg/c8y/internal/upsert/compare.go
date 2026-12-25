package upsert

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

// readOnlyFields are set by the platform. A body which is a copy of another
// managed object holds them, and they are no reason for an update.
var readOnlyFields = []string{
	"id", "self", "creationTime", "lastUpdated",
	"additionParents", "assetParents", "deviceParents",
	"childAdditions", "childAssets", "childDevices",
}

// Changes reports whether an update with the wanted fields would change
// the current managed object. An update replaces each top-level fragment, so
// they are compared as a whole: a nested key which is missing in the wanted
// fragment is a change.
func Changes(wanted, current map[string]any) bool {
	for key, value := range wanted {
		if slices.Contains(readOnlyFields, key) {
			continue
		}
		// null removes the fragment, so a missing one is what is wanted
		if !equalJSON(value, current[key]) {
			return true
		}
	}
	return false
}

// DecodeObject returns the JSON object of a body. Numbers keep their text, so
// large ones are not rounded.
func DecodeObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var out map[string]any
	if err := decoder.Decode(&out); err != nil {
		return nil, fmt.Errorf("the body of a managed object has to be a JSON object: %w", err)
	}
	return out, nil
}

// equalJSON compares two decoded JSON values. Numbers are equal when their
// value is, e.g. 1 and 1.0.
func equalJSON(a, b any) bool {
	switch a := a.(type) {
	case json.Number:
		b, ok := b.(json.Number)
		return ok && equalNumber(a, b)
	case map[string]any:
		b, ok := b.(map[string]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for key, value := range a {
			other, exists := b[key]
			if !exists || !equalJSON(value, other) {
				return false
			}
		}
		return true
	case []any:
		b, ok := b.([]any)
		return ok && slices.EqualFunc(a, b, equalJSON)
	}
	// string, bool or nil. A map or slice in b is never equal, and is not compared.
	switch b.(type) {
	case map[string]any, []any:
		return false
	}
	return a == b
}

func equalNumber(a, b json.Number) bool {
	if a == b {
		return true
	}
	// a large exponent would need a large amount of memory
	if len(a) > 64 || len(b) > 64 || strings.ContainsAny(string(a+b), "eE") {
		x, errX := a.Float64()
		y, errY := b.Float64()
		return errX == nil && errY == nil && x == y
	}
	x, okX := new(big.Rat).SetString(string(a))
	y, okY := new(big.Rat).SetString(string(b))
	return okX && okY && x.Cmp(y) == 0
}
