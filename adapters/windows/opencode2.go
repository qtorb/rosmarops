package windows

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/jsonc"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
)

// OpenCode 2.x. Source, read at the latest release: anomalyco/opencode
// v2.5.0 (e6b216fd, 2026-12-09), packages/core/src/config.ts,
// config/discovery.ts, config/normalize.ts, config/plugin/mcp.ts,
// config/plugin/policy.ts and managed-policy.ts. Kilo Code keeps the 1.x
// model of opencode.go.
//
// Files, lowest precedence first (config.ts, load):
//  1. the global folder: opencode.json, then opencode.jsonc (config.json is
//     no longer configuration in 2.x);
//  2. opencode.json(c) in every folder from the disk's root down to the
//     repository: the nearest folder wins;
//  3. .opencode/opencode.json(c), the same way, above every file of step 2;
//  4. the managed folder, then the macOS managed preferences plist.
//
// Not read at rest: the plist (converted by plutil; reported as
// source_unsupported when it exists), the project overlay folder (only with
// the project_overlay flag; reported as source_unsupported when it exists),
// the session's variables (OPENCODE_CONFIG, OPENCODE_CONFIG_CONTENT,
// OPENCODE_FLAGS…, covered by the launch-flags assumption every OpenCode
// edge carries) and the remote documents (well-known and integrations),
// which come over the network.

// openCodeMacPrefs is the folder of the macOS managed preferences plist; a
// variable so tests can point it at a temporary folder.
var openCodeMacPrefs = "/Library/Managed Preferences"

const openCodePlist = "ai.opencode.managed.plist"

// readOpenCode2 reads OpenCode 2.x on layout l.
func readOpenCode2(l agentdirs.Layout, home string, env agentdirs.Env, repoRoots []string) platform.OpenCodeScan {
	dir := agentdirs.OpenCodeDir(home, env)
	managed := l.OpenCodeManagedDir("opencode", env)
	scan := platform.OpenCodeScan{Product: agentdirs.OpenCode, ConfigDir: dir}
	servers := map[string]platform.MCPServer{}
	var order []string
	var global []platform.OpenCodeLayer // the files every project gets: global and managed
	read := func(kind, path string, roots []string) {
		layer, mcp, ok := readOpenCode2Layer(kind, path, roots)
		if !ok {
			return
		}
		scan.Layers = append(scan.Layers, layer)
		scan.Present = true
		if kind != platform.OpenCodeLayerProject {
			global = append(global, layer)
		}
		applyOpenCode2MCP(dir, layer, mcp, servers, &order)
	}
	for _, f := range openCode2Files {
		read(platform.OpenCodeLayerUser, filepath.Join(dir, f), nil)
	}
	for _, p := range openCode2ProjectFiles(repoRoots, dir, managed) {
		read(platform.OpenCodeLayerProject, p.path, p.roots)
	}
	for _, f := range openCode2Files {
		read(platform.OpenCodeLayerManaged, filepath.Join(managed, f), nil)
	}
	if l == agentdirs.MacOSLayout {
		if p := openCodePreferences(); p != "" {
			scan.Present = true
			scan.Layers = append(scan.Layers, platform.OpenCodeLayer{
				Kind: platform.OpenCodeLayerManaged, Path: p, Status: platform.MCPSourceFailed,
				Reason: graph.Reason(graph.ReasonSourceUnsupported, "managed preferences plist, converted by plutil, not read"),
			})
		}
	}
	if overlay := filepath.Join(dir, "project"); isDirNoFollow(overlay) {
		scan.Present = true
		scan.Layers = append(scan.Layers, platform.OpenCodeLayer{
			Kind: platform.OpenCodeLayerUser, Path: overlay, Status: platform.MCPSourceFailed,
			Reason: graph.Reason(graph.ReasonSourceUnsupported, "project overlay folder, used only with the project_overlay flag, not read"),
		})
	}
	// mcp.use: a policy of a file every project gets removes the server
	// (config/plugin/policy.ts). A project's own policy is not applied here:
	// keeping a server it removes only over-reports.
	for _, name := range order {
		s, ok := servers[name]
		if !ok {
			continue
		}
		if p, ok := platform.OpenCodePolicyDecision(global, "mcp.use", name); ok && p.Effect == "deny" {
			continue
		}
		scan.Servers = append(scan.Servers, s)
	}
	if !scan.Present {
		if info, err := readscope.Stat(dir); err == nil && info.IsDir() {
			scan.Present = true
		}
	}
	scan.BrowserProfile = openCodeBrowserProfile(l, home, env)
	return scan
}

