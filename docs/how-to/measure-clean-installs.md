# Measure what an agent's clean install leaves

`.github/workflows/measure-clean-installs.yml` installs agents on clean GitHub runners and records the names of the files and folders each install adds. It records names and paths only: nothing is opened, nobody logs in and no agent is launched. Use it to check that the folders RosmarOps looks for are the ones a real install uses.

## Run it

1. In the Actions tab, open «measure-clean-installs» and choose «Run workflow».
2. Pick the systems:
   - **`windows`:** the nine scored agents with their official Windows installers, on windows-latest.
   - **`unix`:** the five agents with an npm package for macOS and Linux (Claude Code, Codex, Gemini CLI, OpenCode as `opencode-ai`, and Kilo Code as `@kilocode/cli`), on macos-latest and ubuntu-24.04.
   - **`all`:** both.
3. Each agent and system runs on its own clean runner and uploads an artifact `clean-install-<agent>` (Windows) or `clean-install-<agent>-<os>` (macOS and Linux). Each artifact holds:
   - `before.txt` / `after.txt`: on Windows only. The macOS and Linux job keeps only `after.txt`;
   - `added.txt`: the paths the install added;
   - `summary.txt`: the package version, the npm prefix, and whether the agent's command is on PATH.

A job fails when the install leaves no command on PATH (macOS and Linux) or not its expected file (Windows). The other jobs go on.

## What the macOS and Linux job lists

It runs `find` and never opens a file. It lists:
- the home folder, without the runner's work folder, `node_modules`, `.git`, `.npm`, `~/Library/Caches`, `~/Library/Logs` and `~/.cache/pip`;
- the system folder where RosmarOps reads managed settings: `/etc` on Linux and `/Library/Application Support` on macOS, each three levels deep.

On macOS, the system writes under `~/Library/Biome` and `~/Library/Metadata/CoreSpotlight` during every job. Those lines are noise, not the agent's.

## Compare the lists with RosmarOps

For each agent and system, put three things side by side:
- the paths in `added.txt`;
- the folders `internal/agentdirs` resolves for that system's layout;
- the files each reader in `adapters/windows` opens there (the readers run on every system).

List:
- the paths that match;
- those RosmarOps looks for and the install did not leave;
- those the install left and RosmarOps does not look for.

The comparison of 30-11-2026 is in `docs/research/bv-323/comparison.md`, with the lists next to it. Change no path from a measurement alone: whoever owns the product decides.

## Limits

- **First use.** What an agent writes only on first launch or login never appears.
- **Desktop apps.** Grok Build (ex Cursor), Claude Desktop and VS Code are not installed on macOS and Linux.
- **Other installers.** Agents whose only macOS or Linux installer is a script (Grok Build CLI, Antigravity CLI, Hermes Agent) are not in the job.
