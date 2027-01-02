package graph

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

var (
	artexTestSalt = []byte("0123456789abcdef0123456789abcdef")
	artexTestNow  = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
)

func artexTestScan(mod func(*platform.ArtexEnv)) platform.ArtexScan {
	env := platform.ArtexEnv{
		Path: "/src/artex/.env", Status: platform.MCPSourceRead, Mode: "0600", Owner: OwnerCurrentUser,
		Sandbox: platform.ArtexSandboxRequired, Bind: platform.ArtexBindLoopback,
	}
	if mod != nil {
		mod(&env)
	}
	return platform.ArtexScan{Clones: []platform.ArtexClone{{Root: "/src/artex", Env: env}}}
}

func artexCapList(f Fragment) []string {
	var out []string
	for _, n := range f.Nodes {
		if n.Kind == KindCapability {
			out = append(out, n.Type+" "+n.Approval+" "+n.TargetScope+" "+n.Basis)
		}
	}
	sort.Strings(out)
	return out
}

// The capabilities of each setting of the sandbox and of the extra folders.
// The extra folders only reach the worker containers, so with the sandbox
// off they add nothing.
func TestArtexCapabilities(t *testing.T) {
	for name, c := range map[string]struct {
		mod  func(*platform.ArtexEnv)
		want []string
	}{
		"as it comes": {nil, []string{
			"execute_shell allow sandbox product_default",
			"network allow approved_scope product_default",
			"permission_mode allow bypass_permissions product_default",
		}},
		"a value ARTEX does not start with": {func(e *platform.ArtexEnv) { e.Sandbox = platform.ArtexSandboxInvalid }, []string{
			"execute_shell allow sandbox product_default",
			"network allow approved_scope product_default",
			"permission_mode allow bypass_permissions product_default",
		}},
		"extra folders": {func(e *platform.ArtexEnv) { e.ExtraBinds = true }, []string{
			"execute_shell allow sandbox product_default",
			"network allow approved_scope product_default",
			"permission_mode allow bypass_permissions product_default",
			"read_files unknown extra_folders configured",
		}},
		"sandbox off, extra folders, boundary off": {func(e *platform.ArtexEnv) {
			e.Sandbox, e.ExtraBinds, e.BoundaryOff = platform.ArtexSandboxOff, true, true
		}, []string{
			"execute_shell allow no_sandbox configured",
			"network allow any_destination configured",
			"permission_mode allow bypass_permissions_untrusted_boundary_off configured",
			"read_files allow workspace configured",
			"write_files allow workspace configured",
		}},
	} {
		f := FromArtex(artexTestScan(c.mod), platform.CredentialFileScan{}, artexTestSalt, artexTestNow)
		if got := artexCapList(f); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
		for _, n := range f.Nodes {
			if n.Kind == KindCapability && (n.Basis == BasisConfigured) != (n.Rule != "") {
				t.Errorf("%s: %s has basis %s and rule %q", name, n.Type, n.Basis, n.Rule)
			}
		}
		if _, err := Encode(Build(f, Provenance{EngineVersion: "t", RulesVersion: RulesVersion, KnowledgeVersion: "k", HostID: HostID(artexTestSalt)}, artexTestNow)); err != nil {
			t.Errorf("%s: graph.v2: %v", name, err)
		}
	}
}

// A key with a value is one credential, identified by where it is. A key
// the credential files collector already made a credential of, by its
// value, is not made again; one it read and did not recognise is.
func TestArtexCredentialsOncePerKey(t *testing.T) {
	scan := artexTestScan(func(e *platform.ArtexEnv) {
		e.Keys = []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "ARTEX_LLM_API_KEY", "POSTGRES_PASSWORD"}
	})
	collected := platform.CredentialFileScan{Entries: []platform.CredentialEntry{
		{Path: "/src/artex/.env", Line: 1, Key: "ANTHROPIC_API_KEY", Value: secrets.NewSecretValue("sk-ant-api03-" + strings.Repeat("q7Rw2Lx9Tz4Kp", 7) + "ab-Hn5Vc8Mj3Ys6AA")},
		{Path: "/src/artex/.env", Line: 2, Key: "POSTGRES_PASSWORD", Value: secrets.NewSecretValue("not-a-known-shape")},
		// The same name in another repository's .env does not count.
		{Path: "/src/other/.env", Line: 1, Key: "OPENAI_API_KEY", Value: secrets.NewSecretValue("sk-proj-" + strings.Repeat("Zk3Pq9", 8))},
	}}
	f := FromArtex(scan, collected, artexTestSalt, artexTestNow)
	got := map[string]string{}
	for _, n := range f.Nodes {
		if n.Kind == KindCredential {
			if n.IdentifiedBy != IdentifiedByPath || n.Fingerprint != "" || n.PathFingerprint == "" || n.FileMode != "0600" {
				t.Errorf("not by path only: %+v", n)
			}
			got[n.Locations[0]] = n.Type + " " + n.Service
		}
	}
	want := map[string]string{
		"/src/artex/.env#/OPENAI_API_KEY":    "api_key openai",
		"/src/artex/.env#/ARTEX_LLM_API_KEY": "api_key unknown",
		"/src/artex/.env#/POSTGRES_PASSWORD": "generic_secret unknown",
	}
	if len(got) != len(want) {
		t.Fatalf("credentials %v, want %v", got, want)
	}
	for loc, w := range want {
		if got[loc] != w {
			t.Errorf("%s: %q, want %q", loc, got[loc], w)
		}
	}
}

