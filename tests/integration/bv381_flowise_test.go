package integration_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// TestFlowiseEndToEnd drives a Flowise folder with its key beside its
// database through the real assembly and report of the full test computer:
// one flowise_key_with_data finding on the folder, carrying the factory
// setting assumption; the key as a credential of class high that the agents
// able to read the folder reach (cred_readable or cred_read_and_send); the
// report and the space view validate; Markdown and HTML carry the signed
// texts. Without the database, or without the folder, none of it appears.
func TestFlowiseEndToEnd(t *testing.T) {
	folder := fmHome + `\.flowise`
	key := folder + `\encryption.key`

	run := func(t *testing.T, fw platform.FlowiseFolder) (report.V2, graph.Graph) {
		t.Helper()
		in, scans := fullMachineInput(true)
		in.Flowise = fw
		res, err := pipeline.Assemble(in)
		if err != nil {
			t.Fatalf("pipeline.Assemble: %v", err)
		}
		bases, err := knowledge.All()
		if err != nil {
			t.Fatal(err)
		}
		fres, err := pipeline.Assemble(pipeline.Factory(in))
		if err != nil {
			t.Fatal(err)
		}
		g := res.Graph
		v2, _ := report.BuildV2(report.V2Input{
			Graph: &g, GraphSHA256: graphSHA(res.Encoded), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
			RepoRoots: in.RepoRoots, GeneratedAt: fmNow, Salt: fmSalt,
			ClaudeSettings: &scans.Settings, Home: fmHome,
			Hermes: scans.Hermes, Codex: scans.Codex, Grok: scans.Grok, Cline: scans.Cline,
			FactoryGraph: &fres.Graph,
		})
		if _, err := report.RenderV2JSON(v2); err != nil {
			t.Fatalf("report.v2 fails schema validation: %v", err)
		}
		return v2, g
	}

	t.Run("key and database", func(t *testing.T) {
		v2, g := run(t, platform.FlowiseFolder{
			Present: true, Path: folder, KeyPath: key, KeyPresent: true, DBPresent: true, KeyOwner: graph.OwnerUnknown,
		})
		var keyFindings, credFindings, red int
		for _, f := range v2.Findings {
			switch {
			case f.Rule == rules.RuleFlowiseKeyWithData:
				keyFindings++
				if f.Severity != rules.SeverityYellow || f.Confidence != rules.ConfidenceHigh {
					t.Errorf("severity and confidence: %s %s", f.Severity, f.Confidence)
				}
				if len(f.Evidence.Locations) != 1 || f.Evidence.Locations[0] != folder {
					t.Errorf("locations: %v", f.Evidence.Locations)
				}
				if len(f.Evidence.Assumptions) != 1 || f.Evidence.Assumptions[0] != rules.AssumeFlowiseFactorySetting {
					t.Errorf("assumptions: %v", f.Evidence.Assumptions)
				}
			case (f.Rule == rules.RuleCredReadable || f.Rule == rules.RuleCredReadAndSend) && f.Params.Service == graph.ServiceFlowise:
				credFindings++
				if f.Severity == rules.SeverityRed {
					red++
				}
				if len(f.Evidence.Locations) != 1 || f.Evidence.Locations[0] != key {
					t.Errorf("%s: locations %v", f.ID, f.Evidence.Locations)
				}
			}
		}
		if keyFindings != 1 {
			t.Fatalf("flowise_key_with_data findings: %d", keyFindings)
		}
		if credFindings == 0 || red == 0 {
			t.Fatalf("the key as a credential of class high: %d findings, %d red", credFindings, red)
		}
		for _, n := range g.Nodes {
			if n.Kind == graph.KindCredential && n.Service == graph.ServiceFlowise &&
				(n.IdentifiedBy != graph.IdentifiedByPath || rules.ClassOf(n, "") != rules.ClassHigh) {
				t.Errorf("credential node: %+v", n)
			}
		}

		v2.OS = "windows"
		sv, err := report.BuildSpaceView(v2, &g, fmHome, "0.25.0-test")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := report.RenderSpaceViewJSON(sv); err != nil {
			t.Fatalf("space-view.v1 fails schema validation: %v", err)
		}

		cat, _ := catalog.Load("en")
		md := report.RenderV2Markdown(v2, cat, time.UTC)
		for _, want := range []string{
			"Flowise keeps the key to its credentials next to them",
			"holds Flowise's database and the key that encrypts its credentials.",
			"Move encryption.key out of",
			"Assumed: Flowise's factory setting, which listens on every network interface",
		} {
			if !strings.Contains(md, want) {
				t.Errorf("markdown lacks %q", want)
			}
		}

		dir := t.TempDir()
		if _, err := report.WriteHTMLPages(v2, "en", fmHome, nil, dir); err != nil {
			t.Fatalf("WriteHTMLPages: %v", err)
		}
		var all strings.Builder
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b, _ := os.ReadFile(path)
				all.Write(b)
			}
			return nil
		})
		page := all.String()
		for _, want := range []string{
			"Flowise keeps the key to its credentials next to them",
			"FLOWISE_SECRETKEY_OVERWRITE",
			"Assumed: Flowise&#39;s factory setting",
			"The key to your Flowise credentials",
		} {
			if !strings.Contains(page, want) {
				t.Errorf("html lacks %q", want)
			}
		}
	})

	for name, fw := range map[string]platform.FlowiseFolder{
		"database only": {Present: true, Path: folder, KeyPath: key, DBPresent: true},
		"no folder":     {Path: folder},
	} {
		t.Run(name, func(t *testing.T) {
			v2, g := run(t, fw)
			for _, f := range v2.Findings {
				if f.Rule == rules.RuleFlowiseKeyWithData || f.Params.Service == graph.ServiceFlowise {
					t.Errorf("unexpected finding %s %s", f.Rule, f.ID)
				}
			}
			for _, n := range g.Nodes {
				if n.Service == graph.ServiceFlowise || n.FlowiseKey {
					t.Errorf("unexpected node %s", n.ID)
				}
			}
		})
	}
}
