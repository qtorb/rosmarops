// Package agentdirs resolves the configuration folders of the agents that
// RosmarOps detects without evaluating them (decision 2026-10-27, agentes
// nuevos, N1), on the Windows layout or, through Layout, on macOS's
// (decision 2026-10-28, macOS, M1a). The adapter, the instructions lister
// and the credential files collector use the same folders, so an agent's
// ai_client, its instruction files and its credentials agree. Existence
// only: nothing here opens a file.
package agentdirs

import (
	"path/filepath"
	"runtime"

	"github.com/qtorb/rosmarops/internal/readscope"
)

// Layout is the folder layout of an operating system. The zero value is
// Windows's, the one the package-level functions use.
type Layout int

const (
	// WindowsLayout: %APPDATA%, %LOCALAPPDATA%.
	WindowsLayout Layout = iota
	// MacOSLayout: ~/Library/Application Support and the agents' own
	// dot folders (LECTURA-101 §2).
	MacOSLayout
	// LinuxLayout: $XDG_CONFIG_HOME or ~/.config, and the agents' own dot
	// folders (BV-165).
	LinuxLayout
)

// Current is this system's layout: macOS's on darwin, Linux's on linux,
// Windows's elsewhere.
func Current() Layout {
	switch runtime.GOOS {
	case "darwin":
		return MacOSLayout
	case "linux":
		return LinuxLayout
	default:
		return WindowsLayout
	}
}

// appSupport is ~/Library/Application Support (macOS).
func appSupport(home string) string {
	return filepath.Join(home, "Library", "Application Support")
}

// xdgConfig is $XDG_CONFIG_HOME or ~/.config (Linux, XDG Base Directory spec).
func xdgConfig(home string, env Env) string {
	if v, ok := lookup(env)("XDG_CONFIG_HOME"); ok && v != "" {
		return v
	}
	return filepath.Join(home, ".config")
}

// configBase is the per-OS base for the VS Code-style config folders:
// %APPDATA% on Windows, ~/Library/Application Support on macOS, and
// $XDG_CONFIG_HOME or ~/.config on Linux.
func (l Layout) configBase(home string, env Env) string {
	switch l {
	case MacOSLayout:
		return appSupport(home)
	case LinuxLayout:
		return xdgConfig(home, env)
	default:
		return appData(home, env)
	}
}

// Product codes (graph.clientDisplayNames).
const (
	Codex            = "codex"
	GrokBuild        = "grok-build"               // BV-140: xAI Grok Build
	Antigravity      = "antigravity"              // BV-140: App and IDE, detected only (decision 2)
	AntigravityCLI   = "antigravity-cli"          // BV-140: the CLI, scored (decision 2)
	CopilotJetBrains = "github-copilot-jetbrains" // BV-140: Copilot in JetBrains, detected only
	GeminiCLI        = "gemini-cli"               // BV-193: Google Gemini CLI, scored (CTO-22 decision 2)
	ClineCLI         = "cline-cli"                // BV-193: the Cline CLI, detected only (CTO-22 decision 3)
	Hermes           = "hermes"
	ClaudeDesktop    = "claude-desktop"
	N8N              = "n8n" // BV-175: detected by its user folder
	MuseCode         = "muse-code"
	Strix            = "strix"
	Shannon          = "shannon"
	// Artex has no folder in the home folder and no marker here: it is
	// found among the repositories of the review, by its go.mod.
	Artex = "artex"
)

// Env reads environment variables; readscope.LookupEnv outside tests.
type Env func(string) (string, bool)

func lookup(env Env) Env {
	if env == nil {
		return readscope.LookupEnv
	}
	return env
}

// isDir reports a folder (os.Stat: a link to a folder counts, as it does
// for the agent).
func isDir(p string) bool {
	info, err := readscope.Stat(p)
	return err == nil && info.IsDir()
}

// exists reports any entry at p (os.Lstat, not followed).
func exists(p string) bool {
	_, err := readscope.Lstat(p)
	return err == nil
}

// varDir is the folder an environment variable names, when it is set and
// is a folder.
func varDir(env Env, name string) (string, bool) {
	if v, ok := lookup(env)(name); ok && v != "" && isDir(v) {
		return v, true
	}
	return "", false
}

// appData is %APPDATA%, or <home>\AppData\Roaming when unset.
func appData(home string, env Env) string {
	if v, ok := lookup(env)("APPDATA"); ok && v != "" {
		return v
	}
	return filepath.Join(home, "AppData", "Roaming")
}

