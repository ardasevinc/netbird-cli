package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/ardasevinc/netbird-cli/internal/config"
	"github.com/ardasevinc/netbird-cli/internal/exit"
	"github.com/ardasevinc/netbird-cli/internal/netbird"
	"github.com/ardasevinc/netbird-cli/internal/transport"
	"github.com/spf13/cobra"
)

func profileAddCommand(state *commandState, stdout io.Writer) *cobra.Command {
	var url, tokenRef, accountID, caFile string
	var readOnly bool
	command := &cobra.Command{
		Use:   "add <name>",
		Short: "add a profile after checking the token against the server",
		Long: `Add a profile to the config file.

nb contacts the server with the token, finds the account it belongs to, and
pins the server's address as the profile's server_identity. Plans made with
this profile can then only be applied to that server and account.

The token itself is not written anywhere. --token-ref says where to read it:
env:NAME for an environment variable, or file:/path for a file only you can
read (chmod 600).`,
		Example: `  export NETBIRD_TOKEN=nbp_...
  nb profile add default --url https://netbird.example.com --token-ref env:NETBIRD_TOKEN
  nb profile add prod --url https://netbird.example.com --token-ref file:$HOME/.config/nb/prod.token --read-only`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !validProfileName(name) {
				return fail(int(exit.InvalidInput), fmt.Errorf("profile name %q may only use letters, digits, '-' and '_'", name))
			}
			file, err := config.Load(state.configPath)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			if _, exists := file.Profiles[name]; exists {
				return fail(int(exit.SafetyConflict), fmt.Errorf("profile %q already exists in %s; pick another name or edit the file", name, state.configPath))
			}
			profile := config.Profile{URL: url, CredentialRef: tokenRef, CAFile: caFile, ReadOnly: readOnly}
			if tokenRef == "" {
				return fail(int(exit.InvalidInput), errors.New("--token-ref is required, for example env:NETBIRD_TOKEN or file:/path/to/token"))
			}
			if err := profile.Validate(); err != nil {
				return fail(int(exit.InvalidInput), err)
			}
			token, err := config.ResolveCredential(tokenRef)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			transportConfig, err := profileTransportConfig(state, profile, token)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			transportClient, err := transport.New(transportConfig)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			client := netbird.NewClient(transportClient)
			accounts, err := client.ListAccounts(cmd.Context())
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			switch {
			case accountID != "":
				found := false
				for _, account := range accounts {
					found = found || account.ID == accountID
				}
				if !found {
					return fail(int(exit.PreDispatch), fmt.Errorf("account %q is not visible to this token", accountID))
				}
			case len(accounts) == 1:
				accountID = accounts[0].ID
			case len(accounts) == 0:
				return fail(int(exit.PreDispatch), errors.New("the token sees no account on this server"))
			default:
				return fail(int(exit.InvalidInput), fmt.Errorf("the token sees %d accounts; choose one with --account-id (see nb accounts list)", len(accounts)))
			}
			profile.AccountID = accountID
			profile.ServerIdentity = client.ServerIdentity()
			if err := appendProfile(state.configPath, name, profile); err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			if state.json {
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/profile-result", "ok": true, "operation": "profile.add", "data": profileData(name, profile)})
			}
			_, err = fmt.Fprintf(stdout, "added profile %s to %s\nserver: %s\naccount: %s\n", name, state.configPath, profile.ServerIdentity, profile.AccountID)
			if err == nil && name != "default" {
				_, err = fmt.Fprintf(stdout, "use it with --profile %s or NB_PROFILE=%s\n", name, name)
			}
			return err
		},
	}
	command.Flags().StringVar(&url, "url", "", "server address, for example https://netbird.example.com")
	command.Flags().StringVar(&tokenRef, "token-ref", "", "where to read the API token: env:NAME or file:/path")
	command.Flags().StringVar(&accountID, "account-id", "", "account to use when the token sees more than one")
	command.Flags().StringVar(&caFile, "ca-file", "", "extra CA certificate (PEM) for a private server certificate")
	command.Flags().BoolVar(&readOnly, "read-only", false, "allow reads and plans, refuse apply")
	return command
}

func validProfileName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		digit := r >= '0' && r <= '9'
		if !letter && !digit && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func profileData(name string, profile config.Profile) map[string]any {
	return map[string]any{"name": name, "url": profile.URL, "account_id": profile.AccountID, "credential_ref": profile.CredentialRef, "ca_file": profile.CAFile, "server_identity": profile.ServerIdentity, "timeout": profile.Timeout, "read_only": profile.ReadOnly}
}

// appendProfile adds one [profiles.<name>] table to the end of the config
// file, so existing content and comments stay as they are.
func appendProfile(path, name string, profile config.Profile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	block := fmt.Sprintf("\n[profiles.%s]\nurl = %s\nserver_identity = %s\naccount_id = %s\ncredential_ref = %s\n",
		name, strconv.Quote(profile.URL), strconv.Quote(profile.ServerIdentity), strconv.Quote(profile.AccountID), strconv.Quote(profile.CredentialRef))
	if profile.CAFile != "" {
		block += "ca_file = " + strconv.Quote(profile.CAFile) + "\n"
	}
	if profile.ReadOnly {
		block += "read_only = true\n"
	}
	handle, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 -- the operator selects the config path.
	if err != nil {
		return fmt.Errorf("open config %s: %w", path, err)
	}
	if _, err := handle.WriteString(block); err != nil {
		_ = handle.Close()
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if err := handle.Close(); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if _, err := config.Load(path); err != nil {
		return fmt.Errorf("config %s no longer parses after adding the profile: %w", path, err)
	}
	return nil
}
