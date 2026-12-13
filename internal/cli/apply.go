package cli

import (
	"fmt"
	"io"

	"github.com/ardasevinc/netbird-cli/internal/config"
	"github.com/ardasevinc/netbird-cli/internal/exit"
	"github.com/ardasevinc/netbird-cli/internal/ledger"
	"github.com/ardasevinc/netbird-cli/internal/mutation"
	"github.com/ardasevinc/netbird-cli/internal/mutationengine"
	"github.com/ardasevinc/netbird-cli/internal/netbird"
	"github.com/ardasevinc/netbird-cli/internal/transport"
	"github.com/spf13/cobra"
)

func applyCommand(state *commandState, stdout io.Writer) *cobra.Command {
	var acknowledgements []string
	var ackAll bool
	command := &cobra.Command{
		Use:   "apply <stage-id>@<revision>",
		Short: "send one planned change to NetBird and confirm it",
		Long: `Apply one plan made with "nb stage create".

Before sending anything, nb reads the resource again. If it no longer matches
the state recorded in the plan, nothing is sent and apply exits 6; make a new
plan. After sending, nb reads the resource back and checks it against the
plan's intended_after.

Plans that can change access carry blocking findings. Acknowledge each one
with --ack <code>, or all of them with --ack-all-blocking, after reviewing
"nb stage show".

Exit codes:
  0  applied and confirmed, or already in the intended state
  3  not sent: config, token or read failure before the change
  4  sent and rejected by NetBird; nothing changed
  5  sent, but the result could not be confirmed; read the resource before retrying
  6  not sent: the live state changed since planning, or a safety check refused
  7  applied, but a one-time secret or the local receipt could not be delivered`,
		Example: `  nb stage show 3f2a...@1
  nb apply 3f2a...@1 --ack impact.policy_create`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			stageID, revision, err := parseRevision(args[0])
			if err != nil {
				return fail(int(exit.InvalidInput), err)
			}
			file, err := config.Load(state.configPath)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			profile, err := file.Profile(state.profileName)
			if err != nil {
				return fail(int(exit.InvalidInput), err)
			}
			if profile.ReadOnly {
				return fail(int(exit.SafetyConflict), fmt.Errorf("profile %q is read-only; apply is disabled", state.profileName))
			}
			if reason := profile.CanApply(); reason != "" {
				return fail(int(exit.SafetyConflict), fmt.Errorf("profile %q cannot apply plans: %s", state.profileName, reason))
			}
			token, err := config.ResolveCredential(profile.CredentialRef)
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
			store, err := ledger.Open(state.statePath)
			if err != nil {
				return fail(int(exit.PreDispatch), err)
			}
			defer store.Close()
			// Running apply again on a plan that already went through is a
			// no-op, not a conflict: report the earlier result.
			if last, err := store.LatestAttemptState(cmd.Context(), stageID, revision); err == nil && (last == string(mutation.ConfirmedSuccess) || last == string(mutation.AlreadySatisfied)) {
				reason := "this plan was already applied (" + last + "); nothing was sent"
				if state.json {
					return writeJSON(stdout, map[string]any{"schema": "nb/v1/apply-result", "ok": true, "operation": "apply", "data": map[string]any{"stage_id": stageID, "revision": revision, "state": mutation.AlreadySatisfied, "reason": reason}})
				}
				_, err = fmt.Fprintf(stdout, "applied %s@%d\nstate: %s\nreason: %s\n", stageID, revision, mutation.AlreadySatisfied, reason)
				return err
			}
			result, err := mutationengine.Apply(cmd.Context(), store, netbird.NewClient(transportClient), mutationengine.ApplyInput{
				StageID:          stageID,
				Revision:         revision,
				Profile:          state.profileName,
				ServerIdentity:   profile.ServerIdentity,
				AccountID:        profile.AccountID,
				Acknowledgements: acknowledgements,
				AckAllBlocking:   ackAll,
				SecretResolver:   config.ResolveCredential,
			})
			if err != nil {
				details := map[string]any{"stage_id": stageID, "revision": revision}
				if result.State != "" {
					details["state"] = result.State
					details["attempt_id"] = result.AttemptID
					details["dispatched"] = result.State != mutation.NotDispatched
				}
				if result.ResourceID != "" {
					details["resource_id"] = result.ResourceID
				}
				return failWithDetails(applyExit(result.State), err, details)
			}
			if state.json {
				data := map[string]any{"stage_id": result.StageID, "revision": result.Revision, "attempt_id": result.AttemptID, "state": result.State, "reason": result.Reason}
				if result.ResourceID != "" {
					data["resource_id"] = result.ResourceID
				}
				if result.OneTimeSecret != "" {
					data["one_time_secret"] = result.OneTimeSecret
				}
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/apply-result", "ok": true, "operation": "apply", "data": data})
			}
			_, err = fmt.Fprintf(stdout, "applied %s@%d\nstate: %s\nreason: %s\n", result.StageID, result.Revision, result.State, result.Reason)
			if err == nil && result.ResourceID != "" {
				_, err = fmt.Fprintf(stdout, "resource: %s\n", result.ResourceID)
			}
			if err == nil && result.OneTimeSecret != "" {
				_, err = fmt.Fprintf(stdout, "one_time_secret: %s\n(shown once; store it now)\n", result.OneTimeSecret)
			}
			return err
		},
	}
	command.Flags().StringArrayVar(&acknowledgements, "ack", nil, "acknowledge one blocking finding by code (repeatable)")
	command.Flags().BoolVar(&ackAll, "ack-all-blocking", false, "acknowledge every blocking finding on this plan")
	return command
}

func applyExit(state mutation.DispatchState) int {
	switch state {
	case mutation.NotDispatched:
		return int(exit.PreDispatch)
	case mutation.DefinitivelyRejected:
		return int(exit.Rejected)
	case mutation.Partial, mutation.Unknown:
		return int(exit.Uncertain)
	case mutation.EffectConfirmedReceiptFail:
		return int(exit.ReceiptDelivery)
	default:
		return int(exit.SafetyConflict)
	}
}