// localAppData is %LOCALAPPDATA%, or <home>\AppData\Local when unset.
func localAppData(home string, env Env) string {
	if v, ok := lookup(env)("LOCALAPPDATA"); ok && v != "" {
		return v
	}
	return filepath.Join(home, "AppData", "Local")
}

// CodexHome is Codex's folder: CODEX_HOME when set and a folder, otherwise
// <home>\.codex (openai/codex, codex-rs/utils/home-dir/src/lib.rs).
func CodexHome(home string, env Env) string {
	if v, ok := varDir(env, "CODEX_HOME"); ok {
		return v
	}
	return filepath.Join(home, ".codex")
}

// GrokHome is Grok Build's folder: GROK_HOME when set and non-empty,
// otherwise <home>\.grok (xai-org/grok-build, xai-dirs/src/lib.rs:33-58).
func GrokHome(home string, env Env) string {
	if v, ok := lookup(env)("GROK_HOME"); ok && v != "" {
		return v
	}
	return filepath.Join(home, ".grok")
}

// HermesHome is Hermes Agent's folder on the Windows layout.
func HermesHome(home string, env Env) string { return WindowsLayout.HermesHome(home, env) }

// HermesHome is Hermes Agent's folder: HERMES_HOME when set and a folder,
// otherwise %LOCALAPPDATA%\hermes on Windows (Hermes docs,
// user-guide/windows-native) and ~/.hermes on macOS
// (hermes_constants.py:55-64 @ 0431192d, _platform_default_hermes_home).
func (l Layout) HermesHome(home string, env Env) string {
	if v, ok := varDir(env, "HERMES_HOME"); ok {
		return v
	}
	// macOS and Linux: ~/.hermes (hermes_constants.py _platform_default_hermes_home,
	// the non-Windows default). Windows: %LOCALAPPDATA%\hermes.
	if l == MacOSLayout || l == LinuxLayout {
		return filepath.Join(home, ".hermes")
	}
	return filepath.Join(localAppData(home, env), "hermes")
}

// AntigravityDir is Antigravity's configuration folder, <home>\.gemini,
// shared by the IDE, the app and its CLI, on both layouts.
func AntigravityDir(home string) string { return filepath.Join(home, ".gemini") }

// AntigravityUserDir is the IDE's VS Code layer on the Windows layout.
func AntigravityUserDir(home string, env Env) string {
	return WindowsLayout.AntigravityUserDir(home, env)
}

// AntigravityUserDir is the IDE's VS Code layer: %APPDATA%\Antigravity\User
// on Windows, ~/Library/Application Support/Antigravity/User on macOS (VS
// Code's convention; no official source, LECTURA-101 §2).
func (l Layout) AntigravityUserDir(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), "Antigravity", "User")
}

// AntigravityCLIDir is the Antigravity CLI's data folder, <home>\.gemini\antigravity-cli
// (CTO-16 Antigravity §1), on both layouts. Its settings.json is the scored
// product's configuration.
func AntigravityCLIDir(home string) string { return filepath.Join(home, ".gemini", "antigravity-cli") }

// AntigravityIDEDataDir is the IDE's data folder, <home>\.gemini\antigravity-ide
// (CTO-16 Antigravity §1); an App/IDE presence signal.
func AntigravityIDEDataDir(home string) string {
	return filepath.Join(home, ".gemini", "antigravity-ide")
}

// AntigravityAppDataDir is the App's data folder, <home>\.gemini\antigravity
// (CTO-16 Antigravity §1); an App presence signal.
func AntigravityAppDataDir(home string) string { return filepath.Join(home, ".gemini", "antigravity") }

// CopilotJetBrainsDir is GitHub Copilot's JetBrains folder: %LOCALAPPDATA%\github-copilot
// on Windows, $XDG_CONFIG_HOME/github-copilot or ~/.config/github-copilot on
// macOS and Linux (CTO-16 Copilot §2). Its intellij subfolder is the JetBrains
// presence signal; RosmarOps does not read it yet (decision 9).
func (l Layout) CopilotJetBrainsDir(home string, env Env) string {
	if l == WindowsLayout {
		return filepath.Join(localAppData(home, env), "github-copilot")
	}
	return filepath.Join(xdgConfig(home, env), "github-copilot")
}

// ClaudeDesktopDir is Claude Desktop's folder on the Windows layout.
func ClaudeDesktopDir(home string, env Env) string { return WindowsLayout.ClaudeDesktopDir(home, env) }

