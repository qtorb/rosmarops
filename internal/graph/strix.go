package graph

import (
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Strix target scopes of its permission_mode capability: no approval before
// an action (as it comes), or approvals on (STRIX_ACTION_APPROVALS true).
const (
	StrixScopeApprovalsOff = "approvals_off"
	StrixScopeApprovalsOn  = "approvals_on"
	strixScopeWorkspace    = "workspace"
)

// FromStrix builds Strix's fragment from its knowledge base (strix.json): its
// ai_client; its cli-config.json as an agent_config; the capabilities of the
// factory (no approvals, writes in the folder it mounts, any network
// destination), with approvals asked when STRIX_ACTION_APPROVALS is true; and
// its credentials, identified by their path only (IdentifiedByPath): each
// credential key of the env block, platform-auth.json's api_token and
// subscription-auth.json. No value is read, not even for a fingerprint. A
// cli-config.json that is not valid JSON is a failed source and no
// capability is built. It is a pure function.
func FromStrix(scan platform.StrixScan, salt []byte, discoveredAt time.Time) Fragment {
	b := newFragmentBuilder()
	if !scan.Present {
		return b.fragment()
	}
	seen := discoveredAt.UTC().Format(time.RFC3339)
	client := clientID(knowledge.StrixProduct, scan.ConfigDir)
	b.node(Node{
		ID: client, Kind: KindAgent, Type: AgentAIClient, Name: clientDisplayName(knowledge.StrixProduct),
		Platform: knowledge.StrixProduct, ConfigPath: scan.ConfigDir, DiscoveredAt: seen,
	})

	cred := func(location, typ, service, mode, owner string) {
		fp := PathFingerprint(salt, location)
		b.node(Node{
			ID: "cred_" + keyHash(fp), Kind: KindCredential, Type: typ, Service: service,
			Locations: []string{location}, DiscoveredAt: seen,
			IdentifiedBy: IdentifiedByPath, PathFingerprint: fp, FileOwner: ownerOr(owner), FileMode: mode,
		})
	}
	if a := scan.PlatformAuth; a.Set {
		cred(a.Path+"#/api_token", CredentialAPIKey, ServiceUnknown, a.Mode, a.Owner)
	}
	if a := scan.SubscriptionAuth; a.Set {
		// The OAuth tokens of a ChatGPT subscription (config/codex.py:59-60).
		cred(a.Path, CredentialOAuthToken, "openai", a.Mode, a.Owner)
	}

	c := scan.Config
	switch c.Status {
	case platform.MCPSourceRead:
		b.read[canonicalPath(c.Path)] = c.Path
		b.node(Node{ID: configResourceID(c.Path), Kind: KindResource, Type: ResourceAgentConfig, Path: c.Path, Configures: client, DiscoveredAt: seen})
		for _, k := range c.Keys {
			typ := CredentialAPIKey
			if k == "STRIX_MODEL_CONNECTIONS" {
				// A map with one key per model: one credential.
				typ = CredentialGenericSecret
			}
			cred(c.Path+"#/env/"+k, typ, ServiceUnknown, c.Mode, c.Owner)
		}
	case platform.MCPSourceFailed:
		b.failed = append(b.failed, SourceFailed{Path: c.Path, Reason: c.Reason})
		return b.fragment()
	}

	add := func(typ, approval, scope, entry, rule string) {
		basis, src := BasisProductDefault, "kb:"+knowledge.StrixProduct+"/"+entry+"@"+knowledge.StrixVersion
		if rule != "" {
			basis, src = BasisConfigured, "strix:"+rule
		}
		id := "cap_" + keyHash(KindCapability, basis, client, typ, scope, approval)
		b.node(Node{
			ID: id, Kind: KindCapability, Type: typ, Basis: basis, InForce: true,
			Approval: approval, TargetScope: scope, AppliesIn: platform.MCPScopeUser, Rule: rule, Source: src,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
	}
	// Reading the folder it mounts follows its permission mode: it asks
	// before reading only when STRIX_ACTION_APPROVALS is true.
	switch c.Approvals {
	case platform.OptTrue:
		add(CapPermissionMode, ApprovalAsk, StrixScopeApprovalsOn, "", "env.STRIX_ACTION_APPROVALS: true")
		add(CapReadFiles, ApprovalAsk, strixScopeWorkspace, "", "env.STRIX_ACTION_APPROVALS: true")
	case platform.OptFalse:
		add(CapPermissionMode, ApprovalAllow, StrixScopeApprovalsOff, "", "env.STRIX_ACTION_APPROVALS: false")
		add(CapReadFiles, ApprovalAllow, strixScopeWorkspace, "", "env.STRIX_ACTION_APPROVALS: false")
	default:
		add(CapPermissionMode, ApprovalAllow, StrixScopeApprovalsOff, "approvals_off", "")
		add(CapReadFiles, ApprovalAllow, strixScopeWorkspace, "read_workspace", "")
	}
	add(CapWriteFiles, ApprovalAllow, strixScopeWorkspace, "write_workspace", "")
	add(CapNetwork, ApprovalAllow, "any_destination", "network_any", "")
	return b.fragment()
}

// strixInference is what Strix writes: the folder it mounts with write
// access (chosen on each run, so the repositories the review found stand
// for it), but for .git, which it keeps out of the mount; and what it reads:
// the credentials in that same folder.
type strixInference struct {
	client   Node
	roots    []string
	readCap  *Node
	writeCap *Node
}

func (p prepared) strixInference(client Node, repoRoots []string) strixInference {
	in := strixInference{client: client, roots: append([]string{}, repoRoots...)}
	for i := range p.caps[client.ID] {
		c := p.caps[client.ID][i]
		if !c.InForce || c.Approval != ApprovalAllow {
			continue
		}
		switch {
		case c.Type == CapWriteFiles && in.writeCap == nil:
			in.writeCap = &p.caps[client.ID][i]
		case c.Type == CapReadFiles && in.readCap == nil:
			in.readCap = &p.caps[client.ID][i]
		}
	}
	return in
}

func (in strixInference) reaches(all []Node) []Edge {
	return mountReaches(in.client, in.readCap, all, in.inWorkspace)
}

// mountReaches are the reaches edges of an agent that reads, through capNode,
// the folder it mounts: every credential whose file is inside it.
func mountReaches(client Node, capNode *Node, all []Node, inside func(string) bool) []Edge {
	if capNode == nil {
		return nil
	}
	var out []Edge
	for _, cred := range all {
		if cred.Kind != KindCredential || !credFileInWorkspace(cred, inside) {
			continue
		}
		out = append(out, Edge{
			ID:          "edge_" + EdgeReaches + "_" + keyHash(EdgeReaches, client.ID, cred.ID, capNode.ID),
			Type:        EdgeReaches,
			From:        client.ID,
			To:          cred.ID,
			Via:         capNode.ID,
			Source:      capNode.Source,
			Certainty:   CertaintyInferred,
			DerivedFrom: []string{client.ID, capNode.ID, cred.ID},
			Assumptions: baseAssumptions(AssumeLaunchFlagsNotReadable),
		})
	}
	return out
}

func (in strixInference) writes(all []Node) []Edge {
	if in.writeCap == nil {
		return nil
	}
	var out []Edge
	for _, res := range all {
		if res.Kind != KindResource || !isAgentResource(res.Type) {
			continue
		}
		file, ok := resourceFile(res.Path)
		if !ok || !in.inWorkspace(file) {
			continue
		}
		e := Edge{
			ID:          "edge_" + EdgeWritesConfigOf + "_" + keyHash(EdgeWritesConfigOf, in.client.ID, res.ID, in.writeCap.ID),
			Type:        EdgeWritesConfigOf,
			From:        in.client.ID,
			To:          res.ID,
			Source:      in.writeCap.Source,
			Certainty:   CertaintyInferred,
			DerivedFrom: []string{in.client.ID, in.writeCap.ID, res.ID},
			Assumptions: baseAssumptions(AssumeLaunchFlagsNotReadable),
		}
		out = append(out, e)
	}
	return out
}

// inWorkspace reports a file inside a repository and outside its .git.
func (in strixInference) inWorkspace(file string) bool {
	for _, r := range in.roots {
		if file == "" || !within(r, file) {
			continue
		}
		if within(strings.TrimRight(r, `/\`)+string(pathSep(r))+".git", file) {
			return false
		}
		return true
	}
	return false
}

// FromShannon builds Shannon's fragment (KeygraphHQ/shannon at 3bee258): its
// ai_client, its config.toml as an agent_config and, identified by their
// path only, the credentials of the sections that hold one; and, from its
// knowledge base, that it reads the repository it mounts (read-only, so it
// writes no file there) and reaches any network destination. It is a pure
// function.
func FromShannon(scan platform.ShannonScan, salt []byte, discoveredAt time.Time) Fragment {
	b := newFragmentBuilder()
	if !scan.Present {
		return b.fragment()
	}
	seen := discoveredAt.UTC().Format(time.RFC3339)
	client := clientID(knowledge.ShannonProduct, scan.ConfigDir)
	b.node(Node{
		ID: client, Kind: KindAgent, Type: AgentAIClient, Name: clientDisplayName(knowledge.ShannonProduct),
		Platform: knowledge.ShannonProduct, ConfigPath: scan.ConfigDir, DiscoveredAt: seen,
	})
	c := scan.Config
	switch c.Status {
	case platform.MCPSourceRead:
		b.read[canonicalPath(c.Path)] = c.Path
		b.node(Node{ID: configResourceID(c.Path), Kind: KindResource, Type: ResourceAgentConfig, Path: c.Path, Configures: client, DiscoveredAt: seen})
	case platform.MCPSourceFailed:
		b.failed = append(b.failed, SourceFailed{Path: c.Path, Reason: c.Reason})
		return b.fragment()
	}
	for _, k := range c.Keys {
		typ, service := shannonCredential(k)
		location := c.Path + "#/" + strings.Replace(k, ".", "/", 1)
		fp := PathFingerprint(salt, location)
		b.node(Node{
			ID: "cred_" + keyHash(fp), Kind: KindCredential, Type: typ, Service: service,
			Locations: []string{location}, DiscoveredAt: seen,
			IdentifiedBy: IdentifiedByPath, PathFingerprint: fp, FileOwner: ownerOr(c.Owner), FileMode: c.Mode,
		})
	}
	for _, kc := range []struct{ typ, scope, entry string }{
		{CapReadFiles, strixScopeWorkspace, "read_workspace"},
		{CapNetwork, "any_destination", "network_any"},
	} {
		src := "kb:" + knowledge.ShannonProduct + "/" + kc.entry + "@" + knowledge.ShannonVersion
		id := "cap_" + keyHash(KindCapability, BasisProductDefault, client, kc.typ, kc.scope, ApprovalAllow)
		b.node(Node{
			ID: id, Kind: KindCapability, Type: kc.typ, Basis: BasisProductDefault, InForce: true,
			Approval: ApprovalAllow, TargetScope: kc.scope, AppliesIn: platform.MCPScopeUser, Source: src,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
	}
	return b.fragment()
}

// shannonInference is what Shannon reads: the credentials in the repository
// it mounts read-only (chosen on each run, so the repositories the review
// found stand for it).
type shannonInference struct {
	client  Node
	roots   []string
	readCap *Node
}

func (p prepared) shannonInference(client Node, repoRoots []string) shannonInference {
	in := shannonInference{client: client, roots: append([]string{}, repoRoots...)}
	for i := range p.caps[client.ID] {
		c := p.caps[client.ID][i]
		if c.InForce && c.Approval == ApprovalAllow && c.Type == CapReadFiles && in.readCap == nil {
			in.readCap = &p.caps[client.ID][i]
		}
	}
	return in
}

func (in shannonInference) reaches(all []Node) []Edge {
	return mountReaches(in.client, in.readCap, all, func(file string) bool {
		for _, r := range in.roots {
			if file != "" && within(r, file) {
				return true
			}
		}
		return false
	})
}

// shannonCredential is the type and service of a config.toml key.
func shannonCredential(key string) (typ, service string) {
	switch key {
	case "anthropic.api_key":
		return CredentialAPIKey, "anthropic"
	case "anthropic.oauth_token":
		return CredentialOAuthToken, "anthropic"
	case "openai.api_key":
		return CredentialAPIKey, "openai"
	case "bedrock.token":
		return CredentialAPIKey, "aws_bedrock"
	}
	return CredentialAPIKey, ServiceUnknown
}
