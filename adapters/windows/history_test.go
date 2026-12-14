package windows_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// noOpenFS lists folders and gives file sizes, and fails the test when
// anything tries to open a file: a history is measured, never read.
type noOpenFS struct {
	t  *testing.T
	fs fstest.MapFS
}

func (n noOpenFS) Open(name string) (fs.File, error) {
	if info, err := fs.Stat(n.fs, name); err == nil && !info.IsDir() {
		n.t.Errorf("opened %s", name)
		return nil, errors.New("no file may be opened")
	}
	return n.fs.Open(name)
}

func (n noOpenFS) ReadDir(name string) ([]fs.DirEntry, error) { return n.fs.ReadDir(name) }

func TestHistoryWalkNeverOpensAFile(t *testing.T) {
	files, size := windows.HistoryWalk(noOpenFS{t: t, fs: fstest.MapFS{
		"2026/12/14/rollout-1.jsonl":     {Data: []byte("12345")},
		"2026/12/14/rollout-2.jsonl.zst": {Data: []byte("123")},
		"2026/12/14/notes.txt":           {Data: []byte("not a conversation")},
	}}, func(name string) bool {
		return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst")
	})
	if files != 2 || size != 8 {
		t.Errorf("files %d, size %d", files, size)
	}
}

func TestReadAlwaysOnHistory(t *testing.T) {
	home := t.TempDir()
	write := func(rel, data string) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".claude/projects/-home-me-app/a.jsonl", "{}")
	write(".claude/projects/-home-me-app/memory/MEMORY.md", "not a conversation")
	write(".codex/sessions/2026/12/14/rollout-1.jsonl.zst", "zz")
	write(".grok/sessions/home-me/s1/updates.jsonl", "{}")
	write(".local/share/opencode/opencode.db", "db")
	write(".hermes/state.db", "db")
	// An empty history folder is no history.
	if err := os.MkdirAll(filepath.Join(home, ".hermes", "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	env := agentdirs.Env(func(string) (string, bool) { return "", false })
	scan := windows.ReadAlwaysOn(agentdirs.LinuxLayout, home, filepath.Join(home, ".claude"), nil, env, platform.ClaudeSettingsScan{})
	got := map[string]int{}
	for _, h := range scan.History {
		got[h.Product] += h.Files
	}
	want := map[string]int{
		knowledge.ClaudeCodeProduct: 1, knowledge.CodexProduct: 1, knowledge.GrokBuildProduct: 1,
		knowledge.OpenCodeProduct: 1, knowledge.HermesProduct: 1,
	}
	for p, n := range want {
		if got[p] != n {
			t.Errorf("%s: %d files, want %d (%+v)", p, got[p], n, scan.History)
		}
	}
	if len(got) != len(want) {
		t.Errorf("histories %+v", scan.History)
	}
}
