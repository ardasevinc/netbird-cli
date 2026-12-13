package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ardasevinc/netbird-cli/internal/version"
)

func TestStageCreateShowAndCancel(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"groups.update","request":{"id":"g1"},"before":{"name":"old"},"intended_after":{"name":"new"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var created struct {
		Data struct {
			StageID  string `json:"stage_id"`
			Revision int    `json:"revision"`
		} `json:"data"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Data.StageID == "" || created.Data.Revision != 1 {
		t.Fatalf("unexpected stage result: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), `"classification":"metadata_only"`) {
		t.Fatalf("stage result omitted impact evidence: %s", stdout.String())
	}
	stdout.Reset()
	root.SetArgs([]string{"stage", "show", created.Data.StageID + "@1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	root.SetArgs([]string{"stage", "cancel", created.Data.StageID + "@1"})
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"cancelled":true`) {
		t.Fatalf("unexpected cancel result: %s", stdout.String())
	}
}

func TestStageCreateRejectsNormalizedPreimage(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	root := newRoot(state, &bytes.Buffer{}, &bytes.Buffer{}, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"groups.create","request":{"name":"new"},"before":{"schema":"nb/v1/groups-list-result","ok":true,"operation":"groups.list","data":{"groups":[]}},"intended_after":{"name":"new"}}`))
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not an exact raw preimage") {
		t.Fatalf("expected normalized preimage rejection, got %v", err)
	}
}

func TestStageCreatePolicyRuleChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"policies.update","request":{"id":"p1"},"before":{"id":"p1","name":"policy","rules":[]},"intended_after":{"id":"p1","name":"policy","rules":[{"action":"accept"}]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.policy_rule_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("policy impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateBillingCheckoutRequiresCloudEntitlementAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"billing.checkout.create","request":{"baseURL":"https://app.example/success","priceID":"price_business","enableTrial":true},"before":{"active":true,"plan_tier":"basic","price_id":"price_basic"},"intended_after":{"session_id":"cs_test_123","url":"https://checkout.example/cs_test_123"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	output := stdout.String()
	if !strings.Contains(output, `"code":"impact.billing_checkout_create"`) || !strings.Contains(output, `"availability":"cloud_entitled"`) {
		t.Fatalf("billing checkout stage evidence missing: %s", output)
	}
}

func TestStageCreateAccountUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"accounts.update","request":{"id":"account-1","settings":{"peer_login_expiration_enabled":false}},"before":{"id":"account-1","settings":{"peer_login_expiration_enabled":true}},"intended_after":{"id":"account-1","settings":{"peer_login_expiration_enabled":false}}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.account_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("account impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAccountDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"accounts.delete","request":{"id":"account-1"},"before":{"id":"account-1","domain":"example.test"},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.account_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("account delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePostureCheckRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"posture_checks.create","request":{"name":"managed","checks":{"process_check":{"processes":[{"linux_path":"/usr/bin/netbird"}]}}},"before":[],"intended_after":{"id":"pc-2","name":"managed","checks":{"process_check":{"processes":[{"linux_path":"/usr/bin/netbird"}]}}}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.posture_check_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("posture check acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePostureCheckUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"posture_checks.update","request":{"id":"pc-1","name":"managed-v2","checks":{}},"before":{"id":"pc-1","name":"managed","checks":{}},"intended_after":{"id":"pc-1","name":"managed-v2","checks":{}}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.posture_check_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("posture check update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePostureCheckDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"posture_checks.delete","request":{"id":"pc-1"},"before":{"id":"pc-1","name":"managed","checks":{}},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.posture_check_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("posture check delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateIngressPeerRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"ingress.peers.create","request":{"peer_id":"peer-1","region":"eu","enabled":true},"before":[],"intended_after":{"id":"ing-2","peer_id":"peer-1","region":"eu","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.ingress_peer_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("ingress peer acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateIngressPeerUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"ingress.peers.update","request":{"id":"ing-1","enabled":false},"before":{"id":"ing-1","peer_id":"peer-1","enabled":true},"intended_after":{"id":"ing-1","peer_id":"peer-1","enabled":false}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.ingress_peer_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("ingress peer update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateIngressPeerDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"ingress.peers.delete","request":{"id":"ing-1"},"before":{"id":"ing-1","peer_id":"peer-1","enabled":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.ingress_peer_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("ingress peer delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateIngressPortAllocationMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name, operation, request, before, after, finding string
	}{
		{"create", "peers.ingress.ports.create", `{"peer_id":"peer-1","name":"web","enabled":true}`, `[]`, `{"id":"alloc-1","name":"web","enabled":true}`, "impact.ingress_port_allocation_create"},
		{"update", "peers.ingress.ports.update", `{"peer_id":"peer-1","id":"alloc-1","enabled":false}`, `{"id":"alloc-1","name":"web","enabled":true}`, `{"id":"alloc-1","name":"web","enabled":false}`, "impact.ingress_port_allocation_change"},
		{"delete", "peers.ingress.ports.delete", `{"peer_id":"peer-1","id":"alloc-1"}`, `{"id":"alloc-1","name":"web","enabled":true}`, `{}`, "impact.ingress_port_allocation_delete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("ingress port acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateEDRBypassMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name, operation, before, after, finding string
	}{
		{"create", "peers.edr.bypass.create", `[]`, `{"peer_id":"peer-1"}`, "impact.edr_bypass_create"},
		{"delete", "peers.edr.bypass.delete", `[{"peer_id":"peer-1"}]`, `{}`, "impact.edr_bypass_delete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":{"id":"peer-1"},"before":%s,"intended_after":%s}`, tc.operation, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("EDR bypass acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateAgentNetworkSettingsUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.settings.update","request":{"enabled":false},"before":{"enabled":true},"intended_after":{"enabled":false}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_settings_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network settings acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkSettingsCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.settings.create","request":{"enabled":true},"before":{},"intended_after":{"enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_settings_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network settings create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkSettingsDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.settings.delete","request":{},"before":{"enabled":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_settings_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network settings delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkBudgetRuleCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.budget_rules.create","request":{"name":"monthly","enabled":true},"before":[],"intended_after":{"id":"rule-1","name":"monthly","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_budget_rule_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network budget rule create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkBudgetRuleUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.budget_rules.update","request":{"id":"rule-1","name":"monthly","enabled":false},"before":{"id":"rule-1","name":"monthly","enabled":true},"intended_after":{"id":"rule-1","name":"monthly","enabled":false}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_budget_rule_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network budget rule update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkBudgetRuleDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.budget_rules.delete","request":{"id":"rule-1"},"before":{"id":"rule-1","name":"monthly","enabled":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.agent_network_budget_rule_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("agent-network budget rule delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAgentNetworkGuardrailMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		request   string
		before    string
		after     string
		finding   string
	}{
		{name: "create", operation: "agent_network.guardrails.create", request: `{"name":"strict"}`, before: `[]`, after: `{"id":"guard-1","name":"strict","checks":{}}`, finding: "impact.agent_network_guardrail_create"},
		{name: "update", operation: "agent_network.guardrails.update", request: `{"id":"guard-1","name":"strict"}`, before: `{"id":"guard-1","name":"old","checks":{}}`, after: `{"id":"guard-1","name":"strict","checks":{}}`, finding: "impact.agent_network_guardrail_change"},
		{name: "delete", operation: "agent_network.guardrails.delete", request: `{"id":"guard-1"}`, before: `{"id":"guard-1","name":"strict","checks":{}}`, after: `{}`, finding: "impact.agent_network_guardrail_delete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("guardrail acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateAgentNetworkPolicyMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		request   string
		before    string
		after     string
		finding   string
	}{
		{name: "create", operation: "agent_network.policies.create", request: `{"name":"engineering"}`, before: `[]`, after: `{"id":"policy-1","name":"engineering","source_groups":["group-1"]}`, finding: "impact.agent_network_policy_create"},
		{name: "update", operation: "agent_network.policies.update", request: `{"id":"policy-1","name":"engineering","enabled":false}`, before: `{"id":"policy-1","name":"engineering","enabled":true}`, after: `{"id":"policy-1","name":"engineering","enabled":false}`, finding: "impact.agent_network_policy_change"},
		{name: "delete", operation: "agent_network.policies.delete", request: `{"id":"policy-1"}`, before: `{"id":"policy-1","name":"engineering","enabled":true}`, after: `{}`, finding: "impact.agent_network_policy_delete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("policy acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateAgentNetworkProviderMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name, operation, request, before, after, finding string
	}{
		{"create", "agent_network.providers.create", `{"name":"OpenAI","api_key_ref":"env:PROVIDER_KEY"}`, `[]`, `{"id":"provider-1","name":"OpenAI"}`, "impact.agent_network_provider_create"},
		{"update", "agent_network.providers.update", `{"id":"provider-1","name":"OpenAI","api_key_ref":"env:PROVIDER_KEY"}`, `{"id":"provider-1","name":"OpenAI"}`, `{"id":"provider-1","name":"OpenAI","enabled":false}`, "impact.agent_network_provider_change"},
		{"delete", "agent_network.providers.delete", `{"id":"provider-1"}`, `{"id":"provider-1","name":"OpenAI"}`, `{}`, "impact.agent_network_provider_delete"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("provider acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateRejectsPersistedProviderAPIKey(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"agent_network.providers.create","request":{"name":"OpenAI","api_key":"super-secret"},"before":[],"intended_after":{"name":"OpenAI"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "api_key_ref") {
		t.Fatalf("expected persisted secret rejection, got %v", err)
	}
	if strings.Contains(stdout.String()+stderr.String(), "super-secret") {
		t.Fatal("provider secret leaked to command output")
	}
}

func TestStageCreateUserPasswordRequiresExternalRefs(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.password.update","request":{"id":"user-1","old_password":"OldPass123!","new_password":"NewPass123!"},"before":{"id":"user-1","status":"active"},"intended_after":{"id":"user-1","status":"active"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "old_password_ref") {
		t.Fatalf("expected persisted password rejection, got %v", err)
	}
	if strings.Contains(stdout.String()+stderr.String(), "OldPass123!") || strings.Contains(stdout.String()+stderr.String(), "NewPass123!") {
		t.Fatal("password leaked to command output")
	}
}

func TestStageCreateUserPasswordRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.password.update","request":{"id":"user-1","old_password_ref":"env:OLD_PASSWORD","new_password_ref":"env:NEW_PASSWORD"},"before":{"id":"user-1","status":"active"},"intended_after":{"id":"user-1","status":"active"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.user_password_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("password acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateUserInviteResendRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.invite.resend","request":{"id":"user-1"},"before":{"id":"user-1","status":"pending"},"intended_after":{"id":"user-1","status":"pending"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.user_invite_resend"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("invite resend acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateInviteAcceptRequiresExternalRefs(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.invites.accept","request":{"invite_token":"nbi-secret","password":"NewPass123!"},"before":{"email":"a@example.com","valid":true},"intended_after":{"success":true}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "invite_token_ref") {
		t.Fatalf("expected persisted invite secret rejection, got %v", err)
	}
	if strings.Contains(stdout.String()+stderr.String(), "nbi-secret") || strings.Contains(stdout.String()+stderr.String(), "NewPass123!") {
		t.Fatal("invite acceptance secret leaked to command output")
	}
}

func TestStageCreateInviteAcceptRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.invites.accept","request":{"invite_token_ref":"env:INVITE_TOKEN","password_ref":"env:INVITE_PASSWORD"},"before":{"email":"a@example.com","valid":true},"intended_after":{"success":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.invite_accept"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("invite acceptance finding missing: %s", stdout.String())
	}
}

func TestStageCreateUserLifecycleMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name, operation, request, before, after, finding string
	}{
		{"create", "users.create", `{"email":"a@example.com","role":"user","auto_groups":[],"is_service_user":false}`, `[]`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":false}`, "impact.user_create"},
		{"update", "users.update", `{"id":"user-1","role":"admin","auto_groups":[],"is_blocked":false}`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":false}`, `{"id":"user-1","email":"a@example.com","role":"admin","auto_groups":[],"is_blocked":false,"pending_approval":false}`, "impact.user_change"},
		{"delete", "users.delete", `{"id":"user-1"}`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":false}`, `{}`, "impact.user_delete"},
		{"approve", "users.approve", `{"id":"user-1"}`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":true}`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":false}`, "impact.user_approve"},
		{"reject", "users.reject", `{"id":"user-1"}`, `{"id":"user-1","email":"a@example.com","role":"user","auto_groups":[],"is_blocked":false,"pending_approval":true}`, `{}`, "impact.user_reject"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("user acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateUserTokenDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.tokens.delete","request":{"user_id":"user-1","token_id":"token-1"},"before":{"id":"token-1","name":"agent"},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.user_token_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("token delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateUserTokenCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"users.tokens.create","request":{"user_id":"user-1","name":"agent","expires_in":30},"before":[],"intended_after":{"id":"token-1","name":"agent","created_by":"user-1"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.user_token_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("token create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateSetupKeyDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"setup_keys.delete","request":{"id":"key-1"},"before":{"id":"key-1","name":"bootstrap","valid":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.setup_key_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("setup key acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateSetupKeyCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"setup_keys.create","request":{"name":"bootstrap","type":"reusable","expires_in":86400,"auto_groups":[],"usage_limit":0},"before":[],"intended_after":{"id":"key-1","name":"bootstrap","valid":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.setup_key_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("setup key create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateSetupKeyUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"setup_keys.update","request":{"id":"key-1","revoked":true,"auto_groups":[]},"before":{"id":"key-1","revoked":false,"auto_groups":[]},"intended_after":{"id":"key-1","revoked":true,"auto_groups":[]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	output := stdout.String()
	if !strings.Contains(output, "impact.setup_key_change") || !strings.Contains(output, "blocking") {
		t.Fatalf("unexpected stage output: %s", output)
	}
}

func TestStageCreateTemporaryAccessRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"peers.temporary_access.create","request":{"id":"peer-1","name":"temp-host","wg_pub_key":"pub","rules":["tcp/80"]},"before":{"id":"peer-1","name":"target"},"intended_after":{"id":"temp-1","name":"temp-host","rules":["tcp/80"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.temporary_access_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("temporary access acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateEventStreamingRequiresConfigReference(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"event_streaming.create","request":{"platform":"s3","enabled":true,"config":{"bucket":"secret"}},"before":[],"intended_after":{"id":"stream-1","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "config_ref") {
		t.Fatalf("expected config_ref validation, got %v", err)
	}
}

func TestStageCreateIdentityProviderRequiresClientSecretReference(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"identity_providers.create","request":{"type":"oidc","name":"zitadel","issuer":"https://idp.example","client_id":"client-1","client_secret":"secret"},"before":[],"intended_after":{"id":"idp-1","name":"zitadel"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "client_secret_ref") {
		t.Fatalf("expected client_secret_ref validation, got %v", err)
	}
}

func TestStageCreateReverseProxyTokenRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"reverse_proxy_tokens.create","request":{"name":"byop","expires_in":0},"before":[],"intended_after":{"id":"token-1","name":"byop"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.reverse_proxy_token_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("reverse proxy token acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateReverseProxyDomainRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"reverse_proxy_domains.create","request":{"domain":"app.example.com"},"before":[],"intended_after":{"id":"domain-1","domain":"app.example.com"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.reverse_proxy_domain_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("reverse proxy domain acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateReverseProxyServiceRejectsRawAuth(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"reverse_proxy_services.create","request":{"name":"app","domain":"app.example.com","auth":{"password_auth":{"password":"secret"}}},"before":[],"intended_after":{"id":"service-1","domain":"app.example.com"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "auth_ref") {
		t.Fatalf("expected auth_ref validation, got %v", err)
	}
}

func TestStageCreateReverseProxyServiceRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"reverse_proxy_services.create","request":{"name":"app","domain":"app.example.com","auth_ref":"pa:proxy-auth"},"before":[],"intended_after":{"id":"service-1","domain":"app.example.com"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.reverse_proxy_service_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("reverse proxy service acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNotificationChannelRejectsRawTarget(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"notification_channels.create","request":{"type":"webhook","target":{"url":"https://hooks.example","headers":{"Authorization":"secret"}}},"before":[],"intended_after":{"id":"channel-1","type":"webhook"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "target_ref") {
		t.Fatalf("expected target_ref validation, got %v", err)
	}
}

func TestStageCreateNotificationChannelRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"notification_channels.create","request":{"type":"webhook","target_ref":"pa:notification-target"},"before":[],"intended_after":{"id":"channel-1","type":"webhook"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.notification_channel_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("notification channel acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePeerJobRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"peers.jobs.create","request":{"peer_id":"peer-1","workload":{"type":"bundle","parameters":{"anonymize":true}}},"before":{"id":"peer-1","connected":true},"intended_after":{"id":"job-1","status":"pending","workload":{"type":"bundle"}}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.peer_job_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("peer job acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAzureIDPRejectsRawSecret(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"azure_idp.create","request":{"client_id":"client","client_secret":"secret","tenant_id":"tenant","host":"microsoft.com"},"before":[],"intended_after":{"id":1,"client_id":"client"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "client_secret_ref") {
		t.Fatalf("expected client_secret_ref validation, got %v", err)
	}
}

func TestStageCreateAzureIDPRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"azure_idp.create","request":{"client_id":"client","client_secret_ref":"pa:azure-secret","tenant_id":"tenant","host":"microsoft.com"},"before":[],"intended_after":{"id":1,"client_id":"client"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.azure_idp_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("Azure IDP acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateAzureIDPSyncRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"azure_idp.sync","request":{"id":"1"},"before":{"id":1,"enabled":true},"intended_after":{"id":1,"enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.azure_idp_sync"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("Azure IDP sync acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateGoogleIDPRejectsRawSecret(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"google_idp.create","request":{"customer_id":"customer","service_account_key":"secret"},"before":[],"intended_after":{"id":1,"customer_id":"customer"}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "service_account_key_ref") {
		t.Fatalf("expected service_account_key_ref validation, got %v", err)
	}
}

func TestStageCreateGoogleIDPRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"google_idp.create","request":{"customer_id":"customer","service_account_key_ref":"pa:google-key"},"before":[],"intended_after":{"id":1,"customer_id":"customer"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.google_idp_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("Google IDP acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateGoogleIDPSyncRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"google_idp.sync","request":{"id":"1"},"before":{"id":1,"enabled":true},"intended_after":{"id":1,"enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.google_idp_sync"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("Google IDP sync acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateEDRRejectsRawSecret(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"edr.intune.create","request":{"client_id":"client","tenant_id":"tenant","secret":"raw","groups":[],"last_synced_interval":24},"before":null,"intended_after":{"id":1,"enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "secret_ref") {
		t.Fatalf("expected secret_ref validation, got %v", err)
	}
}

func TestStageCreateEDRRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"edr.intune.create","request":{"client_id":"client","tenant_id":"tenant","secret_ref":"pa:intune-secret","groups":[],"last_synced_interval":24},"before":null,"intended_after":{"id":1,"enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.edr_intune_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("EDR acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateSCIMRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: filepath.Join(temp, "ledger.db")}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"scim.create","request":{"prefix":"acme","provider":"okta"},"before":[],"intended_after":{"id":1,"prefix":"acme","provider":"okta"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.scim_scim_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("SCIM acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateRouteChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"routes.update","request":{"id":"r1","enabled":false},"before":{"id":"r1","description":"route","enabled":true,"metric":10,"groups":["g1"]},"intended_after":{"id":"r1","description":"route","enabled":false,"metric":10,"groups":["g1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.route_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("route impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePeerChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"peers.update","request":{"id":"p1","approval_required":true},"before":{"id":"p1","name":"peer","approval_required":false,"connected":true},"intended_after":{"id":"p1","name":"peer","approval_required":true,"connected":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.peer_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("peer impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.update","request":{"id":"n1","name":"office"},"before":{"id":"n1","name":"office","policies":["p1"],"resources":["r1"],"routers":["rt1"]},"intended_after":{"id":"n1","name":"office","policies":["p2"],"resources":["r1"],"routers":["rt1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePolicyDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"policies.delete","request":{"id":"p1"},"before":{"id":"p1","name":"policy","rules":[]},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.policy_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("policy delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePolicyCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"policies.create","request":{"name":"allow-office","enabled":true,"rules":[{"name":"allow-all","description":"","enabled":true,"action":"accept","protocol":"all","bidirectional":true,"sources":["all"],"destinations":["all"],"ports":[],"port_ranges":[]}]},"before":[],"intended_after":{"name":"allow-office","enabled":true,"rules":[{"name":"allow-all","description":"","enabled":true,"action":"accept","protocol":"all","bidirectional":true,"sources":["all"],"destinations":["all"],"ports":[],"port_ranges":[]}]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.policy_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("policy create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSZoneCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.zones.create","request":{"name":"office","domain":"office.internal","enabled":true},"before":[],"intended_after":{"name":"office","domain":"office.internal","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_zone_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns zone create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSZoneDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.zones.delete","request":{"id":"zone-1"},"before":{"id":"zone-1","domain":"office.internal","distribution_groups":["g1"]},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_zone_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns zone delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSZoneUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.zones.update","request":{"id":"zone-1","domain":"office.internal","enabled":true},"before":{"id":"zone-1","domain":"office.internal","enabled":false},"intended_after":{"id":"zone-1","domain":"office.internal","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_zone_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns zone update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSZoneUpdateRejectsDomainChange(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.zones.update","request":{"id":"zone-1","domain":"corp.internal","enabled":true},"before":{"id":"zone-1","domain":"office.internal","enabled":false},"intended_after":{"id":"zone-1","domain":"corp.internal","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "DNS zone domain cannot be changed") {
		t.Fatalf("expected immutable domain error, got %v", err)
	}
}

func TestStageCreateDNSRecordCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.records.create","request":{"zone_id":"zone-1","name":"db","type":"A","content":"10.0.0.5","ttl":60},"before":[],"intended_after":{"zone_id":"zone-1","name":"db","type":"A","content":"10.0.0.5","ttl":60}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_record_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns record create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSRecordUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.records.update","request":{"zone_id":"zone-1","id":"record-1","content":"10.0.0.6"},"before":{"id":"record-1","name":"db","type":"A","content":"10.0.0.5","ttl":60},"intended_after":{"id":"record-1","name":"db","type":"A","content":"10.0.0.6","ttl":60}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_record_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns record update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSRecordDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.records.delete","request":{"zone_id":"zone-1","id":"record-1"},"before":{"id":"record-1","name":"db","type":"A","content":"10.0.0.5","ttl":60},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_record_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns record delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNameserverGroupCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.nameservers.create","request":{"name":"office","domains":["office.internal"],"enabled":true,"nameservers":[{"ip":"10.0.0.53","ns_type":"udp","port":53}]},"before":[],"intended_after":{"name":"office","domains":["office.internal"],"enabled":true,"nameservers":[{"ip":"10.0.0.53","ns_type":"udp","port":53}]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_nameserver_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("nameserver create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNameserverGroupUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.nameservers.update","request":{"id":"ns-1","description":"new"},"before":{"id":"ns-1","description":"old","enabled":true},"intended_after":{"id":"ns-1","description":"new","enabled":true}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_nameserver_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("nameserver update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNameserverGroupDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.nameservers.delete","request":{"id":"ns-1"},"before":{"id":"ns-1","domains":["office.internal"],"enabled":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_nameserver_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("nameserver delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateDNSSettingsUpdateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"dns.settings.update","request":{"disabled_management_groups":["g1","g2"]},"before":{"disabled_management_groups":["g1"]},"intended_after":{"disabled_management_groups":["g1","g2"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.dns_settings_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("dns settings update acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateGroupDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"groups.delete","request":{"id":"g1"},"before":{"id":"g1","name":"group","peers_count":2,"resources_count":1},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.group_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("group delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateGroupCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"groups.create","request":{"name":"engineering"},"before":[],"intended_after":{"name":"engineering"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.group_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("group create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateRouteDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"routes.delete","request":{"id":"r1"},"before":{"id":"r1","description":"route","enabled":true,"network":"10.0.0.0/24"},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.route_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("route delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateRouteCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"routes.create","request":{"description":"private subnet","enabled":true,"network":"10.0.0.0/24","groups":["g1"]},"before":[],"intended_after":{"description":"private subnet","enabled":true,"network":"10.0.0.0/24","groups":["g1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.route_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("route create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.delete","request":{"id":"n1"},"before":{"id":"n1","name":"office","policies":["p1"],"resources":["r1"],"routers":["rt1"]},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.create","request":{"name":"office","description":"primary"},"before":[],"intended_after":{"name":"office","description":"primary"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreatePeerDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"peers.delete","request":{"id":"p1"},"before":{"id":"p1","name":"peer","connected":true,"approval_required":false},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.peer_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("peer delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkResourceDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.resources.delete","request":{"network_id":"n1","id":"r1"},"before":{"id":"r1","name":"db","address":"10.0.0.0/24","enabled":true},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_resource_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network resource delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkResourceChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.resources.update","request":{"network_id":"n1","id":"r1","address":"10.0.1.0/24"},"before":{"id":"r1","name":"db","address":"10.0.0.0/24","enabled":true,"groups":["g1"]},"intended_after":{"id":"r1","name":"db","address":"10.0.1.0/24","enabled":true,"groups":["g1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_resource_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network resource impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkResourceCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.resources.create","request":{"network_id":"n1","name":"db","address":"10.0.0.0/24","enabled":true,"groups":["g1"]},"before":[],"intended_after":{"name":"db","address":"10.0.0.0/24","enabled":true,"groups":["g1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_resource_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network resource create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkRouterCreateRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.routers.create","request":{"network_id":"n1","enabled":true,"masquerade":true,"metric":10,"peer":"p1"},"before":[],"intended_after":{"enabled":true,"masquerade":true,"metric":10,"peer":"p1"}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_router_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network router create acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkRouterDeleteRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.routers.delete","request":{"network_id":"n1","id":"rt1"},"before":{"id":"rt1","enabled":true,"masquerade":true,"metric":10,"peer":"p1"},"intended_after":{}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_router_delete"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network router delete acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateNetworkRouterChangeRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"networks.routers.update","request":{"network_id":"n1","id":"rt1","enabled":false},"before":{"id":"rt1","enabled":true,"masquerade":true,"metric":10,"peer":"p1","peer_groups":["g1"]},"intended_after":{"id":"rt1","enabled":false,"masquerade":true,"metric":10,"peer":"p1","peer_groups":["g1"]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.network_router_change"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("network router impact acknowledgement finding missing: %s", stdout.String())
	}
}

func TestStageCreateInviteMutationsRequireAcknowledgement(t *testing.T) {
	cases := []struct {
		name, operation, request, before, after, finding string
	}{
		{"create", "users.invites.create", `{"email":"a@example.com","name":"New","role":"user","auto_groups":[]}`, `[]`, `{"id":"invite-1","email":"a@example.com","name":"New","role":"user","auto_groups":[],"expired":false}`, "impact.invite_create"},
		{"delete", "users.invites.delete", `{"invite_id":"invite-1"}`, `{"id":"invite-1","email":"a@example.com"}`, `{}`, "impact.invite_delete"},
		{"regenerate", "users.invites.regenerate", `{"invite_id":"invite-1","expires_in":3600}`, `{"id":"invite-1","email":"a@example.com"}`, `{"id":"invite-1","email":"a@example.com","expires_at":"later"}`, "impact.invite_regenerate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			temp := t.TempDir()
			configPath := filepath.Join(temp, "config.toml")
			statePath := filepath.Join(temp, "ledger.db")
			if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
			var stdout, stderr bytes.Buffer
			root := newRoot(state, &stdout, &stderr, version.Current())
			root.SetArgs([]string{"stage", "create", "--from-json"})
			root.SetIn(strings.NewReader(fmt.Sprintf(`{"operation":%q,"request":%s,"before":%s,"intended_after":%s}`, tc.operation, tc.request, tc.before, tc.after)))
			if err := root.ExecuteContext(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), `"code":"`+tc.finding+`"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
				t.Fatalf("invite acknowledgement finding missing: %s", stdout.String())
			}
		})
	}
}

func TestStageCreateMSPTenantRequiresAcknowledgement(t *testing.T) {
	temp := t.TempDir()
	configPath := filepath.Join(temp, "config.toml")
	statePath := filepath.Join(temp, "ledger.db")
	if err := os.WriteFile(configPath, []byte("[profiles.default]\nurl = \"https://netbird.example.test\"\nserver_identity = \"https://netbird.example.test\"\naccount_id = \"account-1\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &commandState{json: true, configPath: configPath, profileName: "default", statePath: statePath}
	var stdout, stderr bytes.Buffer
	root := newRoot(state, &stdout, &stderr, version.Current())
	root.SetArgs([]string{"stage", "create", "--from-json"})
	root.SetIn(strings.NewReader(`{"operation":"msp.tenants.create","request":{"name":"Acme","domain":"acme.test","groups":[]},"before":[],"intended_after":{"id":"tenant-1","name":"Acme","domain":"acme.test","groups":[]}}`))
	if err := root.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), `"code":"impact.msp_tenant_create"`) || !strings.Contains(stdout.String(), `"severity":"blocking"`) {
		t.Fatalf("MSP tenant acknowledgement finding missing: %s", stdout.String())
	}
}
