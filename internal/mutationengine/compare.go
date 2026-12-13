package mutationengine

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ardasevinc/netbird-cli/internal/mutation"
)

// NetBird refreshes or derives some fields on its own: activity timestamps,
// membership counters, client-reported peer facts, and setup-key usage state.
// They are not configuration. Comparing them made plans drift whenever a peer
// reconnected or a user logged in, and made a successful peer rename look
// like a failure because NetBird rewrites dns_label from the new name.
//
// These fields are left out of every preimage and read-back comparison. They
// stay in the stored plan, so `nb stage show` still prints exactly what was
// read.
var serverOwnedEverywhere = []string{"peers_count", "resources_count", "last_seen", "last_login", "last_used"}

var serverOwnedPeerFields = []string{
	"connected", "connection_ip", "dns_label", "hostname", "os", "version", "kernel_version",
	"ui_version", "geoname_id", "city_name", "country_code", "network_addresses",
	"serial_number", "login_expired", "local_flags",
}

var serverOwnedSetupKeyFields = []string{"state", "valid", "used_times", "updated_at"}

// requestOnlyFields name path parameters that a plan carries in its request
// but that NetBird does not echo in the resource it returns.
var requestOnlyFields = []string{"zone_id", "network_id", "user_id", "peer_id", "token_id", "invite_id"}

// comparable removes the server-owned fields for one operation from a JSON
// object or a top-level collection of objects.
func comparable(operation string, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, err
	}
	topLevel := []string(nil)
	switch {
	case strings.HasPrefix(operation, "peers.") && !strings.HasPrefix(operation, "peers.ingress."):
		topLevel = serverOwnedPeerFields
	case strings.HasPrefix(operation, "setup_keys."):
		topLevel = serverOwnedSetupKeyFields
	}
	if items, ok := value.([]any); ok {
		for _, item := range items {
			dropKeys(item, topLevel)
		}
	} else {
		dropKeys(value, topLevel)
	}
	dropKeysRecursive(value, serverOwnedEverywhere)
	return json.Marshal(value)
}

func dropKeys(value any, keys []string) {
	object, ok := value.(map[string]any)
	if !ok {
		return
	}
	for _, key := range keys {
		delete(object, key)
	}
}

func dropKeysRecursive(value any, keys []string) {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range keys {
			delete(typed, key)
		}
		for _, child := range typed {
			dropKeysRecursive(child, keys)
		}
	case []any:
		for _, child := range typed {
			dropKeysRecursive(child, keys)
		}
	}
}

// withoutRequestOnlyFields drops path parameters such as zone_id from the
// intended state when the server's object does not carry them. Routes are the
// exception: their network_id is a real route field.
func withoutRequestOnlyFields(operation string, actual, intended []byte) ([]byte, error) {
	var actualObject, intendedObject map[string]any
	if err := json.Unmarshal(actual, &actualObject); err != nil {
		return intended, nil //nolint:nilerr // non-object read-backs are compared unchanged.
	}
	if err := json.Unmarshal(intended, &intendedObject); err != nil || intendedObject == nil {
		return intended, nil //nolint:nilerr // non-object intents are compared unchanged.
	}
	for _, key := range requestOnlyFields {
		if key == "network_id" && strings.HasPrefix(operation, "routes.") {
			continue
		}
		if _, present := actualObject[key]; !present {
			delete(intendedObject, key)
		}
	}
	return json.Marshal(intendedObject)
}

func equivalentFor(operation string, left, right []byte) (bool, error) {
	l, err := comparable(operation, left)
	if err != nil {
		return false, err
	}
	r, err := comparable(operation, right)
	if err != nil {
		return false, err
	}
	return mutation.SemanticEqual(l, r)
}

func equivalentCollectionFor(operation string, left, right []byte) (bool, error) {
	l, err := comparable(operation, left)
	if err != nil {
		return false, err
	}
	r, err := comparable(operation, right)
	if err != nil {
		return false, err
	}
	return mutation.EquivalentUnorderedCollection(l, r)
}

// classifyPreimageFor decides whether a staged update or delete still
// applies: the live object must mean the same as the staged preimage, unless
// it already states everything the plan intends.
func classifyPreimageFor(operation string, request, staged, live, intended []byte) (mutation.PreimageState, error) {
	if covers, err := intentCoversRequest(request, intended); err != nil {
		return "", err
	} else if covers && !isDeleteOperation(operation) {
		diffs, err := readBackDifferences(operation, live, intended)
		if err != nil {
			return "", err
		}
		if len(diffs) == 0 {
			return mutation.PreimageAlreadySatisfied, nil
		}
	}
	equal, err := equivalentFor(operation, staged, live)
	if err != nil {
		return "", err
	}
	if !equal {
		return mutation.PreimageDrifted, nil
	}
	return mutation.PreimageMatches, nil
}

