package cli

import (
	"fmt"
	"io"
	"sort"

	"github.com/ardasevinc/netbird-cli/internal/config"
	"github.com/spf13/cobra"
)

func profileCommand(state *commandState, stdout io.Writer) *cobra.Command {
	command := &cobra.Command{
		Use:   "profile",
		Short: "add and inspect connection profiles",
		Long: `A profile names one NetBird server, the account on it, and where to read
the API token from. Profiles live in a TOML file (see --config).

Tokens are never stored in the profile itself. credential_ref points to an
environment variable (env:NAME) or a file readable only by you (file:/path).`,
	}
	command.AddCommand(profileAddCommand(state, stdout))
	command.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "list configured profile names",
		RunE: func(cmd *cobra.Command, _ []string) error {
			file, err := config.Load(state.configPath)
			if err != nil {
				return fail(3, err)
			}
			names := make([]string, 0, len(file.Profiles))
			for name := range file.Profiles {
				names = append(names, name)
			}
			sort.Strings(names)
			if state.json {
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/profile-list-result", "ok": true, "operation": "profile.list", "data": map[string]any{"config": state.configPath, "profiles": names}})
			}
			for _, name := range names {
				if _, err := fmt.Fprintln(stdout, name); err != nil {
					return err
				}
			}
			return nil
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "show [name]",
		Short: "show a profile without resolving its credential",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := state.profileName
			if len(args) == 1 {
				name = args[0]
			}
			file, err := config.Load(state.configPath)
			if err != nil {
				return fail(3, err)
			}
			profile, err := file.Profile(name)
			if err != nil {
				return fail(2, err)
			}
			data := profileData(name, profile)
			if state.json {
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/profile-result", "ok": true, "operation": "profile.show", "data": data})
			}
			_, err = fmt.Fprintf(stdout, "profile %s\nurl: %s\naccount_id: %s\ncredential_ref: %s\nca_file: %s\nserver_identity: %s\ntimeout: %s\nread_only: %t\n", name, profile.URL, profile.AccountID, profile.CredentialRef, profile.CAFile, profile.ServerIdentity, profile.Timeout, profile.ReadOnly)
			return err
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "validate [name]",
		Short: "check a profile without contacting the server",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := state.profileName
			if len(args) == 1 {
				name = args[0]
			}
			file, err := config.Load(state.configPath)
			if err != nil {
				return fail(3, err)
			}
			profile, err := file.Profile(name)
			if err != nil {
				return fail(2, err)
			}
			applyNote := profile.CanApply()
			if state.json {
				data := map[string]any{"name": name, "valid": true, "can_apply": applyNote == "" && !profile.ReadOnly}
				if applyNote != "" {
					data["note"] = applyNote
				}
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/profile-validate-result", "ok": true, "operation": "profile.validate", "data": data})
			}
			switch {
			case profile.ReadOnly:
				_, err = fmt.Fprintf(stdout, "profile %s is valid (read-only: reads and plans only)\n", name)
			case applyNote != "":
				_, err = fmt.Fprintf(stdout, "profile %s is valid for reads, but cannot apply plans: %s\n", name, applyNote)
			default:
				_, err = fmt.Fprintf(stdout, "profile %s is valid\n", name)
			}
			return err
		},
	})
	return command
}
