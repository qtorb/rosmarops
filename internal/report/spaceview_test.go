package report_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/results"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// buildSpaceViewScenario builds a v2 report from the shared graph fixture
// (one service_role key read by Claude Code, one DATABASE_URL in a template)
// with its OS set, so a space view validates against the schema.
func buildSpaceViewScenario(t *testing.T) (report.V2, report.SpaceView) {
	t.Helper()
	g := v2Graph(t)
	v1 := report.Build("t", nil, nil, 0, 0, 0, 0, nil)
	v := buildV2(t, &g, v1)
	v.OS = "windows"
	sv, err := report.BuildSpaceView(v, &g, "/h", "0.6.0-dev")
	if err != nil {
		t.Fatalf("BuildSpaceView: %v", err)
	}
	return v, sv
}

// TestBuildSpaceView_VisibleChars (CTO-11 C3): a deceptive character in a
// path read from disk — a bidi override U+202E and a zero-width space U+200B —
// reaches the space view only as the visible literal ⟨U+XXXX⟩, never raw, in
// the finding's file and in its paste block.
func TestBuildSpaceView_VisibleChars(t *testing.T) {
	// The secret value is the fixture service_role JWT; the path carries the
	// deceptive characters. It sits under /src/a so it is in scope.
	path := "/src/a/da\u200bsh\u202eboard/.env.local"
	g := v2GraphWith(t, []platform.CredentialEntry{
		{Path: path, Line: 4, Key: "SUPABASE_SERVICE_ROLE_KEY", Value: secrets.NewSecretValue(serviceRoleJWT)},
	}, nil)
	v1 := report.Build("t", nil, nil, 0, 0, 0, 0, nil)
	v := buildV2(t, &g, v1)
	v.OS = "windows"
	sv, err := report.BuildSpaceView(v, &g, "/h", "0.6.0")
	if err != nil {
		t.Fatal(err)
	}
	js, err := report.RenderSpaceViewJSON(sv)
	if err != nil {
		t.Fatalf("space view does not validate: %v", err)
	}
	s := string(js)
	if strings.Contains(s, "\u202e") || strings.Contains(s, "\u200b") {
		t.Error("a raw deceptive character reached the space view")
	}
	if !strings.Contains(s, "⟨U+202E⟩") || !strings.Contains(s, "⟨U+200B⟩") {
		t.Errorf("the deceptive characters are not shown as ⟨U+XXXX⟩:\n%s", s)
	}
	// Not vacuous: a finding with the file was produced, and it carries the
	// visible form.
	found := false
	for _, f := range sv.Findings {
		if f.File != nil && strings.Contains(*f.File, "⟨U+202E⟩") {
			found = true
		}
	}
	if !found {
		t.Error("no finding file carries the visible bidi override — test would be vacuous")
	}
}