// ClaudeDesktopDir is Claude Desktop's folder: %APPDATA%\Claude on Windows
// (the installer's path; the MSIX one is ClaudeDesktopMSIXDir),
// ~/Library/Application Support/Claude on macOS and $XDG_CONFIG_HOME/Claude
// (~/.config/Claude) on Linux (modelcontextprotocol.io, "Connect to local MCP
// servers", 2026-07-28).
func (l Layout) ClaudeDesktopDir(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), "Claude")
}

// VSCodeUserDir is VS Code's user folder: %APPDATA%\Code\User on Windows,
// ~/Library/Application Support/Code/User on macOS (vscode-docs, "Settings
// file locations"; LECTURA-101 §2).
func (l Layout) VSCodeUserDir(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), "Code", "User")
}

// ClineDir is Cline's settings folder, under VS Code's global storage of its
// extension saoudrizwan.claude-dev (LECTURA-101 §2: the id is Cline's; the
// macOS folder is VS Code's convention). This is the legacy globalStorage
// path; the live data now lives under ClineDataDir (CTO-22 Cline §2).
func (l Layout) ClineDir(home string, env Env) string {
	return filepath.Join(l.VSCodeUserDir(home, env), "globalStorage", "saoudrizwan.claude-dev", "settings")
}

// ClineDataDir is Cline's data folder (CTO-22 Cline §2), shared by the VS Code
// extension and the CLI: CLINE_DATA_DIR, else CLINE_DIR\data, else
// <home>\.cline\data. The same on Windows, macOS and Linux
// (sdk/packages/shared/src/storage/paths.ts:158-191).
func ClineDataDir(home string, env Env) string {
	if v, ok := lookup(env)("CLINE_DATA_DIR"); ok && v != "" {
		return v
	}
	if v, ok := lookup(env)("CLINE_DIR"); ok && v != "" {
		return filepath.Join(v, "data")
	}
	return filepath.Join(home, ".cline", "data")
}

// DocumentsDir is the user's Documents folder, <home>\Documents, the home of
// Cline's legacy documentsClineMcp copy (CTO-22 Cline §2). OneDrive
// redirection is not resolved.
func DocumentsDir(home string) string { return filepath.Join(home, "Documents") }

// ClaudeDesktopMSIXDir is Claude Desktop's MSIX (Microsoft Store and
// enterprise deployment) virtualized folder (CTO-22 Claude Desktop §2):
// %LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc\LocalCache\Roaming\Claude.
// Windows only.
func (l Layout) ClaudeDesktopMSIXDir(home string, env Env) string {
	return filepath.Join(l.ClaudeDesktopMSIXPackageDir(home, env), "LocalCache", "Roaming", "Claude")
}

// ClaudeDesktopMSIXPackageDir is the per-user data folder Windows gives
// Claude Desktop's MSIX package: %LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc.
// Windows only.
func (l Layout) ClaudeDesktopMSIXPackageDir(home string, env Env) string {
	return filepath.Join(localAppData(home, env), "Packages", ClaudeDesktopMSIXFamily)
}

// ClaudeDesktopMSIXFamily is Claude Desktop's MSIX package family name.
const ClaudeDesktopMSIXFamily = "Claude_pzs8sxrjxfjjc"

// ClaudeDesktopInstallDir is where Claude Desktop's installer from the web
// puts the app, one app-<version> folder per version kept:
// %LOCALAPPDATA%\AnthropicClaude. Windows only.
func (l Layout) ClaudeDesktopInstallDir(home string, env Env) string {
	return filepath.Join(localAppData(home, env), "AnthropicClaude")
}

// Present is an agent found on disk: its product, its configuration folder
// (the identity of its ai_client) and the entry that showed it.
type Present struct {
	Product   string
	ConfigDir string
	Marker    string
}

// Detect lists the agents present on the Windows layout.
func Detect(home string, env Env) []Present { return WindowsLayout.Detect(home, env) }

