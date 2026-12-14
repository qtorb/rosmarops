package windows

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

// envOf makes an agentdirs.Env from a map, for the reader tests.
func envOf(m map[string]string) agentdirs.Env {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// codexFakeReg serves one string value keyed "<hive>|<keyPath>|<valueName>".
type codexFakeReg map[string]string

func (codexFakeReg) PolicySettings(context.Context, string) ([]byte, bool, error) {
	return nil, false, nil
}

func (r codexFakeReg) StringValue(_ context.Context, hive, keyPath, valueName string) (string, bool, error) {
	v, ok := r[hive+"|"+keyPath+"|"+valueName]
	return v, ok, nil
}

func (r codexFakeReg) Uint32Value(_ context.Context, hive, keyPath, valueName string) (uint32, bool, error) {
	v, ok := r[hive+"|"+keyPath+"|"+valueName]
	if !ok {
		return 0, false, nil
	}
	n, err := strconv.ParseUint(v, 10, 32)
	return uint32(n), err == nil, err
}

func writeFileCodex(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func layerByKindRoot(scan platform.CodexScan, kind, root string) (platform.CodexLayer, bool) {
	for _, l := range scan.Layers {
		if l.Kind == kind && l.Root == root {
			return l, true
		}
	}
	return platform.CodexLayer{}, false
}

// BV-140: ReadCodex reads the TOML layers in order, gates project layers on the
// user config's trust, reads requirements, and keeps credentials by fingerprint
// only (CTO-16 §2–§4, §6).
func TestReadCodex_Layers(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	trusted := filepath.Join(home, "repo-ok")
	untrusted := filepath.Join(home, "repo-no")

	writeFileCodex(t, filepath.Join(codex, "config.toml"), `approval_policy = "on-request"
approvals_reviewer = "auto_review"
sandbox_mode = "workspace-write"
[sandbox_workspace_write]
network_access = false
[windows]
sandbox = "mxc"
[projects.'`+trusted+`']
trust_level = "trusted"
[mcp_servers.gh]
command = "npx"
args = ["-y", "server-github"]
env = { GITHUB_PERSONAL_ACCESS_TOKEN = "ghp_FAKEFAKEFAKEFAKE1234" }
[model_providers.mine]
experimental_bearer_token = "sk-FAKEbearerTOKEN9876"
`)
	writeFileCodex(t, filepath.Join(codex, "work.config.toml"), `sandbox_mode = "read-only"`+"\n")
	writeFileCodex(t, filepath.Join(trusted, ".codex", "config.toml"), `approval_policy = "never"`+"\n")
	writeFileCodex(t, filepath.Join(untrusted, ".codex", "config.toml"), `approval_policy = "never"`+"\n")
	// A rules file beside the trusted project config.
	writeFileCodex(t, filepath.Join(trusted, ".codex", "rules", "x.rules"), "allow *\n")
	req := filepath.Join(home, "pd", "OpenAI", "Codex", "requirements.toml")
	writeFileCodex(t, req, `sandbox_mode = "read-only"`+"\n")

	env := envOf(map[string]string{"CODEX_HOME": codex})
	scan := ReadCodex(home, env, []string{trusted, untrusted}, req)

	if !scan.Exists || scan.ConfigDir != codex {
		t.Fatalf("ConfigDir=%q Exists=%v", scan.ConfigDir, scan.Exists)
	}
	user, ok := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if !ok || user.Status != platform.MCPSourceRead {
		t.Fatalf("user layer: %+v", user)
	}
	if user.ApprovalPolicy != "on-request" || !user.HasApprovalPolicy || user.ApprovalsReviewer != "auto_review" ||
		user.SandboxMode != "workspace-write" || user.NetworkAccess == nil || *user.NetworkAccess ||
		user.WindowsSandbox != "mxc" || !user.HasWindowsSandbox {
		t.Errorf("user fields: %+v", user)
	}
	if len(user.MCP) != 1 || user.MCP[0].ID != "gh" || user.MCP[0].Command != "npx" || len(user.MCP[0].EnvKeys) != 1 ||
		user.MCP[0].EnvKeys[0] != "GITHUB_PERSONAL_ACCESS_TOKEN" {
		t.Errorf("user MCP: %+v", user.MCP)
	}
	// The token never appears in clear; only the redacted preview.
	if len(user.MCP[0].Env) == 1 {
		if got := user.MCP[0].Env[0].Value.String(); strings.Contains(got, "FAKEFAKE") || !strings.Contains(got, " ... ") {
			t.Errorf("MCP env not redacted: %q", got)
		}
	}
	if len(user.BearerTokens) != 1 || user.BearerTokens[0].Key != "mine" ||
		strings.Contains(user.BearerTokens[0].Value.String(), "bearerTOKEN") {
		t.Errorf("bearer token not redacted: %+v", user.BearerTokens)
	}

	prof, ok := layerByKindRoot(scan, platform.CodexLayerProfile, "")
	if !ok || prof.Status != platform.MCPSourceRead || prof.SandboxMode != "read-only" {
		t.Errorf("profile layer: %+v", prof)
	}
	tl, ok := layerByKindRoot(scan, platform.CodexLayerProject, trusted)
	if !ok || !tl.Trusted || tl.ApprovalPolicy != "never" || !tl.HasRulesFiles {
		t.Errorf("trusted project layer: %+v", tl)
	}
	ul, ok := layerByKindRoot(scan, platform.CodexLayerProject, untrusted)
	if !ok || ul.Trusted {
		t.Errorf("untrusted project layer should not be trusted: %+v", ul)
	}
	rl, ok := layerByKindRoot(scan, platform.CodexLayerRequirements, "")
	if !ok || rl.Status != platform.MCPSourceRead || rl.SandboxMode != "read-only" {
		t.Errorf("requirements layer: %+v", rl)
	}
}

func TestReadCodex_InvalidTOML(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	// BV-193: arrays of tables now parse, so use genuinely invalid TOML — an
	// unterminated string — to exercise the parse-error path.
	writeFileCodex(t, filepath.Join(codex, "config.toml"), "x = \"unterminated\n")
	scan := ReadCodex(home, envOf(map[string]string{"CODEX_HOME": codex}), nil, "")
	user, _ := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if user.Status != platform.MCPSourceFailed || !strings.Contains(user.Reason, "parse_error") {
		t.Errorf("invalid TOML should fail with a parse reason: %+v", user)
	}
}

func TestReadCodex_OversizeNotOpened(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	big := strings.Repeat("# filler comment line\n", 110000) // > 2 MB
	writeFileCodex(t, filepath.Join(codex, "config.toml"), big)
	scan := ReadCodex(home, envOf(map[string]string{"CODEX_HOME": codex}), nil, "")
	user, _ := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if user.Status != platform.MCPSourceFailed || !strings.Contains(user.Reason, "size_limit_exceeded") {
		t.Errorf("oversize config should fail with a size reason: %+v", user)
	}
}

// resolveCodexRequirements prefers the HKLM RequirementsPath value and falls
// back to %ProgramData%\OpenAI\Codex\requirements.toml.
func TestResolveCodexRequirements(t *testing.T) {
	env := envOf(map[string]string{"ProgramData": `C:\PD`})
	if got := resolveCodexRequirements(context.Background(), agentdirs.WindowsLayout, env, nil); got != filepath.Join(`C:\PD`, "OpenAI", "Codex", "requirements.toml") {
		t.Errorf("ProgramData fallback: %q", got)
	}
	reg := codexFakeReg{HiveHKLM + "|" + codexPolicyKey + "|RequirementsPath": `D:\policy\req.toml`}
	if got := resolveCodexRequirements(context.Background(), agentdirs.WindowsLayout, env, reg); got != `D:\policy\req.toml` {
		t.Errorf("registry override: %q", got)
	}
}

// BV-274: enabled = false in [mcp_servers.<id>] means Codex does not start
// the server, so it is not loaded: no server for the shared MCP pipeline.
func TestReadCodex_DisabledMCPServer(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	writeFileCodex(t, filepath.Join(codex, "config.toml"), `[mcp_servers.on]
command = "npx"
args = ["-y", "server-on@1.0.0"]
[mcp_servers.off]
command = "npx"
args = ["-y", "server-off"]
enabled = false
[mcp_servers.explicit]
command = "uvx"
args = ["tool==2.0.0"]
enabled = true
`)
	scan := ReadCodex(home, envOf(map[string]string{"CODEX_HOME": codex}), nil, "")
	user, ok := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if !ok || len(user.MCP) != 3 {
		t.Fatalf("user MCP: %+v", user.MCP)
	}
	disabled := map[string]bool{}
	for _, s := range user.MCP {
		disabled[s.ID] = s.Disabled
	}
	if disabled["on"] || !disabled["off"] || disabled["explicit"] {
		t.Errorf("disabled %v", disabled)
	}
	var names []string
	for _, s := range graph.CodexMCPServers(scan) {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "explicit,on" {
		t.Errorf("loaded servers %v, want on and explicit (off has enabled = false)", names)
	}
}

// A [mcp_servers.<id>] without a command is a remote server: its url is read
// (in memory only). With a command Codex runs a stdio server and refuses a url,
// so none is read; a local bridge keeps its address in args, as before.
func TestReadCodex_RemoteMCPServerURL(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	writeFileCodex(t, filepath.Join(codex, "config.toml"), `[mcp_servers.remote]
url = "https://mcp.stripe.com"
[mcp_servers.bridge]
command = "npx"
args = ["-y", "mcp-remote", "https://mcp.linear.app/mcp"]
[mcp_servers.both]
command = "npx"
url = "https://mcp.stripe.com"
`)
	scan := ReadCodex(home, envOf(map[string]string{"CODEX_HOME": codex}), nil, "")
	user, ok := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if !ok || len(user.MCP) != 3 {
		t.Fatalf("user MCP: %+v", user.MCP)
	}
	url := map[string]string{}
	for _, s := range user.MCP {
		url[s.ID] = s.URL
	}
	if url["remote"] != "https://mcp.stripe.com" || url["bridge"] != "" || url["both"] != "" {
		t.Errorf("url %v: only the entry without a command has one", url)
	}
	for _, s := range graph.CodexMCPServers(scan) {
		want := ""
		if s.Name == "remote" {
			want = "http"
		}
		if s.Transport != want || (s.Name == "bridge" && strings.Join(s.Args, " ") != "-y mcp-remote https://mcp.linear.app/mcp") {
			t.Errorf("%s: transport %q args %v", s.Name, s.Transport, s.Args)
		}
	}
}

// A remote server's bearer_token_env_var and env_http_headers name the
// variables its token comes from: only the names are kept, sorted, and the
// variables are never read.
func TestReadCodex_RemoteMCPTokenEnvVars(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	writeFileCodex(t, filepath.Join(codex, "config.toml"), `[mcp_servers.ha]
url = "https://abc.ui.nabu.casa/api/mcp"
bearer_token_env_var = " HA_TOKEN "
env_http_headers = { "X-Extra" = "HA_EXTRA" }
[mcp_servers.local]
command = "npx"
bearer_token_env_var = "IGNORED"
`)
	read := map[string]bool{}
	env := func(k string) (string, bool) {
		read[k] = true
		if k == "CODEX_HOME" {
			return codex, true
		}
		return "", false
	}
	scan := ReadCodex(home, env, nil, "")
	user, ok := layerByKindRoot(scan, platform.CodexLayerUser, "")
	if !ok {
		t.Fatal("no user layer")
	}
	vars := map[string][]string{}
	for _, s := range user.MCP {
		vars[s.ID] = s.TokenEnvVars
	}
	if strings.Join(vars["ha"], ",") != "HA_EXTRA,HA_TOKEN" || len(vars["local"]) != 0 {
		t.Errorf("token env vars %v", vars)
	}
	for _, k := range []string{"HA_TOKEN", "HA_EXTRA"} {
		if read[k] {
			t.Errorf("read the variable %s", k)
		}
	}
}