// TestBuildSpaceView_FixedChange: when a finding is fixed this run,
// changes[] carries a "fixed" element with the parameterless catalog text in
// en and es, and the view validates against space-view.v1. With the previous
// report its finding_id is the fixed finding's, the one the previous package
// carried; without a readable previous report it is null.
func TestBuildSpaceView_FixedChange(t *testing.T) {
	salt := []byte("0123456789abcdef0123456789abcdef")
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	var previous []rules.Finding
	run := func(g graph.Graph, at time.Time, mem memory.File) report.V2 {
		v, _ := report.BuildV2(report.V2Input{
			PreviousFindings: previous,
			Graph:            &g, GraphSHA256: strings.Repeat("0", 64), Base: base,
			RepoRoots: []string{"/src/a", "/src/b"}, ReposCompleted: []string{"/src/a", "/src/b"},
			Families: [][]string{{"/src/a"}, {"/src/b"}},
			V1:       report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: at,
			Memory: mem, Salt: salt, PriorRuns: mem.Runs > 0,
		})
		return v
	}
	// Run 1 has the service_role credential (a finding); run 2 has no
	// credential and both repositories finished, so the finding is resolved.
	v1 := run(v2Graph(t), time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC), memory.File{})
	if len(v1.Findings) == 0 {
		t.Fatal("run 1 has no finding — test would be vacuous")
	}
	g2 := v2GraphWith(t, nil, []string{"/src/a/CLAUDE.md"})
	v2 := run(g2, time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC), v1.NextMemory())
	if len(v2.Memory.Resolved) == 0 {
		t.Fatal("no finding was resolved — test would be vacuous")
	}
	// BV-273: from a memory that cannot tell (v3), the same finding is only no
	// longer observed, and the space never says it was fixed.
	old := run(g2, time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC), asV3(v1.NextMemory()))
	if len(old.Memory.NoLongerObserved) == 0 || len(old.Memory.Resolved) != 0 {
		t.Fatalf("v3 memory: %+v", old.Memory)
	}
	old.OS = "windows"
	if osv, err := report.BuildSpaceView(old, &g2, "/h", "0.6.0"); err != nil {
		t.Fatal(err)
	} else {
		for _, ch := range osv.Changes {
			if ch.Kind == "fixed" {
				t.Errorf("a no-longer-observed finding is said to be fixed: %+v", ch)
			}
		}
	}
	v2.OS = "windows"
	sv, err := report.BuildSpaceView(v2, &g2, "/h", "0.6.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := report.RenderSpaceViewJSON(sv); err != nil {
		t.Fatalf("space view does not validate: %v", err)
	}
	var fixed *report.SVChange
	for i := range sv.Changes {
		if sv.Changes[i].Kind == "fixed" {
			fixed = &sv.Changes[i]
		}
	}
	if fixed == nil {
		t.Fatal("no fixed change in the space view")
	}
	if fixed.FindingID != nil {
		t.Errorf("fixed change finding_id = %v, want null", *fixed.FindingID)
	}
	if fixed.Text["en"] != "One issue was fixed since the last check." {
		t.Errorf("en text = %q", fixed.Text["en"])
	}
	if fixed.Text["es"] != "Se arregló un problema desde la revisión anterior." {
		t.Errorf("es text = %q", fixed.Text["es"])
	}

	// With the previous report: the id the previous package carried.
	v1.OS = "windows"
	sv1, err := report.BuildSpaceView(v1, nil, "/h", "0.6.0")
	if err != nil {
		t.Fatal(err)
	}
	before := map[string]bool{}
	for _, f := range sv1.Findings {
		before[f.ID] = true
	}
	previous = append(append([]rules.Finding{}, v1.Findings...), v1.Dismissed...)
	withPrev := run(g2, time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC), v1.NextMemory())
	withPrev.OS = "windows"
	svp, err := report.BuildSpaceView(withPrev, &g2, "/h", "0.6.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := report.RenderSpaceViewJSON(svp); err != nil {
		t.Fatalf("space view does not validate: %v", err)
	}
	now := map[string]bool{}
	for _, f := range svp.Findings {
		now[f.ID] = true
	}
	n := 0
	for _, ch := range svp.Changes {
		if ch.Kind != "fixed" {
			continue
		}
		n++
		if ch.FindingID == nil || !before[*ch.FindingID] || now[*ch.FindingID] {
			t.Errorf("fixed change finding_id = %v, want a finding of the previous package that is gone", ch.FindingID)
		}
		if ch.Text["en"] != fixed.Text["en"] || ch.Text["es"] != fixed.Text["es"] {
			t.Errorf("the text changed: %+v", ch.Text)
		}
	}
	if n != len(withPrev.Memory.Resolved) || n == 0 {
		t.Fatalf("%d fixed changes for %d resolved", n, len(withPrev.Memory.Resolved))
	}
	// Only the package says which finding was fixed: report.v2.json does not.
	js, err := report.RenderV2JSON(withPrev)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range svp.Changes {
		if ch.Kind == "fixed" && ch.FindingID != nil && strings.Contains(string(js), *ch.FindingID) {
			t.Errorf("report.v2.json carries the fixed finding's id %s", *ch.FindingID)
		}
	}
}

// TestBuildSpaceView_ValidatesAndTexts: the space view validates against
// space-view.v1, carries the run's identity, and every finding has its texts
// in en and es, taken from the catalog (BV-119, AP-17 §2).
func TestBuildSpaceView_ValidatesAndTexts(t *testing.T) {
	v, sv := buildSpaceViewScenario(t)

	if _, err := report.RenderSpaceViewJSON(sv); err != nil {
		t.Fatalf("space view does not validate: %v", err)
	}
	if sv.SchemaVersion != "space-view.v1" {
		t.Errorf("schema_version = %q", sv.SchemaVersion)
	}
	if sv.RosmaropsVersion != "0.6.0" { // the "-dev" build suffix is dropped
		t.Errorf("rosmarops_version = %q, want 0.6.0", sv.RosmaropsVersion)
	}
	if sv.OS != "windows" || sv.HostID == "" || sv.GeneratedAt != v.GeneratedAt {
		t.Errorf("identity: os=%q host=%q generated_at=%q", sv.OS, sv.HostID, sv.GeneratedAt)
	}
	if len(sv.Findings) == 0 {
		t.Fatal("no findings — test would be vacuous")
	}
	for _, f := range sv.Findings {
		for _, lang := range []string{"en", "es"} {
			tx, ok := f.Text[lang]
			if !ok {
				t.Errorf("finding %s has no %s text", f.ID, lang)
				continue
			}
			if tx.Title == "" || tx.WhatItMeans == "" {
				t.Errorf("finding %s (%s): empty title or what_it_means", f.ID, lang)
			}
			if strings.Contains(tx.Title, "{") || strings.Contains(tx.WhatItMeans, "{") {
				t.Errorf("finding %s (%s): a placeholder was left in the text", f.ID, lang)
			}
		}
	}
	// A credential of the graph becomes a key with a 64-hex fingerprint and a
	// label taken from the catalog, with no secret value anywhere.
	if len(sv.Keys) == 0 {
		t.Fatal("no keys — the graph has a credential, so this is a bug")
	}
	hex64 := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, k := range sv.Keys {
		if !hex64.MatchString(k.Fingerprint) {
			t.Errorf("key fingerprint %q is not 64 hex (and carries no hmac-sha256: prefix)", k.Fingerprint)
		}
		if k.Label["en"] == "" {
			t.Errorf("key %s has no English label", k.Fingerprint)
		}
	}
}

