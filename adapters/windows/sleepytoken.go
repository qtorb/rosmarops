package windows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/tomlsubset"
)

// sleepytoken at rest: its folder, and of its config.toml only the
// [agents.<name>] tables of its built-in agents, whether each is turned off
// and, when it writes its own command, how that command changes the
// factory one. Nothing else in the file is parsed: the lines of [sources],
// notify_url, [stops] and every other table are skipped as text, so the
// ideas it takes from GitHub issues, Notion, Linear or Jira, its
// notification address and the commands of its stops never reach
// RosmarOps. The tokens it uses come from the environment, which is not
// read. night.pid, queue.md, history.json, the night folders under
// ~/sleepytoken/ and the branches and worktrees it makes in repositories
// are never opened.

// SleepytokenHome is SLEEPYTOKEN_HOME when set to a folder, else
// <home>/.sleepytoken (src/util.rs:133-138 at db9c4fe).
func SleepytokenHome(home string, env agentdirs.Env) string {
	if env == nil {
		env = readscope.LookupEnv
	}
	if v, ok := env("SLEEPYTOKEN_HOME"); ok && strings.TrimSpace(v) != "" {
		if info, err := readscope.Stat(v); err == nil && info.IsDir() {
			return filepath.Clean(v)
		}
	}
	return filepath.Join(home, ".sleepytoken")
}

// ReadSleepytoken reads sleepytoken's folder; nil when there is none.
func ReadSleepytoken(home string, env agentdirs.Env) *platform.SleepytokenScan {
	dir := SleepytokenHome(home, env)
	if info, err := readscope.Stat(dir); err != nil || !info.IsDir() {
		return nil
	}
	s := &platform.SleepytokenScan{Dir: dir, ConfigPath: filepath.Join(dir, "config.toml")}
	kb, err := knowledge.LoadOrchestrators()
	if err != nil {
		s.ConfigStatus, s.Reason = platform.MCPSourceFailed, err.Error()
		return s
	}
	kp, _ := kb.Product(knowledge.SleepytokenProduct)
	s.ConfigStatus, s.Reason, s.Agents = readSleepytokenConfig(s.ConfigPath, kp)
	return s
}

func readSleepytokenConfig(path string, kp knowledge.OrchestratorProduct) (platform.MCPSourceStatus, string, []platform.SleepytokenAgent) {
	info, err := readscope.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return platform.MCPSourceMissing, "", nil
	}
	if err != nil {
		return platform.MCPSourceFailed, fmt.Sprintf("stat: %v", err), nil
	}
	if !info.Mode().IsRegular() {
		return platform.MCPSourceFailed, "not a regular file", nil
	}
	if info.Size() > tomlsubset.MaxBytes {
		return platform.MCPSourceFailed, fmt.Sprintf("larger than %d bytes", tomlsubset.MaxBytes), nil
	}
	raw, err := readscope.ReadFile(path)
	if err != nil {
		return platform.MCPSourceFailed, fmt.Sprintf("read: %v", err), nil
	}
	// PowerShell 5.1 writes a byte order mark first; sleepytoken drops it
	// (src/config.rs:174).
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	kept, err := sleepytokenAgentTables(text)
	if err != nil {
		return platform.MCPSourceFailed, err.Error(), nil
	}
	m, err := tomlsubset.Parse([]byte(kept))
	if err != nil {
		return platform.MCPSourceFailed, fmt.Sprintf("parse: %v", err), nil
	}
	tables, _ := m["agents"].(tomlsubset.Map)
	var out []platform.SleepytokenAgent
	for _, l := range kp.Launches {
		t, ok := tables[l.ID].(tomlsubset.Map)
		if !ok {
			continue
		}
		a := platform.SleepytokenAgent{Name: l.ID}
		if v, set := t["enabled"]; set {
			on, isBool := v.(bool)
			if !isBool {
				return platform.MCPSourceFailed, "agents." + l.ID + ".enabled is not true or false", nil
			}
			a.Disabled = !on
		}
		if v, set := t["command"]; set {
			arr, isArr := v.(tomlsubset.Array)
			if !isArr {
				return platform.MCPSourceFailed, "agents." + l.ID + ".command is not a list", nil
			}
			cmd := make([]string, 0, len(arr))
			for _, w := range arr {
				word, isStr := w.(string)
				if !isStr {
					return platform.MCPSourceFailed, "agents." + l.ID + ".command is not a list of words", nil
				}
				cmd = append(cmd, word)
			}
			// An empty command keeps the factory one (src/agents.rs:730-732).
			if len(cmd) > 0 {
				a.Override = l.CommandOverride(cmd)
			}
		}
		out = append(out, a)
	}
	return platform.MCPSourceRead, "", out
}

