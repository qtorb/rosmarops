package platform

import "strings"

// ArtexModule is the module line of go.mod that marks a folder as a clone of
// ARTEX. The forks keep it (BaaRai/ARTEX at 9ec6a65, go.mod:1), so a fork's
// clone is recognised too.
const ArtexModule = "github.com/Autumn-27/artex"

// ArtexCredentialKeys are the keys of an ARTEX clone's .env that hold a
// credential (BaaRai/ARTEX at 9ec6a65, .env.example), in the order the graph
// lists them. Only whether a key has a value is read, never the value.
var ArtexCredentialKeys = []string{
	"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "ARTEX_LLM_API_KEY",
	"POSTGRES_PASSWORD", "ARTEX_SECRET_KEY", "ARTEX_RUNNER_TOKEN",
}

// The two variables that name extra folders of the computer for ARTEX's
// tasks (sandbox/extra_binds.go:57-58). Only whether they have a value is
// read: never the folders.
var ArtexExtraBindKeys = []string{"ARTEX_WORKER_EXTRA_BINDS", "ARTEX_WORKER_EXTRA_BIND_ROOTS"}

// ARTEX_SANDBOX as ARTEX reads it (sandbox/types.go:451-462): lower case,
// trimmed; empty or absent is required, off turns the sandbox off, and with
// any other value ARTEX does not start.
const (
	ArtexSandboxRequired = "required"
	ArtexSandboxOff      = "off"
	ArtexSandboxInvalid  = "invalid"
)

// Where ARTEX's console is published, from ARTEX_BIND_ADDR
// (docker-compose.yml:229): this computer only (absent, empty or a loopback
// address), every interface, or another address. The address itself is
// never kept.
const (
	ArtexBindLoopback = "loopback"
	ArtexBindAll      = "all_interfaces"
	ArtexBindOther    = "other"
)

// ArtexScan is every clone of ARTEX among the repositories the review found.
// Each clone is one agent: its identity is the clone's folder.
type ArtexScan struct {
	Clones []ArtexClone
}

// ArtexClone is one clone of ARTEX at rest, read only: a repository whose
// go.mod names ArtexModule, and what RosmarOps reads of its .env. Its
// config.json, keys/, data/ and skills/ folders are never opened, and
// nothing in its PostgreSQL database is read.
type ArtexClone struct {
	// Root is the clone's folder, the agent's configuration folder.
	Root string
	Env  ArtexEnv
}

// ArtexEnv is what RosmarOps reads of the clone's .env. Status is missing
// when there is none: ARTEX then runs on its factory values.
type ArtexEnv struct {
	Path   string
	Status MCPSourceStatus
	Reason string

	// Mode and Owner are the file's, as for StrixConfig.
	Mode, Owner string

	// Keys are the ArtexCredentialKeys that have a value, in that order.
	// The values are never kept.
	Keys []string

	// Sandbox is ARTEX_SANDBOX: ArtexSandboxRequired, ArtexSandboxOff or
	// ArtexSandboxInvalid.
	Sandbox string

	// BoundaryOff is ARTEX_UNTRUSTED_BOUNDARY set to 0, false, off or no in
	// any case (agent/untrusted_boundary.go:18-23); anything else, empty or
	// absent keeps the mark on tool output on.
	BoundaryOff bool

	// Bind is the class of ARTEX_BIND_ADDR: ArtexBindLoopback, ArtexBindAll
	// or ArtexBindOther.
	Bind string

	// ExtraBinds is true when either of ArtexExtraBindKeys has a value: the
	// operator opened folders of the computer to the tasks, and RosmarOps
	// does not know which.
	ExtraBinds bool
}

// ArtexSandbox reads an ARTEX_SANDBOX value as ARTEX does.
func ArtexSandbox(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "required":
		return ArtexSandboxRequired
	case "off":
		return ArtexSandboxOff
	}
	return ArtexSandboxInvalid
}

// ArtexBoundaryOff reads an ARTEX_UNTRUSTED_BOUNDARY value as ARTEX does.
func ArtexBoundaryOff(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "0", "false", "off", "no":
		return true
	}
	return false
}

// ArtexBind is the class of an ARTEX_BIND_ADDR value. Docker publishes the
// console on 127.0.0.1 when it is absent or empty; 0.0.0.0, :: and * are
// every interface.
func ArtexBind(value string) string {
	v := strings.TrimSpace(value)
	if LoopbackHost(v) {
		return ArtexBindLoopback
	}
	switch strings.Trim(v, "[]") {
	case "0.0.0.0", "::", "*", "0:0:0:0:0:0:0:0":
		return ArtexBindAll
	}
	return ArtexBindOther
}

// LoopbackHost reports a host that only this computer reaches: empty (the
// default, 127.0.0.1), localhost, 127.0.0.0/8 or ::1. Parsed by hand: only
// the two network packages may import net.
func LoopbackHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	switch h {
	case "", "localhost", "::1", "0:0:0:0:0:0:0:1":
		return true
	}
	parts := strings.Split(h, ".")
	if len(parts) != 4 || parts[0] != "127" {
		return false
	}
	for _, p := range parts {
		if p == "" || len(p) > 3 || strings.Trim(p, "0123456789") != "" {
			return false
		}
		n := 0
		for _, c := range p {
			n = n*10 + int(c-'0')
		}
		if n > 255 {
			return false
		}
	}
	return true
}
