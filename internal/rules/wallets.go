package rules

import "github.com/qtorb/rosmarops/internal/graph"

// RuleWalletReachable: an agent can read a desktop wallet's folder without
// asking. The folder is a credential node of class high identified
// by its path (graph.AddWallets); the finding takes the place of
// cred_read_and_send and cred_readable for it, with the same colours: red
// when the agent can also send data out without a person approving, yellow
// when it can only read. The folder is never opened: the finding says that
// the wallet is within reach, not what is in it.
const RuleWalletReachable = "wallet_reachable"

// walletFinding is the finding for one agent and one wallet folder.
// Params.Service is the wallet's code ({wallet} in the texts).
func walletFinding(in Input, nodes map[string]graph.Node, a *agentView, cred graph.Node, edges []graph.Edge) Finding {
	rule, sev := RuleCredReadable, SeverityYellow
	if len(a.egress) > 0 {
		rule, sev = RuleCredReadAndSend, SeverityRed
	}
	// The ways in (and out, when red) are a credential finding's.
	f := credFinding(in, nodes, a, cred, "", ClassHigh, rule, sev, edges)
	f.ID = findingID(RuleWalletReachable, a.node.ID, cred.Identity())
	f.Rule = RuleWalletReachable
	return f
}
