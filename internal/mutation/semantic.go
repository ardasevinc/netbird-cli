package mutation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// NetBird does not echo a write in the shape it was sent:
//
//   - references sent as IDs come back as objects ("sources": ["g1"] reads
//     back as [{"id": "g1", "name": "web", ...}]);
//   - empty fields are often left out entirely (Go's omitempty), so a missing
//     key means the zero value;
//   - lists of IDs are sets, and some responses are built from Go maps, so
//     their order is not stable.
//
// The functions below compare what two documents mean under those rules.
// Arrays of plain objects without IDs (rules without IDs, nameserver
// entries) keep their order.

// SemanticContains reports whether actual states everything want states.
// Fields that want does not mention are ignored at every level.
func SemanticContains(actual, want []byte) (bool, error) {
	diffs, err := Differences(actual, want, 1)
	return len(diffs) == 0, err
}

// SemanticEqual reports whether a and b mean the same thing.
func SemanticEqual(a, b []byte) (bool, error) {
	left, err := decodeSemantic(a)
	if err != nil {
		return false, err
	}
	right, err := decodeSemantic(b)
	if err != nil {
		return false, err
	}
	var diffs []string
	compareSemantic(left, right, true, "", &diffs, 1)
	return len(diffs) == 0, nil
}

// Differences lists up to limit field paths where actual does not state what
// want states, such as "rules[0].ports". An empty result means a match.
func Differences(actual, want []byte, limit int) ([]string, error) {
	a, err := decodeSemantic(actual)
	if err != nil {
		return nil, err
	}
	w, err := decodeSemantic(want)
	if err != nil {
		return nil, err
	}
	var diffs []string
	compareSemantic(a, w, false, "", &diffs, limit)
	return diffs, nil
}

func decodeSemantic(data []byte) (any, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// compareSemantic records paths where actual does not match want. With exact
// set, fields present only in actual must be zero values too.
func compareSemantic(actual, want any, exact bool, path string, diffs *[]string, limit int) {
	if len(*diffs) >= limit {
		return
	}
	if isZero(want) {
		// An empty intended document places no constraint; any other zero
		// value means the field must be empty or absent.
		if _, isObject := want.(map[string]any); isObject && path == "" && !exact {
			return
		}
		if !isZero(actual) {
			addDiff(diffs, path)
		}
		return
	}
	switch w := want.(type) {
	case map[string]any:
		a, ok := actual.(map[string]any)
		if !ok {
			addDiff(diffs, path)
			return
		}
		for _, key := range sortedKeys(w) {
			compareSemantic(a[key], w[key], exact, join(path, key), diffs, limit)
		}
		if exact {
			for _, key := range sortedKeys(a) {
				if _, mentioned := w[key]; !mentioned && !isZero(a[key]) {
					addDiff(diffs, join(path, key))
				}
			}
		}
	case []any:
		a, ok := actual.([]any)
		if !ok {
			addDiff(diffs, path)
			return
		}
		compareArrays(a, w, exact, path, diffs, limit)
	case string:
		if a, ok := actual.(string); ok && a == w {
			return
		}
		if object, ok := actual.(map[string]any); ok {
			if id, ok := object["id"].(string); ok && id == w {
				return
			}
		}
		addDiff(diffs, path)
	case json.Number:
		if !sameNumber(actual, w) {
			addDiff(diffs, path)
		}
	default:
		if actual != want {
			addDiff(diffs, path)
		}
	}
}

func compareArrays(actual, want []any, exact bool, path string, diffs *[]string, limit int) {
	if len(actual) != len(want) {
		addDiff(diffs, path)
		return
	}
	if wantIDs, ok := referenceKeys(want); ok {
		if actualIDs, ok := referenceKeys(actual); ok {
			byID := map[string][]any{}
			for i, id := range actualIDs {
				byID[id] = append(byID[id], actual[i])
			}
			for i, id := range wantIDs {
				matches := byID[id]
				if len(matches) == 0 {
					addDiff(diffs, fmt.Sprintf("%s[%s]", path, id))
					continue
				}
				byID[id] = matches[1:]
				compareSemantic(matches[0], want[i], exact, fmt.Sprintf("%s[%s]", path, id), diffs, limit)
			}
			return
		}
	}
	for i := range want {
		compareSemantic(actual[i], want[i], exact, path+"["+strconv.Itoa(i)+"]", diffs, limit)
	}
}

// referenceKeys returns the identity of each element when the array is a set
// of references: plain strings, or objects that all carry a non-empty id.
func referenceKeys(items []any) ([]string, bool) {
	keys := make([]string, len(items))
	for i, item := range items {
		switch typed := item.(type) {
		case string:
			keys[i] = typed
		case map[string]any:
			id, ok := typed["id"].(string)
			if !ok || id == "" {
				return nil, false
			}
			keys[i] = id
		default:
			return nil, false
		}
	}
	return keys, true
}

func isZero(value any) bool {
	switch typed := value.(type) {
	case nil:
		return true
	case bool:
		return !typed
	case string:
		return typed == ""
	case json.Number:
		f, err := typed.Float64()
		return err == nil && f == 0
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	}
	return false
}

func sameNumber(actual any, want json.Number) bool {
	a, ok := actual.(json.Number)
	if !ok {
		return false
	}
	if a == want {
		return true
	}
	af, errA := a.Float64()
	wf, errW := want.Float64()
	return errA == nil && errW == nil && af == wf
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func addDiff(diffs *[]string, path string) {
	if path == "" {
		path = "(document)"
	}
	*diffs = append(*diffs, path)
}
