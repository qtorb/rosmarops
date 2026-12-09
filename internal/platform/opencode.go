package platform

import (
	"regexp"
	"runtime"
	"strings"
)

// The OpenCode family (BV-276): OpenCode and Kilo Code share one
// configuration model (Kilo Code is a fork of OpenCode's code). Each reads
// JSON or JSONC files from the user's folder, the project (its root and a
// dot folder) and an administrator's managed folder; later files override
// earlier ones, and the managed one overrides them all. RosmarOps reads
// only permission and mcp. Never opened: the session database
// (opencode.db, kilo.db) and the credential files (auth.json,
// mcp-auth.json), under the data folder.

// Layers of an OpenCode-family configuration, lowest precedence first.
const (
	OpenCodeLayerUser    = "user"
	OpenCodeLayerProject = "project"
	OpenCodeLayerManaged = "managed"
)

// OpenCodeScan is what the reader read of one product of the family.
type OpenCodeScan struct {
	Product   string // agentdirs.OpenCode or agentdirs.KiloCode
	Present   bool
	ConfigDir string
	// Layers are the files read, in precedence order (lowest first).
	Layers []OpenCodeLayer
	// Servers are the MCP servers of the layers (and, for Kilo Code, its
	// legacy mcp.json and mcp_settings.json files), for the shared MCP
	// pipeline. Env and header values are SecretValues; references
	// ({env:…}, {file:…}) are dropped.
	Servers []MCPServer
	// BrowserProfile is the OpenCode desktop app's built-in browser profile
	// folder when it exists (OpenCode only): the browser has been used. Only
	// its existence is known; nothing in it is opened or listed.
	BrowserProfile string
}

// OpenCodeLayer is one configuration file.
type OpenCodeLayer struct {
	Kind, Path, Root string // Root: the repository of a project layer
	Status           MCPSourceStatus
	Reason           string
	// Permission is the file's permission, by tool key ("*" for the whole);
	// nil when the file sets none.
	Permission map[string]OpenCodeRule
	// OpenCode 2.x only. Roots are the repositories a project file applies
	// to: a file above a repository counts for every repository below it.
	// Rules are its permission rules in order (tools, then permission,
	// then permissions); Policies its policy statements in order.
	Roots    []string
	Rules    []OpenCodePermRule
	Policies []OpenCodePolicy
}

// OpenCodeRule is one permission key: a single action (allow, ask, deny)
// or a map of patterns to actions.
type OpenCodeRule struct {
	Action   string
	Patterns map[string]string
}

// Default is the rule's action for anything: its single action, or its "*"
// pattern; "" when it has neither.
func (r OpenCodeRule) Default() string {
	if r.Action != "" {
		return r.Action
	}
	return r.Patterns["*"]
}

// OpenCode 2.x (anomalyco/opencode v2.5.0) reads the same files in its own
// way; Kilo Code keeps the model above. A 2.x layer carries, besides
// Permission, its rules in the order the product applies them and its
// policies. The rules of every file are joined in load order and the last
// rule that matches decides (packages/core/src/permission/policy.ts); the
// policies decide the other way round: the earliest-loaded file wins, and
// inside one file its last matching statement
// (packages/core/src/managed-policy.ts).

// OpenCodePermRule is one 2.x permission rule. Action and Resource are
// wildcard patterns; Effect is allow, ask or deny. Origin names the setting
// (permission.bash, tools.bash, permissions[0]) and Pointer is its JSON
// pointer in the file.
type OpenCodePermRule struct {
	Action, Resource, Effect string
	Origin, Pointer          string
}

// OpenCodePolicy is one 2.x policy statement (policies or
// experimental.policies): an action such as tool.use or mcp.use, a
// wildcard resource and allow or deny.
type OpenCodePolicy struct {
	Action, Resource, Effect string
	Pointer                  string
}

// OpenCodeUniversal reports a resource pattern that matches every resource
// (packages/core/src/permission/policy.ts, isUniversalPattern).
func OpenCodeUniversal(pattern string) bool {
	return openCodeUniversal.MatchString(pattern)
}

var openCodeUniversal = regexp.MustCompile(`^\*+(?: \*)?$`)

// OpenCodeMatch is OpenCode's wildcard match (packages/core/src/util/
// wildcard.ts): * is any run, ? one character, backslashes count as
// slashes, a trailing " *" also matches nothing after the word, and
// Windows ignores case.
func OpenCodeMatch(input, pattern string) bool {
	input = strings.ReplaceAll(input, `\`, "/")
	pattern = strings.ReplaceAll(pattern, `\`, "/")
	var b strings.Builder
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	expr := b.String()
	if strings.HasSuffix(expr, " .*") {
		expr = strings.TrimSuffix(expr, " .*") + "( .*)?"
	}
	flags := "(?s)"
	if runtime.GOOS == "windows" {
		flags = "(?si)"
	}
	re, err := regexp.Compile(flags + "^" + expr + "$")
	return err == nil && re.MatchString(input)
}

// OpenCodePolicyDecision is the statement that decides action on resource
// over layers given in load order: the earliest-loaded file wins, and
// inside a file its last matching statement (managed-policy.ts,
// statements and match). The managed files load first
// (config.ts:344-364), the plist before the folder and opencode.jsonc
// before opencode.json. ok is false when no statement matches.
func OpenCodePolicyDecision(layers []OpenCodeLayer, action, resource string) (OpenCodePolicy, bool) {
	for _, l := range OpenCodePolicyOrder(layers) {
		for i := len(l.Policies) - 1; i >= 0; i-- {
			p := l.Policies[i]
			if p.Action == action && OpenCodeMatch(resource, p.Resource) {
				return p, true
			}
		}
	}
	return OpenCodePolicy{}, false
}

// OpenCodePolicyOrder is the layers in policy order: managed ones first in
// reverse, then the others as loaded.
func OpenCodePolicyOrder(layers []OpenCodeLayer) []OpenCodeLayer {
	var managed, rest []OpenCodeLayer
	for _, l := range layers {
		if l.Status != MCPSourceRead {
			continue
		}
		if l.Kind == OpenCodeLayerManaged {
			managed = append([]OpenCodeLayer{l}, managed...)
		} else {
			rest = append(rest, l)
		}
	}
	return append(managed, rest...)
}
