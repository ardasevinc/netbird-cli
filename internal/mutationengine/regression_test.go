package mutationengine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ardasevinc/netbird-cli/internal/ledger"
	"github.com/ardasevinc/netbird-cli/internal/mutation"
	"github.com/ardasevinc/netbird-cli/internal/transport"
)

func stageFor(t *testing.T, store *ledger.Store, operation, request, before, intended string) ledger.Stage {
	t.Helper()
	stage, err := store.Create(context.Background(), ledger.StageInput{
		Profile: "default", ServerIdentity: "https://nb.test", AccountID: "account-1",
		Operation: operation, Request: json.RawMessage(request), Before: json.RawMessage(before),
		IntendedAfter: json.RawMessage(intended), Impact: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return stage
}

func applyStage(store *ledger.Store, remote *fakeRemote, stage ledger.Stage) (Result, error) {
	return Apply(context.Background(), store, remote, ApplyInput{
		StageID: stage.ID, Revision: stage.Revision, Profile: "default",
		ServerIdentity: "https://nb.test", AccountID: "account-1", AckAllBlocking: true,
	})
}

func openStore(t *testing.T) *ledger.Store {
	t.Helper()
	store, err := ledger.Open(t.TempDir() + "/ledger.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

// network_id is a route's own required field. Stripping it as if it were a
// path parameter made every route create fail with HTTP 422.
func TestRouteCreateKeepsNetworkIDInBody(t *testing.T) {
	store := openStore(t)
	request := `{"network_id":"office","network":"10.10.0.0/24","peer_groups":["g1"],"groups":["g2"],"enabled":true,"metric":9999}`
	created := `{"id":"r1","network_id":"office","network":"10.10.0.0/24","peer_groups":["g1"],"groups":["g2"],"enabled":true,"metric":9999}`
	stage := stageFor(t, store, "routes.create", request, `[]`, `{"network_id":"office","network":"10.10.0.0/24"}`)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", routeCollection: []byte(`[]`), routeAfter: []byte(created)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(remote.lastBody, &body); err != nil {
		t.Fatal(err)
	}
	if body["network_id"] != "office" {
		t.Fatalf("route body lost network_id: %s", remote.lastBody)
	}
	if result.State != mutation.ConfirmedSuccess {
		t.Fatalf("state = %s", result.State)
	}
}

// NetBird derives dns_label from a peer's name and refreshes status fields on
// its own. A rename used to be applied and then reported as partial.
func TestPeerRenameIgnoresServerDerivedFields(t *testing.T) {
	store := openStore(t)
	before := `{"id":"p1","name":"old","dns_label":"old.netbird.selfhosted","connected":false,"last_seen":"2026-01-01T00:00:00Z","groups":[{"id":"g1","name":"All","peers_count":3}]}`
	intended := `{"id":"p1","name":"new","dns_label":"old.netbird.selfhosted","connected":false,"last_seen":"2026-01-01T00:00:00Z","groups":[{"id":"g1","name":"All","peers_count":3}]}`
	// Between planning and apply the peer reconnected and another peer joined All.
	live := `{"id":"p1","name":"old","dns_label":"old.netbird.selfhosted","connected":true,"last_seen":"2026-01-02T00:00:00Z","groups":[{"id":"g1","name":"All","peers_count":4}]}`
	after := `{"id":"p1","name":"new","dns_label":"new.netbird.selfhosted","connected":true,"last_seen":"2026-01-02T00:00:00Z","groups":[{"id":"g1","name":"All","peers_count":4}]}`
	stage := stageFor(t, store, "peers.update", `{"id":"p1","name":"new"}`, before, intended)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", peerBefore: []byte(live), peerAfter: []byte(after)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != mutation.ConfirmedSuccess || remote.updates != 1 {
		t.Fatalf("result = %+v updates=%d", result, remote.updates)
	}
}

// Ignoring server-owned fields must not hide a real concurrent edit.
func TestPeerUpdateStillRefusesConfigurationDrift(t *testing.T) {
	store := openStore(t)
	before := `{"id":"p1","name":"old","ssh_enabled":false,"connected":false}`
	live := `{"id":"p1","name":"old","ssh_enabled":true,"connected":true}`
	stage := stageFor(t, store, "peers.update", `{"id":"p1","name":"new"}`, before, `{"id":"p1","name":"new","ssh_enabled":false,"connected":false}`)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", peerBefore: []byte(live)}
	if _, err := applyStage(store, remote, stage); err == nil || !strings.Contains(err.Error(), "drifted") {
		t.Fatalf("expected drift refusal, got %v", err)
	}
	if remote.updates != 0 {
		t.Fatal("drifted plan was dispatched")
	}
}

// zone_id addresses the record's zone in the URL; NetBird does not return it
// in the record. A successful create used to be reported as partial.
func TestDNSRecordCreateIgnoresZoneIDInIntendedState(t *testing.T) {
	store := openStore(t)
	request := `{"zone_id":"z1","name":"db.corp.internal","type":"A","content":"100.64.0.2","ttl":300}`
	created := `{"id":"r1","name":"db.corp.internal","type":"A","content":"100.64.0.2","ttl":300}`
	stage := stageFor(t, store, "dns.records.create", request, `[]`, request)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", dnsZoneCollection: []byte(`[]`), after: []byte(created)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != mutation.ConfirmedSuccess {
		t.Fatalf("state = %s", result.State)
	}
}

// Revoking a key changes NetBird's derived state and valid fields too.
func TestSetupKeyRevokeIgnoresDerivedState(t *testing.T) {
	store := openStore(t)
	before := `{"id":"k1","name":"laptops","revoked":false,"state":"valid","valid":true,"used_times":0,"updated_at":"a"}`
	intended := `{"id":"k1","name":"laptops","revoked":true,"state":"valid","valid":true,"used_times":0,"updated_at":"a"}`
	after := `{"id":"k1","name":"laptops","revoked":true,"state":"revoked","valid":false,"used_times":0,"updated_at":"b"}`
	stage := stageFor(t, store, "setup_keys.update", `{"id":"k1","revoked":true}`, before, intended)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", setupKeyBefore: []byte(before), setupKeyAfter: []byte(after)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != mutation.ConfirmedSuccess {
		t.Fatalf("state = %s", result.State)
	}
}