// openCode2Files are the files of one folder, lowest first
// (config/discovery.ts:13).
var openCode2Files = []string{"opencode.json", "opencode.jsonc"}

type openCode2File struct {
	path  string
	dot   bool
	depth int
	roots []string
}

// openCode2ProjectFiles are the project files of every repository, each
// once with the repositories it applies to, lowest first: every
// opencode.json(c) from the disk's root down, then every
// .opencode/opencode.json(c) the same way (config/discovery.ts:96-169,
// config.ts:369-409). A repository that is the global or managed folder
// reads no project file, and those folders never count as a project's.
func openCode2ProjectFiles(repoRoots []string, global, managed string) []openCode2File {
	skip := map[string]bool{key(global): true, key(managed): true}
	byPath := map[string]*openCode2File{}
	var all []*openCode2File
	add := func(path string, dot bool, depth int, root string) {
		k := key(path)
		f, ok := byPath[k]
		if !ok {
			f = &openCode2File{path: path, dot: dot, depth: depth}
			byPath[k] = f
			all = append(all, f)
		}
		for _, r := range f.roots {
			if r == root {
				return
			}
		}
		f.roots = append(f.roots, root)
	}
	for _, root := range repoRoots {
		start := filepath.Clean(root)
		if skip[key(start)] {
			continue
		}
		var dirs []string
		for d := start; ; d = filepath.Dir(d) {
			dirs = append(dirs, d)
			if filepath.Dir(d) == d {
				break
			}
		}
		for i, d := range dirs {
			depth := len(dirs) - 1 - i
			if !skip[key(d)] {
				for _, f := range openCode2Files {
					add(filepath.Join(d, f), false, depth, root)
				}
			}
			if dot := filepath.Join(d, ".opencode"); !skip[key(dot)] {
				for _, f := range openCode2Files {
					add(filepath.Join(dot, f), true, depth, root)
				}
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.dot != b.dot {
			return !a.dot
		}
		if a.depth != b.depth {
			return a.depth < b.depth
		}
		return a.path < b.path
	})
	out := make([]openCode2File, 0, len(all))
	for _, f := range all {
		out = append(out, *f)
	}
	return out
}

// key compares paths as the file system does: without case on Windows.
func key(p string) string {
	p = filepath.Clean(p)
	if filepath.Separator == '\\' {
		return strings.ToLower(p)
	}
	return p
}

// openCodePreferences is the managed preferences plist that exists, the
// user's first (config/discovery.ts:42-47); only checked with Lstat, never
// opened. "" when none.
func openCodePreferences() string {
	var paths []string
	if u, err := user.Current(); err == nil && u.Username != "" && u.Username != "." && u.Username != ".." && !strings.ContainsAny(u.Username, "/\x00") {
		paths = append(paths, filepath.Join(openCodeMacPrefs, u.Username, openCodePlist))
	}
	paths = append(paths, filepath.Join(openCodeMacPrefs, openCodePlist))
	for _, p := range paths {
		if info, err := readscope.Lstat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func isDirNoFollow(p string) bool {
	info, err := readscope.Lstat(p)
	return err == nil && info.IsDir()
}

// openCode2Doc is what RosmarOps reads of a 2.x file.
type openCode2Doc struct {
	Permission   json.RawMessage `json:"permission"`
	Permissions  json.RawMessage `json:"permissions"`
	Tools        json.RawMessage `json:"tools"`
	MCP          json.RawMessage `json:"mcp"`
	Policies     json.RawMessage `json:"policies"`
	Experimental json.RawMessage `json:"experimental"`
}

// openCode2Server is one MCP server as 2.x keeps it (packages/schema/src/
// mcp.ts): local with a command array and environment, or remote with a
// url and headers; disabled turns it off.
type openCode2Server struct {
	name, pointer string
	typ           string
	command       []string
	environment   map[string]string
	url           string
	headers       map[string]string
	disabled      bool
}

// readOpenCode2Layer reads one file; ok is false when it does not exist.
func readOpenCode2Layer(kind, path string, roots []string) (platform.OpenCodeLayer, []openCode2Server, bool) {
	layer := platform.OpenCodeLayer{Kind: kind, Path: path}
	if len(roots) > 0 {
		layer.Root, layer.Roots = roots[0], append([]string{}, roots...)
	}
	raw, status, reason := readBounded(path)
	if status == platform.MCPSourceMissing {
		return layer, nil, false
	}
	layer.Status, layer.Reason = status, reason
	if status != platform.MCPSourceRead {
		return layer, nil, true
	}
	fail := func(err error) (platform.OpenCodeLayer, []openCode2Server, bool) {
		layer.Status, layer.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return layer, nil, true
	}
	var doc openCode2Doc
	if err := json.Unmarshal(jsonc.Strip(raw), &doc); err != nil {
		return fail(err)
	}
	perm, err := parseOpenCodePermission(doc.Permission)
	if err != nil {
		return fail(fmt.Errorf("permission: %w", err))
	}
	layer.Permission = perm
	tools, err := openCode2Tools(doc.Tools)
	if err != nil {
		return fail(fmt.Errorf("tools: %w", err))
	}
	rules, err := openCode2Permission(doc.Permission)
	if err != nil {
		return fail(fmt.Errorf("permission: %w", err))
	}
	layer.Rules = append(append(tools, rules...), openCode2Native(doc.Permissions)...)
	layer.Policies = openCode2Policies(doc.Policies, doc.Experimental)
	return layer, openCode2MCP(doc.MCP), true
}

// openCode2Action is a 1.x permission or tool key as a 2.x action
// (packages/core/src/v1/config/migrate.ts, normalizeAction).
func openCode2Action(k string) string {
	switch k {
	case "write", "patch", "apply_patch":
		return "edit"
	case "task":
		return "subagent"
	case "bash":
		return "shell"
	}
	return openCode2Renamed(k)
}

// openCode2Renamed is a media tool under its new name (migrate.ts,
// renamedTool).
func openCode2Renamed(k string) string {
	switch k {
	case "experimental_image_generate":
		return "generate_image"
	case "experimental_video_generate":
		return "generate_video"
	}
	return k
}

// openCode2Tools are the 1.x tools booleans as rules, in written order
// (normalize.ts, migrateTools). A value that is not a boolean is skipped,
// as OpenCode skips it.
func openCode2Tools(raw json.RawMessage) ([]platform.OpenCodePermRule, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	keys, values, err := orderedObject(raw)
	if err != nil {
		return nil, err
	}
	var out []platform.OpenCodePermRule
	for i, k := range keys {
		var on bool
		if json.Unmarshal(values[i], &on) != nil {
			continue
		}
		effect := "deny"
		if on {
			effect = "allow"
		}
		out = append(out, platform.OpenCodePermRule{
			Action: openCode2Action(k), Resource: "*", Effect: effect,
			Origin: "tools." + k, Pointer: "/tools/" + k,
		})
	}
	return out, nil
}

// openCode2Permission is permission as rules in written order
// (normalize.ts, migratePermissions): a single action is {action "*",
// resource "*"}; each key is one rule, or one rule per pattern.
// parseOpenCodePermission has already rejected an unknown action.
func openCode2Permission(raw json.RawMessage) ([]platform.OpenCodePermRule, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return []platform.OpenCodePermRule{{Action: "*", Resource: "*", Effect: single, Origin: "permission.*", Pointer: "/permission/*"}}, nil
	}
	keys, values, err := orderedObject(raw)
	if err != nil {
		return nil, err
	}
	var out []platform.OpenCodePermRule
	for i, k := range keys {
		origin, ptr := "permission."+k, "/permission/"+k
		var action string
		if json.Unmarshal(values[i], &action) == nil {
			out = append(out, platform.OpenCodePermRule{Action: openCode2Action(k), Resource: "*", Effect: action, Origin: origin, Pointer: ptr})
			continue
		}
		patterns, effects, err := orderedObject(values[i])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
		for j, p := range patterns {
			var effect string
			if err := json.Unmarshal(effects[j], &effect); err != nil {
				return nil, fmt.Errorf("%s %s: %w", k, p, err)
			}
			out = append(out, platform.OpenCodePermRule{Action: openCode2Action(k), Resource: p, Effect: effect, Origin: origin, Pointer: ptr})
		}
	}
	return out, nil
}

// openCode2Native is the 2.x permissions list, {action, resource, effect}
// in order (normalize.ts:191-201; packages/schema/src/permission.ts). A
// malformed rule is skipped, as OpenCode skips it.
func openCode2Native(raw json.RawMessage) []platform.OpenCodePermRule {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []platform.OpenCodePermRule
	for i, item := range list {
		var r struct {
			Action, Resource, Effect *string
		}
		if json.Unmarshal(item, &r) != nil || r.Action == nil || r.Resource == nil || r.Effect == nil || !openCodeAction(*r.Effect) {
			continue
		}
		out = append(out, platform.OpenCodePermRule{
			Action: openCode2Renamed(*r.Action), Resource: *r.Resource, Effect: *r.Effect,
			Origin: "permissions[" + strconv.Itoa(i) + "]", Pointer: "/permissions/" + strconv.Itoa(i),
		})
	}
	return out
}

// openCode2PolicyActions are the policy actions 2.x accepts
// (packages/schema/src/config/policy.ts); a statement with another one is
// skipped, as OpenCode skips it.
var openCode2PolicyActions = map[string]bool{
	"provider.use": true, "tool.use": true, "experimental.tool.auto": true, "experimental.permission.save": true,
	"experimental.server.pair": true, "integration.connect": true, "integration.use": true, "mcp.use": true,
	"skill.use": true, "plugin.use": true, "websearch.use": true,
}

// openCode2Policies are experimental.policies, then policies
// (normalize.ts, normalizePolicies). An old integration.use statement on
// mcp:<name>, skill:<id> or plugin:<target> is the new action on the bare
// resource (policy.ts, Info).
func openCode2Policies(native, experimental json.RawMessage) []platform.OpenCodePolicy {
	var exp struct {
		Policies json.RawMessage `json:"policies"`
	}
	_ = json.Unmarshal(experimental, &exp)
	var out []platform.OpenCodePolicy
	for _, src := range []struct {
		raw json.RawMessage
		ptr string
	}{{exp.Policies, "/experimental/policies/"}, {native, "/policies/"}} {
		var list []json.RawMessage
		if json.Unmarshal(src.raw, &list) != nil {
			continue
		}
		for i, item := range list {
			var s struct {
				Action, Resource, Effect *string
			}
			if json.Unmarshal(item, &s) != nil || s.Action == nil || s.Resource == nil || s.Effect == nil ||
				!openCode2PolicyActions[*s.Action] || (*s.Effect != "allow" && *s.Effect != "deny") {
				continue
			}
			action, resource := *s.Action, *s.Resource
			if action == "integration.use" {
				if prefix, rest, ok := strings.Cut(resource, ":"); ok {
					switch prefix {
					case "mcp", "skill", "plugin":
						action, resource = prefix+".use", rest
					}
				}
			}
			out = append(out, platform.OpenCodePolicy{Action: action, Resource: resource, Effect: *s.Effect, Pointer: src.ptr + strconv.Itoa(i)})
		}
	}
	return out
}

// openCode2MCP is a file's mcp section (normalize.ts, normalizeMcp):
// mcp.servers.<name> in the 2.x form; mcp.<name> in the 1.x form, migrated
// (enabled false is disabled); a numeric or object mcp.timeout is a
// setting, not a server; an entry that only says enabled is dropped and
// leaves a lower file's server as it was; a malformed entry is skipped. A
// 2.x entry wins over a 1.x one of the same name.
func openCode2MCP(raw json.RawMessage) []openCode2Server {
	names, values, err := orderedObject(raw)
	if err != nil {
		return nil
	}
	legacy, native := map[string]openCode2Server{}, map[string]openCode2Server{}
	for i, name := range names {
		v := values[i]
		var probe map[string]json.RawMessage
		isObj := json.Unmarshal(v, &probe) == nil
		typ := ""
		if t, ok := probe["type"]; ok {
			_ = json.Unmarshal(t, &typ)
		}
		direct := typ == "local" || typ == "remote"
		if _, hasType := probe["type"]; isObj && !hasType {
			var on bool
			if e, ok := probe["enabled"]; ok && json.Unmarshal(e, &on) == nil {
				continue // enabled-only legacy entry: omitted
			}
		}
		switch {
		case name == "servers" && !direct:
			snames, svalues, err := orderedObject(v)
			if err != nil {
				continue
			}
			for j, sn := range snames {
				if s, ok := decodeOpenCode2Server(sn, "/mcp/servers/"+sn, svalues[j], false); ok {
					native[sn] = s
				}
			}
		case name == "timeout" && !direct:
			continue
		default:
			if s, ok := decodeOpenCode2Server(name, "/mcp/"+name, v, true); ok {
				legacy[name] = s
			}
		}
	}
	for n, s := range native {
		legacy[n] = s
	}
	out := make([]openCode2Server, 0, len(legacy))
	for _, s := range legacy {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// decodeOpenCode2Server decodes one server; v1 is the 1.x form (enabled),
// else the 2.x form (disabled). type local needs a command, remote a url.
func decodeOpenCode2Server(name, pointer string, raw json.RawMessage, v1 bool) (openCode2Server, bool) {
	var e struct {
		Type        string            `json:"type"`
		Command     []string          `json:"command"`
		Environment map[string]string `json:"environment"`
		URL         *string           `json:"url"`
		Headers     map[string]string `json:"headers"`
		Enabled     *bool             `json:"enabled"`
		Disabled    *bool             `json:"disabled"`
	}
	if json.Unmarshal(raw, &e) != nil {
		return openCode2Server{}, false
	}
	s := openCode2Server{name: name, pointer: pointer, typ: e.Type, environment: e.Environment, headers: e.Headers}
	switch e.Type {
	case "local":
		if e.Command == nil {
			return s, false
		}
		s.command = e.Command
	case "remote":
		if e.URL == nil {
			return s, false
		}
		s.url = *e.URL
	default:
		return s, false
	}
	if v1 {
		s.disabled = e.Enabled != nil && !*e.Enabled
	} else {
		s.disabled = e.Disabled != nil && *e.Disabled
	}
	return s, true
}

// applyOpenCode2MCP merges a file's servers: a later file replaces a
// server of the same name whole (config/plugin/mcp.ts:46-51), and a
// disabled one is off (mcp/index.ts).
func applyOpenCode2MCP(dir string, layer platform.OpenCodeLayer, mcp []openCode2Server, servers map[string]platform.MCPServer, order *[]string) {
	for _, e := range mcp {
		if e.disabled {
			delete(servers, e.name)
			continue
		}
		srv := platform.MCPServer{
			Client: agentdirs.OpenCode, Name: e.name, ConfigPath: layer.Path, ConfigDir: dir,
			Pointer: e.pointer, LoadsMCP: true, Scope: openCodeScope(layer.Kind), ScopePath: layer.Root,
		}
		if e.typ == "remote" {
			srv.URL, srv.Transport = e.url, "http"
		} else {
			srv.Transport = "stdio"
			if len(e.command) > 0 {
				srv.Command, srv.Args = e.command[0], append([]string{}, e.command[1:]...)
			}
		}
		srv.EnvKeys, srv.Env = secretEntries(e.environment)
		_, srv.Headers = secretEntries(e.headers)
		if _, seen := servers[e.name]; !seen {
			*order = append(*order, e.name)
		}
		servers[e.name] = srv
	}
}

// orderedObject is a JSON object's keys and values in written order.
func orderedObject(raw json.RawMessage) ([]string, []json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, nil, errors.New("not an object")
	}
	var keys []string
	var values []json.RawMessage
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		k, ok := tok.(string)
		if !ok {
			return nil, nil, errors.New("object key")
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		keys, values = append(keys, k), append(values, v)
	}
	return keys, values, nil
}