// The console beyond this computer is an inbound channel that wakes the
// agent; on this computer it is not. Its path is the variable.
func TestArtexConsoleAsInboundChannel(t *testing.T) {
	for bind, want := range map[string]bool{platform.ArtexBindLoopback: false, platform.ArtexBindAll: true, platform.ArtexBindOther: true} {
		f := FromArtex(artexTestScan(func(e *platform.ArtexEnv) { e.Bind = bind }), platform.CredentialFileScan{}, artexTestSalt, artexTestNow)
		var ch []Node
		for _, n := range f.Nodes {
			if n.Type == ResourceInboundChannel {
				ch = append(ch, n)
			}
		}
		if (len(ch) == 1) != want {
			t.Fatalf("%s: channels %+v", bind, ch)
		}
		if !want {
			continue
		}
		if ch[0].Path != "/src/artex/.env#/ARTEX_BIND_ADDR" || ch[0].Platform != ArtexChannelPlatform || ch[0].Status != platform.ChannelEnabledInConfig || ch[0].Approvers != platform.ApproversUnknown {
			t.Errorf("%s: %+v", bind, ch[0])
		}
		wakes := 0
		for _, e := range f.Edges {
			if e.Type == EdgeWakes && e.From == ch[0].ID {
				wakes++
			}
		}
		if wakes != 1 {
			t.Errorf("%s: %d wakes edges", bind, wakes)
		}
	}
}

// With the sandbox off ARTEX reaches the credentials of its own clone and
// writes the other agents' files there, not its own .env, not the .git, and
// nothing of another repository or of the home folder. With the sandbox
// required nothing is inferred.
func TestArtexInference(t *testing.T) {
	build := func(sandbox string) (reaches, writes []string) {
		f := FromArtex(artexTestScan(func(e *platform.ArtexEnv) { e.Sandbox, e.Keys = sandbox, []string{"POSTGRES_PASSWORD"} }), platform.CredentialFileScan{}, artexTestSalt, artexTestNow)
		for _, p := range []string{"/src/artex/CLAUDE.md", "/src/artex/.git/hooks/pre-commit", "/src/app/AGENTS.md", "/home/ana/.claude/CLAUDE.md"} {
			f.Nodes = append(f.Nodes, Node{ID: "res_" + keyHash(p), Kind: KindResource, Type: ResourceAgentInstructions, Path: p, Configures: "agent_client_other"})
		}
		for _, loc := range []string{"/src/app/.env:1", "/home/ana/.aws/credentials:1"} {
			f.Nodes = append(f.Nodes, Node{ID: "cred_" + keyHash(loc), Kind: KindCredential, Type: CredentialAPIKey, Service: ServiceUnknown, Locations: []string{loc}, Fingerprint: Fingerprint(artexTestSalt, loc)})
		}
		g, err := Infer(Graph{Nodes: f.Nodes, Edges: f.Edges}, []string{"/src/app", "/src/artex"}, "/home/ana")
		if err != nil {
			t.Fatal(err)
		}
		byID := map[string]Node{}
		for _, n := range g.Nodes {
			byID[n.ID] = n
		}
		for _, e := range g.Edges {
			switch e.Type {
			case EdgeReaches:
				reaches = append(reaches, byID[e.To].Locations[0])
			case EdgeWritesConfigOf:
				writes = append(writes, byID[e.To].Path)
			}
		}
		return reaches, writes
	}
	if r, w := build(platform.ArtexSandboxRequired); len(r) != 0 || len(w) != 0 {
		t.Errorf("sandbox required: reaches %v, writes %v", r, w)
	}
	r, w := build(platform.ArtexSandboxOff)
	if len(r) != 1 || r[0] != "/src/artex/.env#/POSTGRES_PASSWORD" {
		t.Errorf("sandbox off: reaches %v", r)
	}
	if len(w) != 1 || w[0] != "/src/artex/CLAUDE.md" {
		t.Errorf("sandbox off: writes %v", w)
	}
}
