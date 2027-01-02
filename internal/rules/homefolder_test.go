package rules_test

import (
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

const (
	hfDownloads = home + "/Downloads"
	hfDesktop   = home + "/Desktop"
	hfProject   = home + "/code/app"
)

// hfScans are the scans of the four agents whose trusted folders the rule
// reads; each test fills the one it needs.
type hfScans struct {
	claude platform.ClaudeSettingsScan
	gemini platform.GeminiScan
	grok   platform.GrokScan
	codex  platform.CodexScan
	apps   []platform.PersonalApp
}

// hfEvaluate builds the graph of the scans and runs the rules with the
// person's folders under home, and returns the home_folder_trusted findings.
func hfEvaluate(t *testing.T, s hfScans) []rules.Finding {
	t.Helper()
	cf, _ := graph.FromClaudeSettings(s.claude, now)
	f := graph.Merge(cf, graph.FromGeminiCLI(s.gemini, now))
	f = graph.Merge(f, graph.FromGrok(s.grok, platform.ClaudeSettingsScan{}, platform.CursorScan{}, now))
	f = graph.Merge(f, graph.FromCodex(s.codex, now))
	g := graph.Build(f, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(salt)}, now)
	g, err := graph.Infer(g, []string{hfProject}, home)
	if err != nil {
		t.Fatal(err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	claude := s.claude
	res := rules.Evaluate(rules.Input{
		Graph: g, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, RepoRoots: []string{hfProject}, Home: home, Now: now,
		ClaudeSettings: &claude, Gemini: s.gemini, Grok: s.grok, Codex: s.codex,
		KnownFolders: knownfolders.New("linux", home, hfDownloads, hfDesktop, nil), PersonalApps: s.apps,
	})
	var out []rules.Finding
	for _, fd := range res.Findings {
		if fd.Rule == rules.RuleHomeFolderTrusted {
			out = append(out, fd)
		}
	}
	return out
}

// hfFolders are the agent and folder code of each finding, sorted.
func hfFolders(fs []rules.Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Params.Agent+":"+f.Params.Scope)
	}
	sort.Strings(out)
	return out
}

func hfClaudeTrust(paths ...string) platform.ClaudeSettingsScan {
	s := platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{{
		Scope: platform.MCPScopeUser, ConfigPath: home + "/.claude/settings.json", ConfigDir: home + "/.claude", Status: platform.MCPSourceRead,
	}}}
	for _, p := range paths {
		s.Trust = append(s.Trust, platform.ProjectTrust{Path: p, Accepted: true})
	}
	return s
}

// hfClaudeDirs is Claude Code with additionalDirectories in the settings of
// a trusted project.
func hfClaudeDirs(dirs ...string) platform.ClaudeSettingsScan {
	s := hfClaudeTrust(hfProject)
	s.Files = append(s.Files, platform.ClaudeSettingsFile{
		Scope: platform.MCPScopeProject, ScopePath: hfProject, ConfigPath: hfProject + "/.claude/settings.json",
		ConfigDir: home + "/.claude", Status: platform.MCPSourceRead,
		Permissions: platform.ClaudePermissions{AdditionalDirectories: dirs},
	})
	return s
}

func hfGemini(entries map[string]string) platform.GeminiScan {
	return platform.GeminiScan{
		ConfigDir: home + "/.gemini", Present: true, FolderTrustEnabled: true,
		TrustedFolders: entries, TrustedFoldersStatus: platform.MCPSourceRead,
	}
}

func hfGrok(trusted ...string) platform.GrokScan {
	return platform.GrokScan{ConfigDir: home + "/.grok", Exists: true, Trusted: trusted}
}

func hfCodex(projects map[string]string) platform.CodexScan {
	return platform.CodexScan{ConfigDir: home + "/.codex", Exists: true, Layers: []platform.CodexLayer{{
		Kind: platform.CodexLayerUser, Path: home + "/.codex/config.toml", Status: platform.MCPSourceRead, Projects: projects,
	}}}
}

