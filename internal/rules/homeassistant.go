package rules

import (
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
)

// home_assistant_own_token: an agent holds a Home Assistant token. With it the
// agent can call Home Assistant's API directly, without the MCP server or any
// mediator, and Home Assistant records what it does as the person who made the
// token. The token never appears: the finding names its credential node (a
// fingerprint) or the name of the variable it comes from.
//
// The agent holds the token when:
//   - it loads, in force, Home Assistant's MCP server (the catalog match) and
//     that server receives a credential, or its config names the variable its
//     token comes from;
//   - it loads, in force, any MCP server that receives a JWT read next to a
//     Home Assistant address (a community server's HA_URL and HA_TOKEN);
//   - it receives, or can read without asking, a JWT read next to a Home
//     Assistant address: Claude Code settings' env, a .env file.

// RuleHomeAssistantOwnToken is the rule code.
const RuleHomeAssistantOwnToken = "home_assistant_own_token"

// haHolding is what one agent holds: the servers, the credentials, the
// variable names, and the edges and places that show it.
type haHolding struct {
	servers, creds, vars, edges, locations map[string]bool
}

func newHAHolding() *haHolding {
	return &haHolding{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
}

// homeAssistantFindings builds one red finding per agent that holds a Home
// Assistant token. reached are the (agent, credential) pairs the agent can
// read without asking; silenced are the credentials the person marked as test
// data.
func homeAssistantFindings(in Input, nodes map[string]graph.Node, reached map[[2]string][]graph.Edge, silenced map[string]bool) []Finding {
	g := in.Graph
	received := map[string][]graph.Edge{} // receiver → receives edges
	for _, e := range g.Edges {
		if e.Type == graph.EdgeReceives && !silenced[e.From] {
			received[e.To] = append(received[e.To], e)
		}
	}
	held := map[string]*haHolding{}
	hold := func(agent string) *haHolding {
		if held[agent] == nil {
			held[agent] = newHAHolding()
		}
		return held[agent]
	}
	isClient := func(id string) bool {
		n, ok := nodes[id]
		return ok && n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient
	}
	addCred := func(h *haHolding, e graph.Edge, cred string) {
		h.creds[cred] = true
		h.edges[e.ID] = true
		if e.Source != "" {
			h.locations[e.Source] = true
		}
	}

	for _, e := range g.Edges {
		if !LoadsInForce(e) || !isClient(e.From) {
			continue
		}
		srv, ok := nodes[e.To]
		if !ok {
			continue
		}
		official := srv.ExternalAction != nil && srv.ExternalAction.ID == graph.HomeAssistantCatalogID
		var creds []graph.Edge
		for _, r := range received[srv.ID] {
			if official || nodes[r.From].HomeAssistant {
				creds = append(creds, r)
			}
		}
		var vars []string
		if official {
			vars = srv.TokenVars
		}
		if len(creds) == 0 && len(vars) == 0 {
			continue
		}
		h := hold(e.From)
		h.servers[srv.ID] = true
		h.edges[e.ID] = true
		if loc := mcpLocations(e, srv); len(loc) > 0 {
			h.locations[loc[0]] = true
		}
		for _, r := range creds {
			addCred(h, r, r.From)
		}
		for _, v := range vars {
			h.vars[v] = true
		}
	}
	// A token the agent itself receives (Claude Code settings' env).
	for to, edges := range received {
		if !isClient(to) {
			continue
		}
		for _, r := range edges {
			if nodes[r.From].HomeAssistant {
				addCred(hold(to), r, r.From)
			}
		}
	}
	// A token the agent can read without asking (a .env file).
	for p, edges := range reached {
		if silenced[p[1]] || !nodes[p[1]].HomeAssistant || !isClient(p[0]) {
			continue
		}
		h := hold(p[0])
		for _, e := range edges {
			addCred(h, e, p[1])
		}
		for _, loc := range nodes[p[1]].Locations {
			h.locations[loc] = true
		}
	}

	agents := make([]string, 0, len(held))
	for a := range held {
		agents = append(agents, a)
	}
	sort.Strings(agents)
	out := make([]Finding, 0, len(agents))
	for _, a := range agents {
		out = append(out, homeAssistantFinding(in, nodes[a], held[a]))
	}
	return out
}

func homeAssistantFinding(in Input, agent graph.Node, h *haHolding) Finding {
	servers, creds, vars := sortedKeys(h.servers), sortedKeys(h.creds), sortedKeys(h.vars)
	evidence := append(append([]string{agent.ID}, servers...), creds...)
	variable := ""
	if len(vars) > 0 {
		variable = vars[0]
	}
	return Finding{
		ID:          findingID(RuleHomeAssistantOwnToken, agent.ID),
		Rule:        RuleHomeAssistantOwnToken,
		RuleVersion: RuleVersion,
		Severity:    SeverityRed,
		Confidence:  ConfidenceHigh,
		Params: Params{
			Agent:    agent.Name,
			Service:  "Home Assistant",
			Count:    1,
			Variable: variable,
		},
		Evidence: Evidence{
			Nodes:       evidence,
			Edges:       sortedKeys(h.edges),
			Locations:   sortedKeys(h.locations),
			Assumptions: []string{},
		},
		Group:   Group{Count: 1, Members: []MemberGroup{}},
		Actions: []Action{},
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
