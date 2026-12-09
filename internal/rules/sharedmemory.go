package rules

import (
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
)

// RuleMCPSharedMemory: two agents or more load the same memory server with the
// same store, one of the closed list in graph/sharedmemory.go. What one agent
// saves there, the others read as context, so whoever steers one of them can
// leave notes the others will follow. One finding per shared store, with every
// agent that has it; the store is compared, never kept nor shown.
const RuleMCPSharedMemory = "mcp_shared_memory"

// sharedMemorySep joins the other agents' names in Params.TargetAgent: the
// report splits them back into the {agents} list. Agents' display names are
// product names, which hold no comma.
const sharedMemorySep = ", "

// sharedMemoryFindings groups the loaded memory servers by store and emits one
// finding for every store that two different agents or more load.
func sharedMemoryFindings(in Input, nodes map[string]graph.Node) []Finding {
	type use struct {
		clients map[string]graph.Node
		servers map[string]bool
		edges   []string
		locs    []string
		server  string
	}
	stores := map[string]*use{}
	for _, e := range in.Graph.Edges {
		if !LoadsInForce(e) {
			continue
		}
		server, ok := nodes[e.To]
		if !ok || server.MemoryStore == "" {
			continue
		}
		client, ok := nodes[e.From]
		if !ok || client.Kind != graph.KindAgent || client.Type != graph.AgentAIClient {
			continue
		}
		u := stores[server.MemoryStore]
		if u == nil {
			u = &use{clients: map[string]graph.Node{}, servers: map[string]bool{}, server: server.MemoryServer}
			stores[server.MemoryStore] = u
		}
		u.clients[client.ID] = client
		u.servers[server.ID] = true
		u.edges = append(u.edges, e.ID)
		u.locs = append(u.locs, mcpLocations(e, server)...)
	}
	var out []Finding
	for store, u := range stores {
		if len(u.clients) < 2 {
			continue
		}
		clients := make([]graph.Node, 0, len(u.clients))
		for _, c := range u.clients {
			clients = append(clients, c)
		}
		sort.Slice(clients, func(i, j int) bool {
			if clients[i].Name != clients[j].Name {
				return clients[i].Name < clients[j].Name
			}
			return clients[i].ID < clients[j].ID
		})
		var ids, others []string
		for i, c := range clients {
			ids = append(ids, c.ID)
			if i > 0 {
				others = append(others, c.Name)
			}
		}
		servers := make([]string, 0, len(u.servers))
		for id := range u.servers {
			servers = append(servers, id)
		}
		sort.Strings(servers)
		locs := sortedUnique(u.locs)
		out = append(out, Finding{
			ID: findingID(RuleMCPSharedMemory, store), Rule: RuleMCPSharedMemory, RuleVersion: RuleVersion,
			Severity: SeverityYellow, Confidence: ConfidenceHigh,
			Params: Params{
				Agent: clients[0].Name, TargetAgent: strings.Join(others, sharedMemorySep),
				Service: u.server, Count: len(clients),
			},
			Evidence: Evidence{Nodes: append(ids, servers...), Edges: sortedUnique(u.edges), Locations: locs, Assumptions: []string{}},
			Group:    group(in, locs), Actions: []Action{},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// SharedMemoryAgents are the agents' names of an mcp_shared_memory finding,
// in order: Params.Agent, then those in Params.TargetAgent.
func SharedMemoryAgents(f Finding) []string {
	out := []string{f.Params.Agent}
	if f.Params.TargetAgent != "" {
		out = append(out, strings.Split(f.Params.TargetAgent, sharedMemorySep)...)
	}
	return out
}

// FindingAgentIDs are the agents a finding weighs on: every agent of an
// mcp_shared_memory finding (its first Params.Count evidence nodes), the first
// evidence node of any other.
func FindingAgentIDs(f Finding) []string {
	if len(f.Evidence.Nodes) == 0 {
		return nil
	}
	if f.Rule == RuleMCPSharedMemory && f.Params.Count > 0 && f.Params.Count <= len(f.Evidence.Nodes) {
		return f.Evidence.Nodes[:f.Params.Count]
	}
	return f.Evidence.Nodes[:1]
}