// Each agent, with the home folder, Downloads and Desktop on its list,
// gets one finding per folder; a project folder inside home does not.
func TestHomeFolderTrustedPerAgent(t *testing.T) {
	all := []string{home, hfDownloads, hfDesktop, hfProject}
	cases := []struct {
		name  string
		scans hfScans
		agent string
	}{
		{"Claude Code, ~/.claude.json", hfScans{claude: hfClaudeTrust(all...)}, "Claude Code"},
		{"Gemini CLI, TRUST_FOLDER", hfScans{gemini: hfGemini(map[string]string{
			home: "TRUST_FOLDER", hfDownloads: "TRUST_FOLDER", hfDesktop: "TRUST_FOLDER", hfProject: "TRUST_FOLDER",
		})}, "Gemini CLI"},
		{"Grok Build", hfScans{grok: hfGrok(all...)}, "Grok Build CLI"},
		{"Codex", hfScans{codex: hfCodex(map[string]string{
			home: "trusted", hfDownloads: "trusted", hfDesktop: "trusted", hfProject: "trusted",
		})}, "Codex"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fs := hfEvaluate(t, c.scans)
			want := []string{c.agent + ":desktop", c.agent + ":downloads", c.agent + ":home"}
			if got := hfFolders(fs); !reflect.DeepEqual(got, want) {
				t.Fatalf("findings %v, want %v", got, want)
			}
			for _, f := range fs {
				if f.Severity != rules.SeverityYellow || len(f.Evidence.Locations) == 0 {
					t.Errorf("%s: severity %s, locations %v", f.Params.Scope, f.Severity, f.Evidence.Locations)
				}
			}
		})
	}
}

// One folder at a time, for each agent: home alone, Downloads alone and
// Desktop alone each fire on their own.
func TestHomeFolderTrustedOneFolder(t *testing.T) {
	for _, folder := range []struct{ path, code string }{{home, "home"}, {hfDownloads, "downloads"}, {hfDesktop, "desktop"}} {
		for _, c := range []struct {
			agent string
			scans hfScans
		}{
			{"Claude Code", hfScans{claude: hfClaudeTrust(folder.path)}},
			{"Gemini CLI", hfScans{gemini: hfGemini(map[string]string{folder.path: "TRUST_FOLDER"})}},
			{"Grok Build CLI", hfScans{grok: hfGrok(folder.path)}},
			{"Codex", hfScans{codex: hfCodex(map[string]string{folder.path: "trusted"})}},
		} {
			got := hfFolders(hfEvaluate(t, c.scans))
			if want := []string{c.agent + ":" + folder.code}; !reflect.DeepEqual(got, want) {
				t.Errorf("%s with %s: %v, want %v", c.agent, folder.code, got, want)
			}
		}
	}
}

// A project folder under home, a folder inside Downloads, an untrusted
// entry, a Codex project not trusted and an entry not accepted do not fire.
func TestHomeFolderTrustedNotFiring(t *testing.T) {
	notAccepted := hfClaudeTrust()
	notAccepted.Trust = []platform.ProjectTrust{{Path: home, Accepted: false}}
	cases := map[string]hfScans{
		"Claude Code, a project":            {claude: hfClaudeTrust(hfProject, hfDownloads+"/repo")},
		"Claude Code, not accepted":         {claude: notAccepted},
		"Gemini CLI, a project":             {gemini: hfGemini(map[string]string{hfProject: "TRUST_FOLDER"})},
		"Gemini CLI, DO_NOT_TRUST":          {gemini: hfGemini(map[string]string{home: "DO_NOT_TRUST"})},
		"Grok Build, a project":             {grok: hfGrok(hfProject)},
		"Codex, untrusted":                  {codex: hfCodex(map[string]string{home: "untrusted"})},
		"Codex, a project":                  {codex: hfCodex(map[string]string{hfProject: "trusted"})},
		"Claude Code, a relative directory": {claude: hfClaudeDirs("../docs")},
	}
	for name, s := range cases {
		if got := hfFolders(hfEvaluate(t, s)); len(got) != 0 {
			t.Errorf("%s: %v, want none", name, got)
		}
	}
}

