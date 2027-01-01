# RosmarOps

**See what your AI agents can do on your computer without asking you, and how one agent can change another.**

Free and open source (AGPL-3.0). It runs on your computer and reads your settings. It changes one only when you ask, after showing you the change. Nothing leaves your computer unless you approve it first. Each agent it evaluates gets an Agent Posture Score out of 100.

RosmarOps also measures, in public, how much control products that put AI agents to work give you: seven yes-or-no criteria, each answer with its source, and each vendor notified 14 days before publishing. See the [Control Baseline](https://rosmarops.com/observatory/control-baseline/).

[![The RosmarOps report: a score per agent, the first thing to change and how much the score improves if you do](https://rosmarops.com/assets/sample/sample-desktop.en.png)](https://rosmarops.com/sample-report/)

*The [sample report](https://rosmarops.com/sample-report/), made with example data.*

RosmarOps reads the configuration of the AI agents on your Windows, Mac or Linux computer, your repositories and your local credentials. It scores sixteen agents today: Claude Code, Grok Build, Cline, GitHub Copilot, Codex, Grok Build CLI, Antigravity CLI, Gemini CLI, Hermes Agent, OpenCode, Kilo Code, Claude Desktop, Strix, ARTEX and, on macOS and Linux, Muse Code and Shannon. It also detects Antigravity (the app), GitHub Copilot for JetBrains, Cline CLI, Continue, n8n and, on Windows, Muse Code, without scoring them.

It tells you, with evidence:

- which keys each agent can read without asking you;
- whether it can send them out, and who decides that: you, another AI model, or nobody;
- which agents can rewrite another agent's configuration or instructions;
- which keys are saved in git.

You get a visual report with a score per agent, the first thing to do with the exact setting to change, and a table of how each agent works: who decides what it does (nobody, another AI model, or you) and how far it reaches. It reads your configuration and never changes anything on its own: it only changes an agent setting when you press «Fix it», and you can undo it.

How each agent behaves out of the box, version by version, is tracked in the [RosmarOps Observatory](https://rosmarops.com/observatory/). How findings and scores are worked out: [Methodology](https://rosmarops.com/methodology/).

---

## Install and run (Windows)

1. Download `rosmarops.exe` from the [latest release](https://github.com/qtorb/rosmarops/releases/latest).
2. Optional, recommended: check it (see [Check the download](#check-the-download)).
3. Double-click `rosmarops.exe` and press «Review now» in its start window ([how to](docs/how-to/use-the-start-window.md)). It finds your projects on its own; if it finds none, it asks you to choose the folder where you keep them. Nothing is reviewed until you press it.
4. The report opens in your browser when it finishes (usually within 5 minutes; with many projects, up to 20), in your Windows language, with links to the other languages.

Run it again after you change something: the report remembers the previous run and tells you which findings are new, still there or no longer observed, which agents or MCP servers are new, and which MCP servers now point somewhere else.

To run it every week without thinking about it, the report gives you the exact command to schedule a review every Friday at 09:00 (or your agent can run it for you). RosmarOps does not create the task itself. When the scheduled review finishes, Windows shows a notification; if notifications are turned off, the report opens in your browser.

## Install and run with Homebrew (macOS and Linux)

    brew install qtorb/rosmarops/rosmarops
    rosmarops

Homebrew builds RosmarOps on your computer from the source code of the release, so macOS does not show its warning for downloaded programs. Because it is built on your computer, its SHA-256 is not the one in SHA256SUMS.txt: Homebrew checks the SHA-256 of the source code instead.

To update: `brew upgrade rosmarops`. The first run after an update asks you to confirm that RosmarOps changed.

## Install and run (macOS, preview)

1. Download `rosmarops-macos-apple-silicon` (Mac with Apple silicon: M1, M2, M3, M4) or `rosmarops-macos-intel` (Mac with Intel) from the [latest release](https://github.com/qtorb/rosmarops/releases/latest). Not sure? Apple menu > About This Mac: «Chip» means Apple silicon, «Processor» means Intel.
2. Check it (see [Check the download](#check-the-download)).
3. In Terminal, in the folder where you saved it:

       chmod +x rosmarops-macos-apple-silicon
       xattr -d com.apple.quarantine rosmarops-macos-apple-silicon
       ./rosmarops-macos-apple-silicon

4. The report opens in your browser when it finishes.

The macOS version is a preview. The report lists what it does not check yet on macOS; none of that counts as clean. It is not signed or notarised by Apple: the `xattr` command removes the warning macOS shows for downloaded programs.

## Install and run (Linux)

1. Download `rosmarops-linux-amd64` (x86-64, also for WSL) or `rosmarops-linux-arm64` (ARM, for example a Raspberry Pi) from the [latest release](https://github.com/qtorb/rosmarops/releases/latest).
2. Check it (see [Check the download](#check-the-download)).
3. In a terminal, in the folder where you saved it:

       chmod +x rosmarops-linux-amd64
       ./rosmarops-linux-amd64

4. The report opens in your browser when it finishes.

The report lists what RosmarOps does not check yet on Linux: scheduled tasks other than the weekly review (cron, systemd timers), antivirus exclusions, shell startup files and Python packages against the threat data. None of that counts as clean.

Where RosmarOps looks for each agent's configuration on macOS and Linux is checked against real installs: see [how to measure clean installs](docs/how-to/measure-clean-installs.md).

## Check the download

Each release has a `SHA256SUMS.txt` file and a GitHub artifact attestation:

```
gh attestation verify rosmarops.exe --repo qtorb/rosmarops
```

```
# macOS and Linux
shasum -a 256 -c --ignore-missing SHA256SUMS.txt
gh attestation verify rosmarops-macos-apple-silicon --repo qtorb/rosmarops
```

On Linux, `sha256sum -c --ignore-missing SHA256SUMS.txt` works too.

The program is not signed with a code-signing certificate yet, so Windows SmartScreen may warn you the first time you open it. Check the attestation and the checksum first: they are how you know it is the build from this repository. Then choose «More info» and «Run anyway».

## Build it yourself

Requires Go 1.22 or later.

```
git clone https://github.com/qtorb/rosmarops.git
cd rosmarops
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o rosmarops.exe ./cmd/rosmarops
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o rosmarops-macos-apple-silicon ./cmd/rosmarops
CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -o rosmarops-macos-intel ./cmd/rosmarops
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o rosmarops-linux-amd64 ./cmd/rosmarops
```

To reproduce the released `rosmarops.exe` exactly, check out the release tag in a clean git clone and, with Go 1.24.7, first write the Windows icon and version, then build, passing the version without the «v» (for v0.7.3: `GOTOOLCHAIN=go1.24.7 go run ./tools/winres -version 0.7.3`, then `GOTOOLCHAIN=go1.24.7 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-X main.version=0.7.3" -o rosmarops.exe ./cmd/rosmarops`). Releases before v0.7.3 need only the second command. Its SHA-256 matches the one in `SHA256SUMS.txt`.

---

## What it reads

`~` is your home folder; `<repo>` is each of your projects.

| Agent or source | What RosmarOps reads |
|---|---|
| Claude Code | `~/.claude/settings.json`, `~/.claude.json`, each project's `.claude/settings.json`, `.claude/settings.local.json` and `.mcp.json`, the managed settings, `CLAUDE.md`, `CLAUDE.local.md` and `.claude/rules`, and its skills |
| Grok Build | `~/.cursor` and each project's `.cursor`: permissions, sandbox (including its network policy), CLI settings (including its run mode and sandbox mode), hooks, MCP servers, rules and skills; the names of the team hooks in `~/.cursor/managed/team_<id>/hooks/`, never their content |
| Cline | Its global state and MCP settings (in `~/.cline` and in VS Code), each project's `.clinerules` and `.cline` hooks and skills, and the keys in its `secrets.json` |
| GitHub Copilot | VS Code's user and project `settings.json` and `mcp.json`, Copilot's own `config.json` and `mcp-config.json`, and its skills (`~/.copilot/skills`, `<repo>/.github/skills`) |
| Codex | `config.toml` in `~/.codex` (or `CODEX_HOME`) and in each project's `.codex`, its profiles, the managed `requirements.toml` on Windows, `AGENTS.md`, and the keys in its `auth.json` |
| Grok Build CLI | `config.toml`, `managed_config.toml`, `requirements.toml`, `trusted_folders.toml`, `sandbox.toml` and `hooks/*.json` in `~/.grok` (or `GROK_HOME`); on macOS and Linux, `managed_config.toml` and `requirements.toml` in `/etc/grok`; each project's `.grok/config.toml`, `.grok/sandbox.toml` and `.grok/hooks/*.json`; and the keys in its `auth.json` and `mcp_credentials.json` |
| Antigravity CLI | Its settings in `~/.gemini/antigravity-cli`, its MCP servers and hooks (`~/.gemini/config` and each project's `.agents`), `GEMINI.md`, `.agents/rules` and its skills |
| Gemini CLI | `~/.gemini/settings.json`, `system-defaults.json`, `trustedFolders.json`, each project's `.gemini/settings.json`, `GEMINI.md`, its skills and the keys in its `oauth_creds.json` |
| OpenCode | `opencode.json`/`.jsonc` in `~/.config/opencode` (or `XDG_CONFIG_HOME`, or `OPENCODE_CONFIG_DIR`), `opencode.json(c)` and `.opencode/` in each project and the folders above it, and the managed `opencode.json(c)` (`/etc/opencode`, `/Library/Application Support/opencode`, `%ProgramData%\opencode`): its permissions and MCP servers; whether the desktop app's browser profile folder exists, never its content. Never its database or `auth.json` |
| Kilo Code | `kilo.json(c)`, `opencode.json(c)` and `config.json` in `~/.config/kilo`, each project's `kilo.json(c)`/`opencode.json(c)` and `.kilocode/`, `.kilo/`, and the managed ones (`/etc/kilo` and equivalents): its permissions and MCP servers; also its legacy `mcp.json` in the project and the VS Code extension's `mcp_settings.json`. Never its database or `auth.json` |
| Hermes Agent | `config.yaml` and its profiles in `~/.hermes` (on Windows, `%LOCALAPPDATA%\hermes`), MCP servers, the keys in its `.env` and `auth.json`, its skills, and its instruction files (including `SOUL.md`) |
| Claude Desktop | `claude_desktop_config.json` in `%APPDATA%\Claude` (and the Microsoft Store copy), `~/Library/Application Support/Claude` or `~/.config/Claude`: its MCP servers; the names of its desktop extensions in `Claude Extensions Settings`, never their files; and its managed policy (`HKLM`/`HKCU\SOFTWARE\Policies\Claude`, `/Library/Managed Preferences/com.anthropic.claudefordesktop.plist`, `/etc/claude-desktop/managed-settings.json`). Never its databases. Also the version of the installed app, from the name of its folder, from Windows' list of installed apps, or from the app's `Info.plist` on a Mac; never anything else inside the app |
| Muse Code (macOS and Linux) | `settings.json` in `~/.config/muse` (or `XDG_CONFIG_HOME`): its permission profile, its web search and web fetch switches, its MCP servers, and whether it has hooks; whether each project has `.muse/hooks.json` and `.mcp.json`; the first of `AGENTS.md`, `CLAUDE.md`, `.agents/AGENTS.md` and `.claude/CLAUDE.md`, and its skills (`~/.config/muse/skills`, `~/.claude/skills`, `~/.codex/skills`, `.agents/skills`, `.claude/skills`, `.codex/skills`). Never its sessions (`~/.local/share/muse`), its memory (`.agents/memory`) or the Keychain. On Windows only that `%USERPROFILE%\.config\muse\settings.json` exists |
| Strix | `~/.strix/bin/strix`, or `strix.exe` on Windows (to detect it), and `~/.strix/cli-config.json`: which credential keys its `env` block holds (names only, never a value), `STRIX_ACTION_APPROVALS` and `STRIX_TELEMETRY`; whether `platform-auth.json` holds its token and whether `subscription-auth.json` exists. Never `mcp-servers.json` or `strix_runs/` |
| Shannon (macOS and Linux) | `~/.shannon/config.toml`: only the names of its sections and keys (`[anthropic]`, `[openai]`, `[xai]`, `[bedrock]`, `[provider]`), never a value. Never its workspaces, `configs/`, a repository's `.shannon/` or its plugin; nothing on Windows, where it runs in WSL2 |
| ARTEX | `go.mod` at the root of each repository, to recognise a clone of ARTEX by its module (`github.com/Autumn-27/artex`), and the clone's `.env`: which of its credential keys have a value (names only, never a value), `ARTEX_SANDBOX` and `ARTEX_UNTRUSTED_BOUNDARY`, whether `ARTEX_BIND_ADDR` is this computer, every interface or another address (never the address), and whether extra folders are set for its tasks (never which). Never its PostgreSQL database, its `keys/`, `data/` or `skills/` folders, or an install that only uses Docker without a cloned repository |
| Detected agents | Antigravity (the app), GitHub Copilot for JetBrains, Cline CLI, Continue and n8n: only that they are installed, and for Continue its MCP servers (`~/.continue/config.yaml` or `config.json`, and each project's `.continue/mcpServers`); never its `permissions.yaml` |
| Shared files | `AGENTS.md` in each project, and the skills in `~/.agents/skills` and `<repo>/.agents/skills`, which several agents load |
| Credentials | `.env` files in your repositories, MCP `env` and `headers` blocks, agent settings and common credential files (npm, AWS, GitHub CLI, git, Railway, Supabase) |
| Repositories | Keys in tracked files and in git history, hooks, workflows |
| Windows | The list of scheduled tasks and Windows Defender's exclusions, to tell you when a new one appears, and whether Windows allows notifications |

From those same files, RosmarOps also tells you what Claude Code, Gemini CLI and Codex send to the company that makes them (usage statistics and error reports), whether it is on, and how to turn it off. It reads this only in the agent's settings files.

## What it sends, only with your permission

- **Your results, if you connect this computer to your space.** It sends only your results, encrypted, only to app.rosmarops.com, after each check. You can disconnect at any time.
- **A problem list, if you press «Send».** When RosmarOps runs into a problem, it asks you whether to send it. The list carries error codes, the version and the system, never your files, paths, names or keys. You can tick «Send the next ones without asking», and untick it with `rosmarops problems ask`.
- **Usage statistics, if you turn them on.** At the end of a check from a terminal, RosmarOps asks once whether to send a short summary after each check: version, system, the agents found, score, class and finding codes. Never paths, names, keys or the content of your settings. Turn them off with `rosmarops usage off`. What is sent and what is kept: [docs/usage-statistics.md](docs/usage-statistics.md).

Every send is listed in rosmarops-sends.log, in the data subfolder of your reports folder (on Windows, %USERPROFILE%\.rosmarops\reports\data\rosmarops-sends.log).

## On a computer your company manages

A company can install RosmarOps with a device manager such as Fleet and read a short summary of each review: counts and codes, never your files, paths, keys or project names. Its configuration cannot hide findings from you, and your report shows exactly what the company reads. See [docs/company.md](docs/company.md).

## What it does not see

- What an agent does while it runs. RosmarOps reads configuration at rest.
- Settings that live only inside an app's database or on a vendor's servers (for example, the mode you pick in Grok Build's settings), and anything you set only in one terminal session. The report states what it assumes in those cases.
- A usage-statistics or error-report switch that you set only as an environment variable of your system, outside the agent's settings files. RosmarOps reads those switches only in the settings files.
- Whether a key in git was actually pushed to a public place.
- Whether a key you declared rotated was really revoked at the provider. RosmarOps records your statement and says so. After you change a key saved in git, run `rosmarops findings` and mark its finding «I have changed it». If you mark a key by mistake, remove its entry from `allow_list.rotated_credentials` in `~/.rosmarops/config.json`.
- What is inside an installed app. For Claude Desktop, RosmarOps reads only the version, and knows only the versions in its catalog. It does not see whether a part of the app ever ran or what it sent.

Whatever it could not read is listed in the report and never counted as clean.

---

## Trust

RosmarOps reads broad parts of your computer, which is the same shape malware has. So every claim is something you can check:

- network only with your permission, and only to app.rosmarops.com: your encrypted results, if you connect your space, the problem list, if you press «Send», and usage statistics, if you turn them on;
- writes only inside `~/.rosmarops/` and its reports folder;
- secrets never shown in full. The preview must be: first 4 chars + ` ... ` + last 4 chars of the matched value; for a wallet recovery phrase, no characters at all, only the number of words. Never the full value. Never the middle. Tested;
- it never sends anything you haven't approved, and there is no option that sends by default.

Each claim, and how to check it: [`docs/trust-model.md`](docs/trust-model.md).

---

## License

[AGPL-3.0](LICENSE). If you modify RosmarOps and run it as a service, you must publish your changes under the same license.

## Security issues

See [`SECURITY.md`](SECURITY.md).
