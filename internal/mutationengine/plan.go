package mutationengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrPlanInput marks a plan that cannot be read because its own input is
// incomplete, as opposed to a server or network failure.
var ErrPlanInput = errors.New("incomplete plan")

// ReadPreimage reads the live state that a plan for operation records as its
// before value. It uses the same read that apply repeats, so a plan made
// with it matches what apply checks.
func ReadPreimage(ctx context.Context, remote Remote, operation string, request json.RawMessage) (json.RawMessage, error) {
	var target requestTarget
	if err := json.Unmarshal(request, &target); err != nil {
		return nil, fmt.Errorf("decode %s request: %w", operation, err)
	}
	if operation == "users.invites.accept" {
		return nil, fmt.Errorf("%w: users.invites.accept needs an explicit before; nb cannot read an invite before it is accepted", ErrPlanInput)
	}
	if target.ID == "" && !isCreateOperation(operation) && !isTargetlessOperation(operation) && !isUserTokenDeleteOperation(operation) {
		return nil, fmt.Errorf("%w: %s request needs the target id in \"id\" so nb can read the current state", ErrPlanInput, operation)
	}
	return readPreimage(ctx, remote, operation, target)
}

// derivableFamilies are the resources whose read-back has the same meaning
// as the request, so intended_after can be derived from the request. Other
// operations (integrations, billing, MSP, sync and invite flows) need an
// explicit intended_after.
var derivableFamilies = []string{
	"groups.", "policies.", "routes.", "peers.update", "peers.delete", "networks.",
	"dns.", "posture_checks.", "setup_keys.", "users.create", "users.update", "users.delete",
	"users.tokens.", "accounts.update",
}

// writeOnlyFields are request fields that NetBird never returns in the same
// form, so they are left out of a derived intended_after.
var writeOnlyFields = []string{"id", "expires_in"}

// DeriveIntendedAfter builds intended_after when a plan leaves it out:
// empty for a delete, the request for a create, and the preimage with the
// request applied for an update.
func DeriveIntendedAfter(operation string, request, before json.RawMessage) (json.RawMessage, error) {
	if isDeleteOperation(operation) {
		return json.RawMessage(`{}`), nil
	}
	derivable := false
	for _, family := range derivableFamilies {
		derivable = derivable || strings.HasPrefix(operation, family)
	}
	if !derivable {
		return nil, fmt.Errorf("%s needs an explicit intended_after: the fields the resource must have afterwards", operation)
	}
	var requestObject map[string]any
	if err := json.Unmarshal(request, &requestObject); err != nil || requestObject == nil {
		return nil, fmt.Errorf("%s request must be a JSON object", operation)
	}
	for _, field := range writeOnlyFields {
		delete(requestObject, field)
	}
	for _, field := range requestOnlyFields {
		if field == "network_id" && strings.HasPrefix(operation, "routes.") {
			continue
		}
		delete(requestObject, field)
	}
	for key := range requestObject {
		if strings.HasSuffix(key, "_ref") {
			delete(requestObject, key)
		}
	}
	if isCreateOperation(operation) {
		return json.Marshal(requestObject)
	}
	var beforeObject map[string]any
	if err := json.Unmarshal(before, &beforeObject); err != nil || beforeObject == nil {
		return nil, fmt.Errorf("%s before must be the resource object to derive intended_after; give intended_after explicitly", operation)
	}
	return json.Marshal(mergeObjects(beforeObject, requestObject))
}

// mergeObjects applies patch to base: nested objects merge, everything else
// replaces.
func mergeObjects(base, patch map[string]any) map[string]any {
	merged := make(map[string]any, len(base)+len(patch))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range patch {
		baseChild, baseIsObject := merged[key].(map[string]any)
		patchChild, patchIsObject := value.(map[string]any)
		if baseIsObject && patchIsObject {
			merged[key] = mergeObjects(baseChild, patchChild)
			continue
		}
		merged[key] = value
	}
	return merged
}
