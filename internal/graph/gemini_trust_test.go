package graph_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

// geminiTrust is a Gemini CLI scan with folder trust on and the entries of
// trustedFolders.json given.
func geminiTrust(entries map[string]string) platform.GeminiScan {
	return platform.GeminiScan{Present: true, ConfigDir: "/home/a/.gemini", FolderTrustEnabled: true, TrustedFolders: entries}
}

type trustCase struct {
	root string
	want bool
}

func checkTrust(t *testing.T, s platform.GeminiScan, cases []trustCase) {
	t.Helper()
	for _, c := range cases {
		if got := graph.GeminiTrusted(s, c.root); got != c.want {
			t.Errorf("%v: GeminiTrusted(%q) = %v, want %v", s.TrustedFolders, c.root, got, c.want)
		}
	}
}

// TRUST_FOLDER trusts the folder and every folder inside it, as Gemini
// CLI's isPathTrusted does; not its parent nor a sibling.
func TestGeminiTrustFolder(t *testing.T) {
	checkTrust(t, geminiTrust(map[string]string{"/home/a/code": "TRUST_FOLDER"}), []trustCase{
		{"/home/a/code", true},
		{"/home/a/code/app", true},
		{"/home/a/code/app/sub", true},
		{"/home/a", false},
		{"/home/a/codex", false},
	})
}

// TRUST_PARENT trusts the entry's parent folder and everything inside it:
// the entry's siblings too.
func TestGeminiTrustParent(t *testing.T) {
	checkTrust(t, geminiTrust(map[string]string{"/home/a/code/app": "TRUST_PARENT"}), []trustCase{
		{"/home/a/code/app", true},
		{"/home/a/code", true},
		{"/home/a/code/other", true},
		{"/home/a", false},
	})
	if got := graph.GeminiEffectiveFolder(`C:\app`, "TRUST_PARENT"); got != "c:/" {
		t.Errorf("TRUST_PARENT on a folder at the root of a drive: %q, want c:/", got)
	}
}

// DO_NOT_TRUST does not trust; when its entry is longer than a trusting one
// that also holds the folder, it decides, and the other way round.
func TestGeminiDoNotTrust(t *testing.T) {
	checkTrust(t, geminiTrust(map[string]string{"/home/a": "DO_NOT_TRUST"}), []trustCase{
		{"/home/a", false},
		{"/home/a/code", false},
	})
	checkTrust(t, geminiTrust(map[string]string{"/home/a": "TRUST_FOLDER", "/home/a/secret": "DO_NOT_TRUST"}), []trustCase{
		{"/home/a/code", true},
		{"/home/a/secret", false},
		{"/home/a/secret/x", false},
	})
	checkTrust(t, geminiTrust(map[string]string{"/home/a": "DO_NOT_TRUST", "/home/a/code": "TRUST_FOLDER"}), []trustCase{
		{"/home/a/code/app", true},
		{"/home/a/other", false},
	})
}

// With folder trust off every folder is trusted; with no entry, none is.
func TestGeminiTrustOffAndEmpty(t *testing.T) {
	s := geminiTrust(nil)
	checkTrust(t, s, []trustCase{{"/home/a/code", false}})
	s.FolderTrustEnabled = false
	checkTrust(t, s, []trustCase{{"/home/a/code", true}})
}