// Detect lists the agents present on layout l, in a fixed order:
//   - Codex: CodexHome\config.toml or CodexHome\auth.json, or the CodexHome
//     folder itself (CTO-16 §1: the session may live in the OS keyring);
//   - Grok Build: GrokHome\config.toml or GrokHome\auth.json (CTO-16 Grok §6);
//   - Antigravity: .gemini\config\mcp_config.json, the folder
//     .gemini\antigravity or the folder AntigravityUserDir; a
//     .gemini folder alone is Gemini CLI's and does not count;
//   - Hermes Agent: HermesHome\config.yaml;
//   - Claude Desktop: <ClaudeDesktopDir>\claude_desktop_config.json;
//   - Continue: the folder ContinueDir.
func (l Layout) Detect(home string, env Env) []Present {
	if home == "" {
		return nil
	}
	var out []Present
	codex := CodexHome(home, env)
	codexMarker := ""
	for _, name := range []string{"config.toml", "auth.json"} {
		if p := filepath.Join(codex, name); exists(p) {
			codexMarker = p
			break
		}
	}
	// CTO-16 §1 (BV-140): the CODEX_HOME folder alone counts, even without
	// config.toml or auth.json — someone who keeps the session in the OS keyring
	// has neither file but is still running Codex.
	if codexMarker == "" && isDir(codex) {
		codexMarker = codex
	}
	if codexMarker != "" {
		out = append(out, Present{Codex, codex, codexMarker})
	}
	// Grok Build (CTO-16 Grok §6): GROK_HOME\config.toml or GROK_HOME\auth.json.
	grok := GrokHome(home, env)
	for _, name := range []string{"config.toml", "auth.json"} {
		if p := filepath.Join(grok, name); exists(p) {
			out = append(out, Present{GrokBuild, grok, p})
			break
		}
	}
	gemini := AntigravityDir(home)
	// Antigravity CLI (scored, decision 2): its own data folder, or the shared
	// ~/.gemini/config it reads (CTO-16 Antigravity §1–§2). ConfigDir is ~/.gemini.
	switch {
	case isDir(AntigravityCLIDir(home)):
		out = append(out, Present{AntigravityCLI, gemini, AntigravityCLIDir(home)})
	case exists(filepath.Join(gemini, "config", "mcp_config.json")):
		out = append(out, Present{AntigravityCLI, gemini, filepath.Join(gemini, "config", "mcp_config.json")})
	}
	// Antigravity App and IDE (detected only, decision 2): their data folders or
	// the IDE's VS Code layer. A .gemini folder alone is Gemini CLI's and does
	// not count.
	switch {
	case isDir(AntigravityAppDataDir(home)):
		out = append(out, Present{Antigravity, gemini, AntigravityAppDataDir(home)})
	case isDir(AntigravityIDEDataDir(home)):
		out = append(out, Present{Antigravity, gemini, AntigravityIDEDataDir(home)})
	case isDir(l.AntigravityUserDir(home, env)):
		out = append(out, Present{Antigravity, gemini, l.AntigravityUserDir(home, env)})
	}
	// Gemini CLI (scored, BV-193 / CTO-22 decision 2): any of its own files in
	// ~/.gemini — settings.json, oauth_creds.json, google_accounts.json,
	// trustedFolders.json, or the tmp folder (storage.ts). All are exclusive to
	// the CLI; ~/.gemini/antigravity-cli/* is Antigravity's and does not count.
	// It can appear alongside Antigravity; ConfigDir is ~/.gemini.
	for _, sig := range []string{"settings.json", "oauth_creds.json", "google_accounts.json", "trustedFolders.json"} {
		if p := filepath.Join(gemini, sig); exists(p) {
			out = append(out, Present{GeminiCLI, gemini, p})
			break
		}
	}
	if !Products(out)[GeminiCLI] {
		if p := filepath.Join(gemini, "tmp"); isDir(p) {
			out = append(out, Present{GeminiCLI, gemini, p})
		}
	}
	// GitHub Copilot in JetBrains (detected only, decision 1): its intellij
	// folder; RosmarOps does not read its approvals yet (decision 9).
	if cj := l.CopilotJetBrainsDir(home, env); isDir(filepath.Join(cj, "intellij")) {
		out = append(out, Present{CopilotJetBrains, cj, filepath.Join(cj, "intellij")})
	}
	hermes := l.HermesHome(home, env)
	if p := filepath.Join(hermes, "config.yaml"); exists(p) {
		out = append(out, Present{Hermes, hermes, p})
	}
	// Claude Desktop: Windows, macOS and, since its Linux beta (v1.17377.1,
	// 2026-06-30), Linux in ~/.config/Claude (BV-277).
	{
		desktop := l.ClaudeDesktopDir(home, env)
		marker := ""
		if p := filepath.Join(desktop, "claude_desktop_config.json"); exists(p) {
			marker = p
		} else if l == WindowsLayout {
			// The MSIX (Store/enterprise) install keeps its config under a
			// virtualized path (CTO-22 Claude Desktop §2). ConfigDir stays the
			// installer folder so both installs are the same ai_client.
			if p := filepath.Join(l.ClaudeDesktopMSIXDir(home, env), "claude_desktop_config.json"); exists(p) {
				marker = p
			}
		}
		if marker != "" {
			out = append(out, Present{ClaudeDesktop, desktop, marker})
		}
	}
	// Cline CLI (detected only, BV-193 / CTO-22 decision 3): the CLI writes
	// ~/.cline/data/settings/global-settings.json (the extension uses
	// globalState.json), so that file is its presence signal. ConfigDir is the
	// shared data folder.
	if data := ClineDataDir(home, env); exists(filepath.Join(data, "settings", "global-settings.json")) {
		out = append(out, Present{ClineCLI, data, filepath.Join(data, "settings", "global-settings.json")})
	}
	// Continue (BV-277): its global folder. Continue is no longer maintained
	// and is detected, not scored.
	if c := ContinueDir(home, env); isDir(c) {
		out = append(out, Present{Continue, c, c})
	}
	// Muse Code: its settings.json or its data folder, both only checked
	// for existence; the data folder holds the sessions and is never
	// opened. On Windows only the settings file counts (see MuseConfigDir).
	if dir := l.MuseConfigDir(home, env); exists(filepath.Join(dir, "settings.json")) {
		out = append(out, Present{MuseCode, dir, filepath.Join(dir, "settings.json")})
	} else if data := l.MuseDataDir(home, env); l != WindowsLayout && isDir(data) {
		out = append(out, Present{MuseCode, dir, data})
	}
	// Strix: the program its installer puts in ~/.strix/bin, the same path
	// on every system (its install.sh), only checked for existence.
	for _, prog := range l.StrixPrograms(home) {
		if exists(prog) {
			out = append(out, Present{Strix, StrixDir(home), prog})
			break
		}
	}
	// Shannon: the ~/.shannon/config.toml its setup writes, on macOS and
	// Linux. On Windows it runs only inside WSL2, which is not read.
	if dir := ShannonDir(home); l != WindowsLayout && exists(filepath.Join(dir, "config.toml")) {
		out = append(out, Present{Shannon, dir, filepath.Join(dir, "config.toml")})
	}
	// n8n (BV-175): its user folder, ~/.n8n on every OS, or $N8N_USER_FOLDER/.n8n.
	if n8n := N8NDir(home, env); isDir(n8n) {
		out = append(out, Present{N8N, n8n, n8n})
	}
	return out
}

