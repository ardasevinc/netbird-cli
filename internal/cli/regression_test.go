package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ardasevinc/netbird-cli/internal/config"
	"github.com/ardasevinc/netbird-cli/internal/ledger"
	"github.com/ardasevinc/netbird-cli/internal/version"
)

func run(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	root := args
	if stdin != "" {
		// Execute reads stdin through cobra; feed it through os.Stdin.
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.WriteString(stdin); err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		old := os.Stdin
		os.Stdin = r
		t.Cleanup(func() { os.Stdin = old })
	}
	code := Execute(context.Background(), root, &stdout, &stderr, version.Info{Version: "9.9.9", Commit: "abc", Date: "now"})
	return code, stdout.String(), stderr.String()
}

func TestVersionFlag(t *testing.T) {
	code, stdout, _ := run(t, "", "--version")
	if code != 0 || !strings.Contains(stdout, "9.9.9") {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
}

// JSON errors used to say invalid_input for every failure, so an agent could
// not tell a typo from a refused safety check.
func TestJSONErrorCodeMatchesExitCode(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"a1\"\nread_only = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := run(t, "", "--json", "--config", configPath, "--state", filepath.Join(dir, "l.db"), "apply", "abc@1")
	var envelope struct {
		Error struct {
			Code  string `json:"code"`
			Class string `json:"class"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatal(err)
	}
	if code != 6 || envelope.Error.Code != "safety_conflict" || envelope.Error.Class != "conflict" {
		t.Fatalf("code=%d envelope=%s", code, stdout)
	}
}

// --jsonl emitted the whole list as one record for results whose array is
// not under a well-known key, such as setup_keys.
func TestJSONLStreamsNamedListItems(t *testing.T) {
	items, _ := streamItems(map[string]any{"setup_keys": []any{map[string]any{"id": "a"}, map[string]any{"id": "b"}}, "completeness": map[string]any{"state": "complete"}})
	if len(items) != 2 {
		t.Fatalf("items = %v", items)
	}
	items, _ = streamItems(map[string]any{"tokens": []any{"x"}, "user_id": "u1", "completeness": nil})
	if len(items) != 1 || items[0] != "x" {
		t.Fatalf("items = %v", items)
	}
	items, _ = streamItems(map[string]any{"settings": map[string]any{"a": 1}, "completeness": nil})
	if len(items) != 1 {
		t.Fatalf("a single object must stay one record: %v", items)
	}
}

func fakeServer(t *testing.T, routes map[string]string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// A plan no longer needs a hand-copied before: nb reads it with the same
// request apply repeats, and derives intended_after from the request.
func TestStageCreateReadsBeforeAndDerivesIntent(t *testing.T) {
	server := fakeServer(t, map[string]string{"GET /api/groups": `[{"id":"g0","name":"All","peers":[]}]`})
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \""+server.URL+"\"\nserver_identity = \""+server.URL+"\"\naccount_id = \"a1\"\ncredential_ref = \"env:NB_REGRESSION_TOKEN\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NB_REGRESSION_TOKEN", "token")
	code, stdout, stderr := run(t, `{"operation":"groups.create","request":{"name":"web"}}`, "--config", configPath, "--state", filepath.Join(dir, "l.db"), "stage", "create", "--from-json")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	for _, want := range []string{"before: read from the server", "intended_after: derived", "blocking impact.group_create", "--ack impact.group_create"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

// A profile without server_identity and account_id used to accept plans
// that no profile could ever apply.
func TestStageCreateRefusesProfileThatCannotApply(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := run(t, `{"operation":"groups.create","request":{"name":"web"},"before":[],"intended_after":{"name":"web"}}`, "--config", configPath, "--state", filepath.Join(dir, "l.db"), "stage", "create", "--from-json")
	if code != 3 || !strings.Contains(stderr, "nb profile add") {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
}

func TestProfileAddDiscoversAccountAndPinsServer(t *testing.T) {
	server := fakeServer(t, map[string]string{"GET /api/accounts": `[{"id":"acct-7"}]`})
	dir := t.TempDir()
	configPath := filepath.Join(dir, "nb", "config.toml")
	t.Setenv("NB_REGRESSION_TOKEN", "token")
	code, stdout, stderr := run(t, "", "--config", configPath, "profile", "add", "lab", "--url", server.URL, "--token-ref", "env:NB_REGRESSION_TOKEN")
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr)
	}
	file, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := file.Profile("lab")
	if err != nil {
		t.Fatal(err)
	}
	if profile.AccountID != "acct-7" || profile.ServerIdentity != server.URL || profile.CanApply() != "" || !strings.Contains(stdout, "--profile lab") {
		t.Fatalf("profile = %+v stdout=%s", profile, stdout)
	}
	info, err := os.Stat(configPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %v %v", info.Mode(), err)
	}
	if code, _, _ := run(t, "", "--config", configPath, "profile", "add", "lab", "--url", server.URL, "--token-ref", "env:NB_REGRESSION_TOKEN"); code != 6 {
		t.Fatalf("adding an existing profile must refuse, code=%d", code)
	}
}

// Retrying apply on a plan that already succeeded used to report drift
// (exit 6) because the change itself altered the live state.
func TestApplyAgainAfterSuccessIsANoOp(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"a1\"\ncredential_ref = \"env:NB_REGRESSION_TOKEN\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NB_REGRESSION_TOKEN", "token")
	statePath := filepath.Join(dir, "l.db")
	store, err := ledger.Open(statePath)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := store.Create(context.Background(), ledger.StageInput{Profile: "default", ServerIdentity: "https://netbird.example.test", AccountID: "a1", Operation: "groups.create", Request: json.RawMessage(`{"name":"web"}`), Before: json.RawMessage(`[]`), IntendedAfter: json.RawMessage(`{"name":"web"}`), Impact: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	attempt, err := store.BeginAttempt(context.Background(), stage.ID, stage.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetAttemptState(context.Background(), attempt.ID, "confirmed_success"); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	// No server answers at this address: a no-op must not contact it.
	code, stdout, stderr := run(t, "", "--config", configPath, "--state", statePath, "apply", stage.ID+"@1")
	if code != 0 || !strings.Contains(stdout, "already applied") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}
