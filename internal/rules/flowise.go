package rules

import "github.com/qtorb/rosmarops/internal/graph"

// RuleFlowiseKeyWithData: Flowise's folder holds its database and, beside
// it, the file with the key that encrypts the credentials stored in that
// database. Any program that can read the folder can open every one of
// them. Like n8n_key_with_data, the first evidence node is the folder
// resource, not an agent, so the finding weighs 0 and sits outside every
// agent's score; it still raises the run's status to at least yellow. The
// agents that can read the key get their own cred_readable or
// cred_read_and_send findings on the key, a credential known by its path
// (graph.AddFlowise).
const RuleFlowiseKeyWithData = "flowise_key_with_data"

// AssumeFlowiseFactorySetting: the program does not read Flowise's .env,
// where the person can change how Flowise listens and who may sign up, so
// it assumes the factory setting. The program checks no port and no
// connection. Not a premise: the finding stands without it.
const AssumeFlowiseFactorySetting = "flowise_factory_setting"

// flowiseKeyFinding is the finding for one Flowise folder with the key
// beside the database. {path} is the folder, read from the finding's
// location; neither file is opened.
func flowiseKeyFinding(in Input, n graph.Node) Finding {
	members := []string{}
	if n.Path != "" {
		members = []string{n.Path}
	}
	return Finding{
		ID:          findingID(RuleFlowiseKeyWithData, n.ID),
		Rule:        RuleFlowiseKeyWithData,
		RuleVersion: RuleVersion,
		Severity:    SeverityYellow,
		Confidence:  ConfidenceHigh,
		Params:      Params{Count: 1},
		Evidence: Evidence{
			Nodes: []string{n.ID}, Edges: []string{}, Locations: members,
			Assumptions: []string{AssumeFlowiseFactorySetting},
		},
		Group:   Group{Count: 1, Members: []MemberGroup{}},
		Actions: []Action{},
	}
}