// Folder trust switched off in Gemini CLI or Grok Build trusts everything:
// a different situation, which this rule does not report.
func TestHomeFolderTrustedTrustOff(t *testing.T) {
	g := hfGemini(map[string]string{home: "TRUST_FOLDER"})
	g.FolderTrustEnabled = false
	k := hfGrok(home)
	k.FolderTrustOff = true
	if got := hfFolders(hfEvaluate(t, hfScans{gemini: g, grok: k})); len(got) != 0 {
		t.Errorf("trust off: %v, want none", got)
	}
}

// Claude Code's additionalDirectories in force: "~/", "~/Downloads" and an
// absolute path fire; a bare "~" does not.
//
// A bare "~" is not resolved to the home folder: Claude Code's documentation
// does not say how it reads it, so it stays as before (taken as a folder
// named "~" inside the project). Changing that is a decision of its own, and
// this test makes it visible.
func TestHomeFolderTrustedAdditionalDirectories(t *testing.T) {
	cases := []struct {
		dir  string
		want []string
	}{
		{"~/", []string{"Claude Code:home"}},
		{"~/Downloads", []string{"Claude Code:downloads"}},
		{"~/Desktop/", []string{"Claude Code:desktop"}},
		{home, []string{"Claude Code:home"}},
		{hfDownloads, []string{"Claude Code:downloads"}},
		{"~", []string{}},
		{"~/code", []string{}},
	}
	for _, c := range cases {
		if got := hfFolders(hfEvaluate(t, hfScans{claude: hfClaudeDirs(c.dir)})); !reflect.DeepEqual(got, c.want) {
			t.Errorf("additionalDirectories %q: %v, want %v", c.dir, got, c.want)
		}
	}
}

// additionalDirectories in a project that is not trusted are not in force,
// so they do not fire.
func TestHomeFolderTrustedAdditionalDirectoriesUntrusted(t *testing.T) {
	s := hfClaudeDirs(hfDownloads)
	s.Trust = nil
	if got := hfFolders(hfEvaluate(t, hfScans{claude: s})); len(got) != 0 {
		t.Errorf("untrusted project: %v, want none", got)
	}
}

// Gemini CLI's TRUST_PARENT trusts the entry's parent: an entry for a
// project directly under home trusts home.
func TestHomeFolderTrustedGeminiParent(t *testing.T) {
	got := hfFolders(hfEvaluate(t, hfScans{gemini: hfGemini(map[string]string{home + "/code": "TRUST_PARENT"})}))
	if want := []string{"Gemini CLI:home"}; !reflect.DeepEqual(got, want) {
		t.Errorf("TRUST_PARENT on ~/code: %v, want %v", got, want)
	}
	// TRUST_PARENT on home itself trusts /home, not the home folder.
	if got := hfFolders(hfEvaluate(t, hfScans{gemini: hfGemini(map[string]string{home: "TRUST_PARENT"})})); len(got) != 0 {
		t.Errorf("TRUST_PARENT on home: %v, want none", got)
	}
	// A longer DO_NOT_TRUST entry for Downloads decides it over a
	// TRUST_FOLDER for home.
	got = hfFolders(hfEvaluate(t, hfScans{gemini: hfGemini(map[string]string{home: "TRUST_FOLDER", hfDownloads: "DO_NOT_TRUST"})}))
	if want := []string{"Gemini CLI:home"}; !reflect.DeepEqual(got, want) {
		t.Errorf("home trusted, Downloads not: %v, want %v", got, want)
	}
}