// sleepytokenAgentTables keeps, of a config.toml, the [agents.<name>] table
// headers and the lines inside them, and drops every other line unparsed. A
// value that goes on over several lines is followed by its brackets and
// quotes, so its lines stay with the table they belong to. Agents written
// any other way ([agents] alone, [agents.<name>.<more>], [[agents...]], a
// dotted agents key or an inline table) cannot be read this way and make an
// error, so the scan never takes half of them for the whole.
func sleepytokenAgentTables(text string) (string, error) {
	var kept strings.Builder
	inAgents, root := false, true
	depth := 0   // open brackets of a value that goes on
	triple := "" // the delimiter of a multi-line string that goes on
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if triple != "" || depth > 0 {
			if inAgents {
				kept.WriteString(line + "\n")
			}
			if triple != "" {
				if strings.Contains(line, triple) {
					triple = ""
				}
				continue
			}
			depth = valueDepth(line, depth, &triple)
			continue
		}
		t := strings.TrimSpace(line)
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
			continue
		case strings.HasPrefix(t, "[["):
			if headerFirst(strings.TrimPrefix(t, "[[")) == "agents" {
				return "", errors.New("agents written as an array of tables")
			}
			inAgents, root = false, false
			continue
		case strings.HasPrefix(t, "["):
			segs := headerSegments(t)
			root = false
			inAgents = false
			if len(segs) > 0 && segs[0] == "agents" {
				if len(segs) != 2 {
					return "", errors.New("agents written in a table RosmarOps does not read")
				}
				inAgents = true
				kept.WriteString(line + "\n")
			}
			continue
		}
		eq := strings.Index(t, "=")
		if eq < 0 {
			if inAgents {
				kept.WriteString(line + "\n")
			}
			continue
		}
		key := strings.Trim(strings.TrimSpace(t[:eq]), `"'`)
		if root && (key == "agents" || strings.HasPrefix(key, "agents.") || strings.HasPrefix(key, `agents".`)) {
			return "", errors.New("agents written as a dotted key or an inline table")
		}
		if inAgents {
			kept.WriteString(line + "\n")
		}
		depth = valueDepth(t[eq+1:], 0, &triple)
	}
	return kept.String(), nil
}

// valueDepth is depth after the brackets of s, outside strings and
// comments. A multi-line string that s opens and does not close is left in
// *triple.
func valueDepth(s string, depth int, triple *string) int {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '#':
			return depth
		case '"', '\'':
			q := string([]byte{c, c, c})
			if strings.HasPrefix(s[i:], q) {
				end := strings.Index(s[i+3:], q)
				if end < 0 {
					*triple = q
					return depth
				}
				i += 3 + end + 2
				continue
			}
			for i++; i < len(s) && s[i] != c; i++ {
				if c == '"' && s[i] == '\\' {
					i++
				}
			}
		case '[', '{':
			depth++
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth
}

// headerSegments are the dotted segments of a [table] header line, unquoted
// and trimmed.
func headerSegments(t string) []string {
	end := strings.LastIndex(t, "]")
	if end < 1 {
		return nil
	}
	var segs []string
	for _, s := range strings.Split(t[1:end], ".") {
		segs = append(segs, strings.Trim(strings.TrimSpace(s), `"'`))
	}
	return segs
}

func headerFirst(t string) string {
	return strings.Trim(strings.TrimSpace(strings.SplitN(strings.SplitN(t, "]", 2)[0], ".", 2)[0]), `"'`)
}
