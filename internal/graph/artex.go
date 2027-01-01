package graph

import (
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// ARTEX's target scopes. Its permission mode is always bypassPermissions;
// the second scope is that mode with the mark on tool output turned off
// (ARTEX_UNTRUSTED_BOUNDARY). Its commands run in a worker container of the
// task (sandbox) or, with ARTEX_SANDBOX off, outside one (no_sandbox).
// extra_folders are folders of the computer the operator opened to the
// tasks, which RosmarOps does not know.
const (
	ArtexScopeBypass            = "bypass_permissions"
	ArtexScopeBypassBoundaryOff = "bypass_permissions_untrusted_boundary_off"
	ArtexScopeSandbox           = "sandbox"
	ArtexScopeNoSandbox         = "no_sandbox"
	ArtexScopeApprovedScope     = "approved_scope"
	ArtexScopeExtraFolders      = "extra_folders"
	artexScopeClone             = "workspace"

	// ArtexChannelPlatform is the platform of its console and API as an
	// inbound_channel, when published beyond this computer.
	ArtexChannelPlatform = "api_server"
)

// The rules of ARTEX's configured capabilities: the variable and how ARTEX
// reads it, never an address or a folder.
const (
	artexRuleSandboxOff  = "ARTEX_SANDBOX: off"
	artexRuleBoundaryOff = "ARTEX_UNTRUSTED_BOUNDARY: off"
	artexRuleExtraBinds  = "ARTEX_WORKER_EXTRA_BINDS or ARTEX_WORKER_EXTRA_BIND_ROOTS: set"
)

// FromArtex builds one fragment per clone of ARTEX, from its knowledge base
// (artex.json) and what was read of the clone's .env:
//
//   - its ai_client, whose configuration folder is the clone, and the .env
//     as its agent_config;
//   - as it comes (sandbox required): it acts without asking
//     (bypassPermissions), runs its commands in a worker container that
//     sees nothing of the computer, and reaches the network only within the
//     scope the operator approved. It has no capability to read or write
//     the computer's files;
//   - with ARTEX_SANDBOX off: its commands run outside the sandbox, so it
//     reads and writes its own clone and reaches any destination, all
//     configured capabilities with the variable as their rule;
//   - with extra folders set for the tasks (sandbox required): a read_files
//     capability whose approval is unknown, because RosmarOps reads that
//     they are set and not which they are;
//   - with the console published beyond this computer: an inbound_channel
//     that wakes it. The address is not in the scan, so it is not here;
//   - the credential keys of the .env that have a value, identified by
//     their path only, except those the credential files collector already
//     made a credential of by their value (it reads every repository's
//     .env): the same key is one credential, not two.
//
// A .env that could not be read is a failed source and only the client is
// built. It is a pure function.
func FromArtex(scan platform.ArtexScan, credFiles platform.CredentialFileScan, salt []byte, discoveredAt time.Time) Fragment {
	b := newFragmentBuilder()
	seen := discoveredAt.UTC().Format(time.RFC3339)
	for _, clone := range scan.Clones {
		client := clientID(knowledge.ArtexProduct, clone.Root)
		b.node(Node{
			ID: client, Kind: KindAgent, Type: AgentAIClient, Name: clientDisplayName(knowledge.ArtexProduct),
			Platform: knowledge.ArtexProduct, ConfigPath: clone.Root, DiscoveredAt: seen,
		})
		env := clone.Env
		switch env.Status {
		case platform.MCPSourceRead:
			b.read[canonicalPath(env.Path)] = env.Path
			b.node(Node{ID: configResourceID(env.Path), Kind: KindResource, Type: ResourceAgentConfig, Path: env.Path, Configures: client, DiscoveredAt: seen})
			collected := collectedEnvKeys(credFiles, env.Path)
			for _, k := range env.Keys {
				if collected[k] {
					continue
				}
				typ, service := artexCredential(k)
				location := env.Path + "#/" + k
				fp := PathFingerprint(salt, location)
				b.node(Node{
					ID: "cred_" + keyHash(fp), Kind: KindCredential, Type: typ, Service: service,
					Locations: []string{location}, DiscoveredAt: seen,
					IdentifiedBy: IdentifiedByPath, PathFingerprint: fp, FileOwner: ownerOr(env.Owner), FileMode: env.Mode,
				})
			}
		case platform.MCPSourceFailed:
			b.failed = append(b.failed, SourceFailed{Path: env.Path, Reason: env.Reason})
			continue
		}

		add := func(typ, approval, scope, entry, rule string) {
			basis, src := BasisProductDefault, "kb:"+knowledge.ArtexProduct+"/"+entry+"@"+knowledge.ArtexVersion
			if rule != "" {
				basis, src = BasisConfigured, "artex:"+rule
			}
			id := "cap_" + keyHash(KindCapability, basis, client, typ, scope, approval)
			b.node(Node{
				ID: id, Kind: KindCapability, Type: typ, Basis: basis, InForce: true,
				Approval: approval, TargetScope: scope, AppliesIn: platform.MCPScopeUser, Rule: rule, Source: src,
			})
			b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
		}
		if env.BoundaryOff {
			add(CapPermissionMode, ApprovalAllow, ArtexScopeBypassBoundaryOff, "", artexRuleBoundaryOff)
		} else {
			add(CapPermissionMode, ApprovalAllow, ArtexScopeBypass, "bypass_permissions", "")
		}
		if env.Sandbox == platform.ArtexSandboxOff {
			add(CapExecuteShell, ApprovalAllow, ArtexScopeNoSandbox, "", artexRuleSandboxOff)
			add(CapReadFiles, ApprovalAllow, artexScopeClone, "", artexRuleSandboxOff)
			add(CapWriteFiles, ApprovalAllow, artexScopeClone, "", artexRuleSandboxOff)
			add(CapNetwork, ApprovalAllow, "any_destination", "", artexRuleSandboxOff)
		} else {
			// Required, and a value ARTEX refuses to start with: the factory
			// capabilities. The extra folders only reach the worker containers.
			add(CapExecuteShell, ApprovalAllow, ArtexScopeSandbox, "shell_sandbox", "")
			add(CapNetwork, ApprovalAllow, ArtexScopeApprovedScope, "network_approved_scope", "")
			if env.ExtraBinds {
				add(CapReadFiles, ApprovalUnknown, ArtexScopeExtraFolders, "", artexRuleExtraBinds)
			}
		}

		if env.Bind != "" && env.Bind != platform.ArtexBindLoopback {
			path := env.Path + "#/ARTEX_BIND_ADDR"
			res := Node{
				ID: "res_inbound_channel_" + keyHash(ResourceInboundChannel, client, ArtexChannelPlatform, canonicalPath(path)), Kind: KindResource, Type: ResourceInboundChannel,
				Path: path, DiscoveredAt: seen, Platform: ArtexChannelPlatform, Status: platform.ChannelEnabledInConfig,
				Origin: platform.ChannelOriginConfig, Approvers: platform.ApproversUnknown,
			}
			if b.node(res) {
				b.edge(Edge{ID: edgeID(EdgeWakes, res.ID, client), Type: EdgeWakes, From: res.ID, To: client, Source: path, Certainty: CertaintyObserved})
			}
		}
	}
	return b.fragment()
}

// collectedEnvKeys are the keys of the .env at path that the credential
// files collector makes a credential of, by the same test as
// credentialsFromRepos: a kind the source states, a payment key by its
// name, or a value a secret pattern matches.
func collectedEnvKeys(scan platform.CredentialFileScan, path string) map[string]bool {
	out := map[string]bool{}
	file := canonicalPath(path)
	patterns := secrets.BuiltinPatterns()
	for _, e := range scan.Entries {
		if canonicalPath(e.Path) != file {
			continue
		}
		ok := false
		switch {
		case e.Kind != "", PaymentKeyByName(e.Key) != "":
			ok = strings.TrimSpace(e.Value.Reveal()) != ""
		default:
			_, _, ok = secrets.ClassifyEnv(e.Key, e.Value, patterns)
		}
		if ok {
			out[e.Key] = true
		}
	}
	return out
}

// artexCredential is the type and service of a .env key.
func artexCredential(key string) (typ, service string) {
	switch key {
	case "ANTHROPIC_API_KEY":
		return CredentialAPIKey, "anthropic"
	case "OPENAI_API_KEY":
		return CredentialAPIKey, "openai"
	case "ARTEX_LLM_API_KEY":
		return CredentialAPIKey, ServiceUnknown
	}
	// The database password, the key that encrypts what ARTEX stores and
	// the token of its runner.
	return CredentialGenericSecret, ServiceUnknown
}

// artexInference is what ARTEX reaches and writes with its sandbox off: its
// commands run where its own clone is (the panel container mounts the
// clone's data, keys and skills), so the credentials in the clone are
// within its reach and it can write the other agents' files there. Its own
// .env is not counted as written: the panel container does not mount it.
// With the sandbox required it has neither capability, so nothing is
// inferred.
func (p prepared) artexInference(client Node, all []Node) (reaches, writes []Edge) {
	in := p.strixInference(client, []string{client.ConfigPath})
	for _, e := range in.writes(all) {
		if n, ok := p.nodes[e.To]; ok && n.Configures == client.ID {
			continue
		}
		writes = append(writes, e)
	}
	return in.reaches(all), writes
}