// The finding's evidence names the agents' list files only: never a file
// inside the trusted folders.
func TestHomeFolderTrustedLocations(t *testing.T) {
	fs := hfEvaluate(t, hfScans{
		claude: hfClaudeTrust(home),
		gemini: hfGemini(map[string]string{hfDownloads: "TRUST_FOLDER"}),
		grok:   hfGrok(hfDesktop),
		codex:  hfCodex(map[string]string{home: "trusted"}),
	})
	want := map[string]string{
		"Claude Code": filepath.Join(home, ".claude.json"), "Gemini CLI": filepath.Join(home, ".gemini", "trustedFolders.json"),
		"Grok Build CLI": filepath.Join(home, ".grok", "trusted_folders.toml"), "Codex": home + "/.codex/config.toml",
	}
	if len(fs) != 4 {
		t.Fatalf("%d findings, want 4: %v", len(fs), hfFolders(fs))
	}
	for _, f := range fs {
		if !reflect.DeepEqual(f.Evidence.Locations, []string{want[f.Params.Agent]}) {
			t.Errorf("%s: locations %v, want %s", f.Params.Agent, f.Evidence.Locations, want[f.Params.Agent])
		}
		for _, l := range f.Evidence.Locations {
			for _, dir := range []string{hfDownloads + "/", hfDesktop + "/"} {
				if strings.HasPrefix(filepath.ToSlash(l), dir) {
					t.Errorf("%s: a location inside %s: %s", f.Params.Agent, dir, l)
				}
			}
		}
	}
}

// The finding is shown, not counted: an agent whose only finding it is
// keeps the score it has without it.
func TestHomeFolderTrustedWeighsNothing(t *testing.T) {
	fs := hfEvaluate(t, hfScans{grok: hfGrok(home)})
	if len(fs) != 1 {
		t.Fatalf("findings %v", hfFolders(fs))
	}
	agent := index.Agent{ID: fs[0].Evidence.Nodes[0], Name: "Grok Build CLI", Product: knowledge.GrokBuildProduct}
	compute := func(fs []rules.Finding) index.AgentIndex {
		idx := index.Compute(index.Input{
			GraphBuilt: true, Agents: []index.Agent{agent},
			Inference: map[string]bool{knowledge.GrokBuildProduct: true}, Findings: fs,
		})
		if len(idx.Agents) != 1 {
			t.Fatalf("agents %+v", idx.Agents)
		}
		return idx.Agents[0]
	}
	a, none := compute(fs), compute(nil)
	if a.Value == nil || none.Value == nil || *a.Value != *none.Value || a.Band != none.Band || a.Yellow != 1 {
		t.Errorf("home folder finding only: %v %s, yellow %d; want %v %s (as without it), yellow 1", deref(a.Value), a.Band, a.Yellow, deref(none.Value), none.Band)
	}
	if g := index.GroupOf(rules.RuleHomeFolderTrusted); g != index.GroupAgentConfig {
		t.Errorf("group %q", g)
	}
}

// The personal-data apps whose folder is inside the trusted folder are on
// its finding, each once, in the list's order; an app outside it, or the
// folder itself, is not. A finding on a folder with none has none.
func TestHomeFolderTrustedApps(t *testing.T) {
	apps := []platform.PersonalApp{
		{App: "signal", Path: home + "/AppData/Roaming/Signal"},
		{App: "telegram_desktop", Path: home + "/AppData/Roaming/Telegram Desktop/tdata"},
		{App: "telegram_desktop", Path: home + "/AppData/Roaming/Telegram Desktop UWP/tdata"},
		// Documents moved off the home folder.
		{App: "outlook", Path: "/mnt/d/Documents/Outlook Files"},
		// Not inside: the folder itself.
		{App: "chrome", Path: home},
	}
	fs := hfEvaluate(t, hfScans{claude: hfClaudeTrust(home, hfDownloads), apps: apps})
	got := map[string][]string{}
	for _, f := range fs {
		got[f.Params.Scope] = f.Params.Apps
	}
	if want := []string{"signal", "telegram_desktop"}; !reflect.DeepEqual(got[knownfolders.Home], want) {
		t.Errorf("home: %v, want %v", got[knownfolders.Home], want)
	}
	if a, ok := got[knownfolders.Downloads]; !ok || len(a) != 0 {
		t.Errorf("downloads: %v (present %v), want none", a, ok)
	}
	// Without apps the finding is the same, with none.
	for _, f := range hfEvaluate(t, hfScans{claude: hfClaudeTrust(home)}) {
		if len(f.Params.Apps) != 0 {
			t.Errorf("%s: %v", f.ID, f.Params.Apps)
		}
	}
}
