package windows

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Past conversations: where each agent keeps the conversations it loads back
// when a session is resumed. Only the agents whose path is in their maker's
// own code or documentation are listed; the others have no entry and the
// report says it cannot be known. A history is only named and measured from
// its metadata (directory listings and os.Lstat): no file in it is ever
// opened, because it holds everything the person and the agent said.
//
// Sources, read in December 2026:
//   - Claude Code: code.claude.com/docs/en/sessions, «Claude Code stores
//     transcripts as JSONL at ~/.claude/projects/<project>/<session-id>.jsonl».
//   - Codex: openai/codex rust-v0.174.0, codex-rs/rollout/src/recorder.rs
//     («~/.codex/sessions/YYYY/MM/DD»), rollout-*.jsonl, also .jsonl.zst.
//   - Grok Build CLI: xai-org/grok-build 2bdd1d6, user-guide/17-sessions.md,
//     <GROK_HOME>/sessions/<folder>/<session>/updates.jsonl.
//   - OpenCode: anomalyco/opencode v2.4.5, cli/src/database-path.ts,
//     <data>/opencode.db.
//   - Hermes Agent: NousResearch/hermes-agent 21d41ab,
//     persistence_assembly.py (<home>/state.db) and session_rescue.py
//     (<home>/sessions/<id>.jsonl).

// historyFile is one kind of file a history folder counts.
type historyFile func(name string) bool

func jsonlFiles(name string) bool {
	return strings.HasSuffix(name, ".jsonl") || strings.HasSuffix(name, ".jsonl.zst")
}

// readHistory adds the past conversations of the agents whose folders it
// can name: Claude Code under its configuration folder dir, Codex, Grok
// Build CLI, OpenCode and Hermes Agent (each of hermesDirs).
func readHistory(scan *platform.AlwaysOnScan, home, claudeDir string, env agentdirs.Env, hermesDirs []string) {
	addHistory(scan, knowledge.ClaudeCodeProduct, claudeDir, filepath.Join(claudeDir, "projects"), jsonlFiles)
	codex := agentdirs.CodexHome(home, env)
	addHistory(scan, knowledge.CodexProduct, codex, filepath.Join(codex, "sessions"), jsonlFiles)
	grok := agentdirs.GrokHome(home, env)
	addHistory(scan, knowledge.GrokBuildProduct, grok, filepath.Join(grok, "sessions"), jsonlFiles)
	addHistory(scan, knowledge.OpenCodeProduct, agentdirs.OpenCodeDir(home, env),
		filepath.Join(agentdirs.OpenCodeDataDir(home, env), "opencode.db"), nil)
	for _, dir := range hermesDirs {
		addHistory(scan, knowledge.HermesProduct, dir, filepath.Join(dir, "state.db"), nil)
		addHistory(scan, knowledge.HermesProduct, dir, filepath.Join(dir, "sessions"), jsonlFiles)
	}
}

// addHistory adds the history at path when it exists and holds at least one
// conversation file: a file, or the files under a folder that keep counts.
func addHistory(scan *platform.AlwaysOnScan, product, configDir, path string, keep historyFile) {
	files, size, ok := HistoryStat(path, keep)
	if !ok || files == 0 {
		return
	}
	scan.History = append(scan.History, platform.AgentMemory{
		Product: product, ConfigDir: configDir, Path: path, Files: files, Bytes: size,
	})
}

// HistoryStat is how many conversation files path holds and their total
// size, from their metadata only, like MemoryStat: a regular file counts as
// one; under a folder, the regular files keep accepts (all of them when keep
// is nil). A symbolic link is not followed. ok false when path does not
// exist or is neither a file nor a folder.
func HistoryStat(path string, keep historyFile) (files int, size int64, ok bool) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, 0, false
	}
	if info.Mode().IsRegular() {
		return 1, info.Size(), true
	}
	if !info.IsDir() {
		return 0, 0, false
	}
	files, size = HistoryWalk(os.DirFS(path), keep)
	return files, size, true
}

// HistoryWalk counts the regular files of fsys that keep accepts, and their
// sizes, with fs.ReadDir and DirEntry.Info only: no file is opened. It has
// the memory walk's depth and entry limits.
func HistoryWalk(fsys fs.FS, keep historyFile) (files int, size int64) {
	entries := 0
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		list, err := fs.ReadDir(fsys, dir)
		if err != nil {
			return
		}
		for _, e := range list {
			entries++
			if entries > memoryMaxEntries {
				return
			}
			switch {
			case e.Type().IsRegular():
				if keep != nil && !keep(e.Name()) {
					continue
				}
				if info, err := e.Info(); err == nil {
					files++
					size += info.Size()
				}
			case e.IsDir() && depth < memoryMaxDepth:
				walk(pathJoin(dir, e.Name()), depth+1)
			}
		}
	}
	walk(".", 0)
	return files, size
}
