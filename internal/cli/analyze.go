package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/ardasevinc/netbird-cli/internal/analysis"
	"github.com/spf13/cobra"
)

func analyzeCommand(state *commandState, stdout io.Writer) *cobra.Command {
	command := &cobra.Command{Use: "analyze", Short: "explain who can reach what"}
	command.AddCommand(&cobra.Command{
		Use:   "reachability <peer-id>",
		Short: "deprecated: show the legacy network-map and policy-evidence projection",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !state.json {
				_, _ = fmt.Fprintln(state.logWriter, "deprecated: use 'nb analyze access <peer-id>'; the legacy result does not prove directional initiation or packet reachability")
			}
			client, err := managementClient(state)
			if err != nil {
				return err
			}
			report, err := analysis.Reachability(cmd.Context(), client, args[0])
			if err != nil {
				return fail(3, err)
			}
			if state.json {
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/reachability-analysis-result", "ok": true, "operation": "analyze.reachability", "data": report})
			}
			if _, err := fmt.Fprintf(stdout, "source: %s\t%s\nnetwork-map peers (legacy reachable_peers): %d\n", report.SourcePeer.ID, report.SourcePeer.Name, report.Summary.ReachablePeerCount); err != nil {
				return err
			}
			for _, peer := range report.ReachablePeers {
				if _, err := fmt.Fprintf(stdout, "%s\t%s\t%s\tconnected=%t\n", peer.ID, peer.Name, peer.IP, peer.Connected); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(stdout, "legacy policy evidence: %d\nunattributed network-map peers (legacy unexplained): %d\n", report.Summary.PolicyEvidenceCount, report.Summary.UnexplainedReachablePeerCount); err != nil {
				return err
			}
			return nil
		},
	})
	command.AddCommand(&cobra.Command{
		Use:   "access <peer-id>",
		Short: "show which peers a peer can reach and be reached by, per policy",
		Long: `For one peer, list every peer in its NetBird network map and the policy
rules that allow traffic to it (outbound) and from it (inbound), with
protocol and ports.

This reads configuration only. It does not send traffic, so it shows what
policies allow, not whether packets get through.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := managementClient(state)
			if err != nil {
				return err
			}
			report, err := analysis.Access(cmd.Context(), client, args[0])
			if err != nil {
				return fail(3, err)
			}
			if state.json {
				return writeJSON(stdout, map[string]any{"schema": "nb/v1/access-analysis-result", "ok": true, "operation": "analyze.access", "data": report})
			}
			return writeAccessReport(stdout, report)
		},
	})
	return command
}

func writeAccessReport(w io.Writer, report analysis.AccessReport) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %d peers in its network map\n", report.SubjectPeer.Name, report.SubjectPeer.ID, report.Summary.NetworkMapPeerCount)
	for _, relation := range report.Relations {
		fmt.Fprintf(&b, "\n%s (%s)", relation.Peer.Name, relation.Peer.ID)
		if !relation.NetworkMapAdjacent {
			b.WriteString(" [allowed by policy but missing from the network map]")
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "  can reach:      %s\n", describeFlows(relation.OutboundFlows))
		fmt.Fprintf(&b, "  reachable from: %s\n", describeFlows(relation.InboundFlows))
	}
	if report.Summary.MapOnlyPeerCount > 0 {
		fmt.Fprintf(&b, "\n%d peers are in the network map without a policy nb could attribute: %s\n", report.Summary.MapOnlyPeerCount, strings.Join(report.MapOnlyPeerIDs, ", "))
	}
	b.WriteString("\nThis shows configured policy, not observed traffic.\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func describeFlows(flows []analysis.AccessFlow) string {
	if len(flows) == 0 {
		return "nothing"
	}
	parts := make([]string, 0, len(flows))
	for _, flow := range flows {
		ports := append([]string(nil), flow.Ports...)
		for _, r := range flow.PortRanges {
			ports = append(ports, fmt.Sprintf("%d-%d", r.Start, r.End))
		}
		what := flow.Protocol
		if len(ports) > 0 {
			what += "/" + strings.Join(ports, ",")
		}
		if flow.Action != "" && flow.Action != "accept" {
			what = flow.Action + " " + what
		}
		parts = append(parts, fmt.Sprintf("%s (policy %q)", what, flow.PolicyName))
	}
	return strings.Join(parts, "; ")
}
