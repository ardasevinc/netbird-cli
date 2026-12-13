package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetJSONSendsBearerAndBoundsBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, Token: "token", HTTP: server.Client(), MaxBody: 64})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]bool
	if err := client.GetJSON(context.Background(), "/api/instance", &result); err != nil {
		t.Fatal(err)
	}
	if !result["ok"] {
		t.Fatalf("result = %v", result)
	}
}

func TestGetJSONRejectsOversizedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"long":"this exceeds the configured bound"}`))
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, HTTP: server.Client(), MaxBody: 8})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.GetJSON(context.Background(), "/api/instance", &json.RawMessage{}); err == nil {
		t.Fatal("expected oversized response to fail")
	}
}

func TestRequestErrorPreservesHTTPContext(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, HTTP: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	err = client.GetJSON(context.Background(), "/api/ingress/peers", &json.RawMessage{})
	if err == nil {
		t.Fatal("expected 404 to fail")
	}
	if got, want := err.Error(), "remote rejected request (HTTP 404 GET /api/ingress/peers)"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	var requestErr *RequestError
	if !errors.As(err, &requestErr) {
		t.Fatalf("error does not preserve RequestError: %v", err)
	}
	if requestErr.Method != http.MethodGet || requestErr.Path != "/api/ingress/peers" || requestErr.StatusCode != http.StatusNotFound {
		t.Fatalf("request context = %+v", requestErr)
	}
}

func TestRequestPreservesEscapedPathSegments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/api/policies/policy%2Fone" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, HTTP: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]bool
	if err := client.GetJSON(context.Background(), "/api/policies/policy%2Fone", &result); err != nil {
		t.Fatal(err)
	}
}

func TestDebugLoggingDoesNotIncludeBearerToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	var logs bytes.Buffer
	client, err := New(Config{BaseURL: server.URL, Token: "secret-token", HTTP: server.Client(), LogLevel: "debug", LogWriter: &logs})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.GetJSON(context.Background(), "/api/instance", &map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("/api/instance")) || !bytes.Contains(logs.Bytes(), []byte("status=200")) {
		t.Fatalf("missing request diagnostics: %s", logs.String())
	}
	if bytes.Contains(logs.Bytes(), []byte("secret-token")) {
		t.Fatalf("bearer token leaked in diagnostics: %s", logs.String())
	}
}

// NetBird explains a rejected request only in the error body's message field.
// Without it an operator sees "remote rejected request" and cannot tell a bad
// field from a missing permission.
func TestRequestErrorKeepsOnlyBoundedServerMessage(t *testing.T) {
	long := strings.Repeat("x", 500)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		if r.URL.Path == "/api/long" {
			_, _ = w.Write([]byte(`{"message":"` + long + `","code":422,"other":"kept out"}`))
			return
		}
		_, _ = w.Write([]byte(`{"message":"only one of 'peer' or\n'peer_groups' should be provided","code":422,"other":"kept out"}`))
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, HTTP: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.DoJSON(context.Background(), http.MethodPost, "/api/routes", map[string]string{}, nil)
	if got, want := err.Error(), "remote rejected request (HTTP 422 POST /api/routes): only one of 'peer' or 'peer_groups' should be provided"; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
	err = client.GetJSON(context.Background(), "/api/long", &json.RawMessage{})
	if strings.Contains(err.Error(), "kept out") || len(err.Error()) > 300 {
		t.Fatalf("server message was not bounded: %q", err.Error())
	}
}

func TestRequestErrorExplainsAuthFailures(t *testing.T) {
	status := http.StatusUnauthorized
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	defer server.Close()
	client, err := New(Config{BaseURL: server.URL, HTTP: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.GetJSON(context.Background(), "/api/groups", &json.RawMessage{}); !strings.Contains(err.Error(), "credential_ref") {
		t.Fatalf("401 error has no next step: %q", err)
	}
	status = http.StatusForbidden
	if err := client.GetJSON(context.Background(), "/api/groups", &json.RawMessage{}); !strings.Contains(err.Error(), "role") {
		t.Fatalf("403 error has no next step: %q", err)
	}
}