// TestBuildSpaceView_NoFindingText is the stopper check (BV-119 point 1): if a
// finding's title or what_it_means came back empty for any rule, the builder
// would be relying on a catalog text that does not exist. The scenario covers
// the credential rules; this guards that every emitted text is non-empty, so a
// missing key would fail here rather than silently ship blank text.
func TestBuildSpaceView_EveryTextPresent(t *testing.T) {
	_, sv := buildSpaceViewScenario(t)
	for _, f := range sv.Findings {
		en := f.Text["en"]
		if en.Title == "" || en.WhatItMeans == "" {
			t.Errorf("finding %s (%s) has no catalog text — stopper", f.ID, f.Rule)
		}
	}
}

// TestResultsPackage_RoundTrip seals the space view with a kit key, writes it
// to the reports directory, reads it back and opens it: the content is the
// same space view and validates against the schema. A wrong key fails.
func TestResultsPackage_RoundTrip(t *testing.T) {
	v, sv := buildSpaceViewScenario(t)
	g := v2Graph(t)
	want, err := report.RenderSpaceViewJSON(sv)
	if err != nil {
		t.Fatal(err)
	}
	kitKey := []byte("kitkitkitkitkitkitkitkitkitkit12") // 32 bytes
	dir := t.TempDir()
	path, err := report.WriteResultsPackage(v, &g, "/h", "0.6.0", kitKey, strings.Repeat("a", 32), strings.Repeat("b", 32), v2Now, dir)
	if err != nil {
		t.Fatalf("WriteResultsPackage: %v", err)
	}
	if filepath.Dir(path) != dir || !strings.HasSuffix(path, ".locked.json") {
		t.Errorf("package written to %s", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("package mode is %o, want 0600", info.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := results.Parse(raw)
	if err != nil {
		t.Fatalf("parse package: %v", err)
	}
	got, err := results.Open(kitKey, pkg)
	if err != nil {
		t.Fatalf("open package: %v", err)
	}
	if string(got) != string(want) {
		t.Error("the decrypted content is not the space view that was sealed")
	}
	wrong := []byte("WRONGWRONGWRONGWRONGWRONGWRONG12")
	if _, err := results.Open(wrong, pkg); err == nil {
		t.Error("a wrong kit key opened the package")
	}
}

// TestResultsPackage_NoGraph: with no graph there is no content to seal, so
// nothing is written (mirrors a run with a kit but no graph).
func TestResultsPackage_NoGraph(t *testing.T) {
	v, _ := buildSpaceViewScenario(t)
	path, err := report.WriteResultsPackage(v, nil, "/h", "0.6.0", []byte("kitkitkitkitkitkitkitkitkitkit12"), strings.Repeat("a", 32), strings.Repeat("b", 32), v2Now, t.TempDir())
	if err != nil {
		t.Fatalf("WriteResultsPackage(nil graph): %v", err)
	}
	if path != "" {
		t.Errorf("a package was written without a graph: %s", path)
	}
}

// The space package says how the program was installed: one of the three
// channels, as the command gave it. Any other value, "internal" included, is
// left out, and so is an empty one; the package is valid in every case.
func TestSpaceViewChannel(t *testing.T) {
	v, _ := buildSpaceViewScenario(t)
	g := v2Graph(t)
	for in, want := range map[string]string{
		"store": "store", "homebrew": "homebrew", "other": "other",
		"": "", "internal": "", "Store": "", "winget": "",
	} {
		v.InstallChannel = in
		sv, err := report.BuildSpaceView(v, &g, "/h", "0.6.0")
		if err != nil {
			t.Fatal(err)
		}
		if sv.Channel != want {
			t.Errorf("channel %q: the package has %q, want %q", in, sv.Channel, want)
		}
		raw, err := report.RenderSpaceViewJSON(sv)
		if err != nil {
			t.Fatalf("channel %q: the package is not valid: %v", in, err)
		}
		if has := strings.Contains(string(raw), `"channel"`); has != (want != "") {
			t.Errorf("channel %q: the field is written: %v", in, has)
		}
		if want != "" && !strings.Contains(string(raw), `"channel": "`+want+`"`) && !strings.Contains(string(raw), `"channel":"`+want+`"`) {
			t.Errorf("channel %q: not in the package as written", in)
		}
	}
	// A value outside the three is refused by the schema itself.
	v.InstallChannel = "store"
	sv, _ := report.BuildSpaceView(v, &g, "/h", "0.6.0")
	sv.Channel = "internal"
	if _, err := report.RenderSpaceViewJSON(sv); err == nil {
		t.Error("a package with the channel \"internal\" validates")
	}
}