// Continue is Continue's product code (BV-277): the VS Code extension
// continue.continue and its CLI share the global folder.
const Continue = "continue"

// ContinueDir is Continue's global folder: CONTINUE_GLOBAL_DIR when it is an
// absolute path, else <home>/.continue, on every system
// (continuedev/continue 5522c6f, core/util/paths.ts:27-36). Continue resolves
// a relative value against its own working folder, which RosmarOps cannot
// know, so a relative value falls back to the default.
func ContinueDir(home string, env Env) string {
	if v, ok := lookup(env)("CONTINUE_GLOBAL_DIR"); ok && filepath.IsAbs(v) {
		return v
	}
	return filepath.Join(home, ".continue")
}

// N8NDir is n8n's user folder: $N8N_USER_FOLDER/.n8n when the variable is set
// (n8n appends .n8n to it), else ~/.n8n. The same on Windows, macOS and Linux
// (BV-175). Existence is checked by the caller; nothing here opens a file.
func N8NDir(home string, env Env) string {
	if v, ok := lookup(env)("N8N_USER_FOLDER"); ok && v != "" {
		return filepath.Join(v, ".n8n")
	}
	return filepath.Join(home, ".n8n")
}

// Products is the set of products in present.
func Products(present []Present) map[string]bool {
	out := map[string]bool{}
	for _, p := range present {
		out[p.Product] = true
	}
	return out
}

// OrcaUserData is the Orca desktop app's Electron userData folder, named
// after its product name "Orca" (stablyai/orca v1.4.266,
// config/electron-builder.config.cjs:269): %APPDATA%\Orca, ~/Library/
// Application Support/Orca, or $XDG_CONFIG_HOME/Orca (CTO-76 §1).
func (l Layout) OrcaUserData(home string, env Env) string {
	return filepath.Join(l.configBase(home, env), "Orca")
}