// intentCoversRequest reports whether intended_after names every field the
// request changes. Only then can a live object that already contains the
// intent be treated as already applied without sending the request.
func intentCoversRequest(request, intended []byte) (bool, error) {
	var requestObject, intendedObject map[string]any
	if err := json.Unmarshal(request, &requestObject); err != nil {
		return false, nil //nolint:nilerr // non-object requests are never treated as satisfied.
	}
	if err := json.Unmarshal(intended, &intendedObject); err != nil || len(intendedObject) == 0 {
		return false, nil //nolint:nilerr // without an object intent there is nothing to cover.
	}
	for key := range requestObject {
		if key == "id" || strings.HasSuffix(key, "_ref") {
			continue
		}
		if containsString(requestOnlyFields, key) {
			continue
		}
		if _, ok := intendedObject[key]; !ok {
			return false, nil
		}
	}
	return true, nil
}

func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

// readBackDifferences lists the fields where the server's object does not
// state what intended_after states, by meaning rather than spelling.
func readBackDifferences(operation string, actual, intended []byte) ([]string, error) {
	intended, err := withoutRequestOnlyFields(operation, actual, intended)
	if err != nil {
		return nil, err
	}
	a, err := comparable(operation, actual)
	if err != nil {
		return nil, err
	}
	i, err := comparable(operation, intended)
	if err != nil {
		return nil, err
	}
	return mutation.Differences(a, i, 5)
}

// containsFor reports whether actual states everything intended states.
func containsFor(operation string, actual, intended []byte) (bool, error) {
	diffs, err := readBackDifferences(operation, actual, intended)
	return len(diffs) == 0, err
}

// collectionContainsIntentFor reports whether any object in the collection
// states everything intended states.
func collectionContainsIntentFor(operation string, collection, intent []byte) (bool, error) {
	var objects []json.RawMessage
	if err := json.Unmarshal(collection, &objects); err != nil {
		return false, err
	}
	for _, object := range objects {
		matches, err := containsFor(operation, object, intent)
		if err != nil {
			return false, err
		}
		if matches {
			return true, nil
		}
	}
	return false, nil
}

func describeDifferences(diffs []string) string {
	if len(diffs) == 0 {
		return ""
	}
	return " (differs at " + strings.Join(diffs, ", ") + ")"
}

// resolvedSecrets returns string values present in the dispatched request
// but not in the stored one: the secrets resolved from *_ref fields.
func resolvedSecrets(stored, dispatched []byte) []string {
	known := map[string]bool{}
	collectStrings(stored, func(s string) { known[s] = true })
	var secrets []string
	collectStrings(dispatched, func(s string) {
		if !known[s] && len(s) >= 4 {
			secrets = append(secrets, s)
		}
	})
	return secrets
}

func collectStrings(data []byte, visit func(string)) {
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return
	}
	var walk func(any)
	walk = func(v any) {
		switch typed := v.(type) {
		case string:
			visit(typed)
		case map[string]any:
			for _, child := range typed {
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(value)
}

// dispatchFailureReason explains a failed dispatch with NetBird's own message
// when there is one, with any resolved secret removed.
func dispatchFailureReason(operation string, err error, secrets []string) string {
	reason := operation + " did not produce a confirmed success"
	if err == nil {
		return reason
	}
	detail := err.Error()
	for _, secret := range secrets {
		detail = strings.ReplaceAll(detail, secret, "[redacted]")
	}
	return reason + ": " + detail
}

// driftError explains that the live resource no longer matches the plan and
// that nothing was sent.
func driftError(operation string, staged, live []byte) error {
	where := ""
	var stagedItems, liveItems []json.RawMessage
	if json.Unmarshal(staged, &stagedItems) == nil && json.Unmarshal(live, &liveItems) == nil {
		where = fmt.Sprintf(" (the collection changed: %d items when planned, %d now)", len(stagedItems), len(liveItems))
	} else if s, err := comparable(operation, staged); err == nil {
		if l, err := comparable(operation, live); err == nil {
			if diffs, err := mutation.Differences(l, s, 5); err == nil {
				where = describeDifferences(diffs)
			}
		}
	}
	return fmt.Errorf("%s not sent: the live state drifted from the plan's before%s; make a new plan with nb stage create", operation, where)
}