// A rejected request now carries NetBird's reason, but never a secret that
// was resolved from a *_ref only for dispatch.
func TestRejectedDispatchExplainsWithoutLeakingResolvedSecrets(t *testing.T) {
	reason := dispatchFailureReason("identity_providers.create",
		&transport.RequestError{Method: "POST", Path: "/api/identity-providers", StatusCode: 422, Dispatched: true, Description: "remote rejected request", ServerMessage: "client secret s3cr3t-value is invalid"},
		resolvedSecrets([]byte(`{"name":"idp","client_secret_ref":"env:IDP"}`), []byte(`{"name":"idp","client_secret":"s3cr3t-value"}`)))
	if strings.Contains(reason, "s3cr3t-value") {
		t.Fatalf("reason leaked a resolved secret: %q", reason)
	}
	if !strings.Contains(reason, "HTTP 422") || !strings.Contains(reason, "is invalid") {
		t.Fatalf("reason lost the server explanation: %q", reason)
	}
}

// Seen against a live server: the policy was created, but its read-back
// expands group IDs into objects and omits empty port_ranges, so nb reported
// partial and an agent trusting the exit code could create a duplicate.
func TestPolicyCreateComparesMeaningNotSpelling(t *testing.T) {
	store := openStore(t)
	request := `{"name":"web to db","enabled":true,"rules":[{"name":"pg","enabled":true,"action":"accept","protocol":"tcp","bidirectional":false,"sources":["g1"],"destinations":["g2"],"ports":["5432"],"port_ranges":[]}]}`
	created := `{"id":"p1","name":"web to db","description":"","enabled":true,"source_posture_checks":null,"rules":[{"id":"p1","name":"pg","description":"","enabled":true,"action":"accept","protocol":"tcp","bidirectional":false,"sources":[{"id":"g1","name":"web","peers_count":2,"resources_count":0}],"destinations":[{"id":"g2","name":"db","peers_count":1,"resources_count":0}],"ports":["5432"]}]}`
	stage := stageFor(t, store, "policies.create", request, `[]`, request)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", policyCollection: []byte(`[]`), policyAfter: []byte(created)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != mutation.ConfirmedSuccess || result.ResourceID != "p1" {
		t.Fatalf("result = %+v", result)
	}
}

// When a create really differs, the result must say the resource exists and
// where it differs, so nobody retries into a duplicate.
func TestPartialCreateNamesResourceAndFields(t *testing.T) {
	store := openStore(t)
	request := `{"name":"web to db","rules":[{"sources":["g1"],"ports":["5432"]}]}`
	created := `{"id":"p1","name":"web to db","rules":[{"sources":[{"id":"g1"}],"ports":["443"]}]}`
	stage := stageFor(t, store, "policies.create", request, `[]`, request)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", policyCollection: []byte(`[]`), policyAfter: []byte(created)}
	result, err := applyStage(store, remote, stage)
	if err == nil || result.State != mutation.Partial || result.ResourceID != "p1" {
		t.Fatalf("result = %+v err = %v", result, err)
	}
	for _, want := range []string{"created p1", "rules[0].ports", "do not retry"} {
		if !strings.Contains(result.Reason, want) {
			t.Errorf("reason %q does not mention %q", result.Reason, want)
		}
	}
}

// A partial intended_after must not let apply skip a request field it does
// not mention.
func TestAlreadySatisfiedRequiresIntentToCoverRequest(t *testing.T) {
	store := openStore(t)
	before := `{"id":"p1","name":"same","ssh_enabled":false}`
	after := `{"id":"p1","name":"same","ssh_enabled":true}`
	stage := stageFor(t, store, "peers.update", `{"id":"p1","name":"same","ssh_enabled":true}`, before, `{"name":"same"}`)
	remote := &fakeRemote{identity: "https://nb.test", account: "account-1", peerBefore: []byte(before), peerAfter: []byte(after)}
	result, err := applyStage(store, remote, stage)
	if err != nil {
		t.Fatal(err)
	}
	if remote.updates != 1 || result.State != mutation.ConfirmedSuccess {
		t.Fatalf("update was skipped: %+v updates=%d", result, remote.updates)
	}
}