// Product codes of the OpenCode family (BV-276): OpenCode and Kilo Code, a
// fork of OpenCode's code that keeps its configuration model.
const (
	OpenCode = "opencode"
	KiloCode = "kilo-code"
)

// xdgConfigAll is $XDG_CONFIG_HOME, else <home>/.config, on every system:
// OpenCode and Kilo Code resolve their global folder with xdg-basedir,
// also on Windows and macOS (anomalyco/opencode v1.19.6,
// packages/core/src/global.ts:3,13).
func xdgConfigAll(home string, env Env) string {
	if v, ok := lookup(env)("XDG_CONFIG_HOME"); ok && v != "" {
		return v
	}
	return filepath.Join(home, ".config")
}

// OpenCodeDir is OpenCode's global configuration folder: OPENCODE_CONFIG_DIR
// when it is set, else <xdg config>/opencode (anomalyco/opencode v2.5.0,
// packages/util/src/global.ts:78-80).
func OpenCodeDir(home string, env Env) string {
	if v, ok := lookup(env)("OPENCODE_CONFIG_DIR"); ok && v != "" {
		return v
	}
	return filepath.Join(xdgConfigAll(home, env), "opencode")
}

// KiloDir is Kilo Code's global configuration folder: <xdg config>/kilo
// (Kilo-Org/kilocode v7.8.32, packages/core/src/global.ts:12,24).
func KiloDir(home string, env Env) string {
	return filepath.Join(xdgConfigAll(home, env), "kilo")
}

// OpenCodeManagedDir is the folder an administrator puts the managed
// configuration of the OpenCode family in, for name opencode or kilo
// (config/managed.ts:20-29): /etc/<name> (Linux), /Library/Application
// Support/<name> (macOS), %ProgramData%\<name> (Windows).
func (l Layout) OpenCodeManagedDir(name string, env Env) string {
	switch l {
	case MacOSLayout:
		return filepath.Join("/Library", "Application Support", name)
	case LinuxLayout:
		return filepath.Join("/etc", name)
	}
	pd := `C:\ProgramData`
	if v, ok := lookup(env)("ProgramData"); ok && v != "" {
		pd = v
	}
	return filepath.Join(pd, name)
}

// MuseConfigDir is Muse Code's configuration folder: $XDG_CONFIG_HOME/muse,
// else <home>/.config/muse, on macOS and Linux (its documentation, page
// configuration, «The settings file», Muse Code 1.5.5). Its documentation
// gives no Windows path; <home>\.config\muse is an assumption, so on Windows
// the folder is only used to detect the agent and XDG_CONFIG_HOME is ignored.
func (l Layout) MuseConfigDir(home string, env Env) string {
	if l == WindowsLayout {
		return filepath.Join(home, ".config", "muse")
	}
	return filepath.Join(xdgConfigAll(home, env), "muse")
}

// MuseDataDir is Muse Code's data folder: $XDG_DATA_HOME/muse, else
// <home>/.local/share/muse (its documentation, page cloud-providers). It
// holds the sessions: RosmarOps only checks that it exists.
func (l Layout) MuseDataDir(home string, env Env) string {
	if v, ok := lookup(env)("XDG_DATA_HOME"); ok && v != "" && l != WindowsLayout {
		return filepath.Join(v, "muse")
	}
	return filepath.Join(home, ".local", "share", "muse")
}

// StrixDir is Strix's folder, <home>/.strix on every system: its program
// (bin/strix), its settings (cli-config.json) and its account files
// (Strix's code, Path.home() / ".strix", usestrix/strix at 0477eb6).
func StrixDir(home string) string { return filepath.Join(home, ".strix") }

// StrixPrograms are the paths of Strix's program, any of which marks it
// present: bin/strix, and on Windows also bin/strix.exe.
func (l Layout) StrixPrograms(home string) []string {
	bin := filepath.Join(StrixDir(home), "bin")
	if l == WindowsLayout {
		return []string{filepath.Join(bin, "strix"), filepath.Join(bin, "strix.exe")}
	}
	return []string{filepath.Join(bin, "strix")}
}

// ShannonDir is Shannon's folder, <home>/.shannon (KeygraphHQ/shannon at
// 3bee258, docs/configuration.md). Shannon runs on macOS and Linux; on
// Windows only inside WSL2, so the folder is never looked for there.
func ShannonDir(home string) string { return filepath.Join(home, ".shannon") }
