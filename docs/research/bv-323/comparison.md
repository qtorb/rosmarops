# Clean installs on macOS and Linux, against the paths RosmarOps looks for

Block 279, BV-323, point 2. This is a measurement only: no path in RosmarOps changes here.

- **Run:** measure-clean-installs, job `measure-unix`, [run 46442544849](https://github.com/qtorb/rosmarops/actions/runs/46442544849), on 30-11-2026.
- **Runners:** macos-latest (home `/Users/runner`, npm prefix `/opt/homebrew`) and ubuntu-24.04 (home `/home/runner`, npm prefix `/usr/local`).
- **Each install:** `npm install -g <package>`, on its own clean runner. Nothing is run after it: no login, no launch.
- **The lists:** `<agent>-<os>.added.txt` holds what the install added, and `<agent>-<os>.summary.txt` holds the package version, the npm prefix and whether the command is on PATH.

The lists hold names only, from `find`, which never opens a file. They cover:
- the home folder, without the runner's work folder, `node_modules`, `.git`, `.npm`, `~/Library/Caches`, `~/Library/Logs` and `~/.cache/pip`;
- the system folder for managed settings: `/etc` on Linux and `/Library/Application Support` on macOS, each to three levels.

Noise left out of the tables below:
- **macOS:** `~/Library/Biome/…` and `~/Library/Metadata/CoreSpotlight/…`, written by the system during the run, in every job alike.
- **Ubuntu, Gemini CLI:** `~/.cache/node-gyp/…`, node-gyp's build headers for a native dependency. It is not Gemini CLI's own folder.

## Packages

| Agent | Package | macOS | Linux |
|---|---|---|---|
| Claude Code | `@anthropic-ai/claude-code` | 2.1.332 | 2.1.332 |
| Codex | `@openai/codex` | 0.172.0 | 0.172.0 |
| Gemini CLI | `@google/gemini-cli` | 0.71.1 | 0.71.1 |
| OpenCode | `opencode-ai` | 1.19.6 | 1.19.6 |
| Kilo Code | `@kilocode/cli` | 7.8.40 | 7.8.40 |

## Per agent and system

Paths are written relative to the home folder (`~`). Each table has three rows:
- **Match:** paths the install left that RosmarOps also looks for.
- **Looked for, not there:** paths RosmarOps looks for that the install did not leave.
- **There, not looked for:** paths the install left that RosmarOps does not look for.

### Claude Code: macOS and Linux (the same)
| | |
|---|---|
| Match | none |
| Looked for, not there | `~/.claude/settings.json`, `~/.claude/settings.local.json`, `~/.claude.json`, `~/.claude/.credentials.json`, `~/.claude/plugins/`; managed: `/Library/Application Support/ClaudeCode/managed-settings.json` and `managed-mcp.json` (macOS), `/etc/claude-code/…` (Linux) |
| There, not looked for | none: the install leaves nothing in the home folder or the system folder |

### Codex: macOS and Linux (the same)
| | |
|---|---|
| Match | none |
| Looked for, not there | `~/.codex/` (the folder alone counts), `~/.codex/config.toml`, `auth.json`, `.credentials.json`, `rules/`, `computer-use/config.toml`; `/etc/codex/requirements.toml` |
| There, not looked for | none |

### Gemini CLI: macOS and Linux (the same)
| | |
|---|---|
| Match | none |
| Looked for, not there | `~/.gemini/settings.json`, `oauth_creds.json`, `google_accounts.json`, `trustedFolders.json`, `tmp/`, `mcp-oauth-tokens.json`, `a2a-oauth-tokens.json`, `gemini-credentials.json`, `.env`; system: `/Library/Application Support/GeminiCli/settings.json` and `system-defaults.json` (macOS), `/etc/gemini-cli/…` (Linux) |
| There, not looked for | none of its own (Linux: `~/.cache/node-gyp/`, see above) |

### OpenCode: macOS and Linux (the same, in XDG folders on both)
| | |
|---|---|
| Match | `~/.config/opencode/`: the folder RosmarOps looks in (`agentdirs.OpenCodeDir`), left **empty** by the install |
| Looked for, not there | `~/.config/opencode/config.json`, `opencode.json`, `opencode.jsonc`; managed: `/Library/Application Support/opencode/…` (macOS), `/etc/opencode/…` (Linux) |
| There, not looked for | `~/.cache/opencode/bin/`, `~/.local/share/opencode/` with `log/` and `repos/`, `~/.local/state/opencode/` |

### Kilo Code: macOS and Linux (the same, in XDG folders on both)
| | |
|---|---|
| Match | `~/.config/kilo/`: the folder RosmarOps looks in (`agentdirs.KiloDir`), left **empty** by the install |
| Looked for, not there | `~/.config/kilo/config.json`, `kilo.json`, `kilo.jsonc`, `opencode.json`, `opencode.jsonc`; managed: `/Library/Application Support/kilo/…` (macOS), `/etc/kilo/…` (Linux) |
| There, not looked for | `~/.cache/kilo/bin/`, `~/.local/share/kilo/` with `log/` and `repos/`, `~/.local/state/kilo/` |

## What this says, and what it does not
- **An install alone leaves no configuration file.** No package wrote one, so after a clean install with no login and no launch, RosmarOps finds none of the five agents. This agrees with what RosmarOps looks for: no file means nothing to read.
- **OpenCode and Kilo Code on macOS.** Their `postinstall` creates the XDG folders under `~` on macOS too, not under `~/Library/Application Support`. This agrees with `agentdirs.xdgConfigAll`, which RosmarOps uses on every system for these two.
- **The data folders.** `~/.local/share/opencode` and `~/.local/share/kilo` are the data folders that hold the session database and `auth.json` after a login. RosmarOps never opens them, on purpose (`adapters/windows/opencode.go:21-24`). They are listed here and not changed.
- **What this run cannot show:**
  - what an agent writes on first launch or login;
  - the managed folders, which an administrator creates;
  - the other seven agents. Their installers on macOS and Linux are not npm packages (BV-321 §3).
