# 0069. An agent that trusts the home, Downloads or Desktop folder

Date: 2026-12-15

## Context

Claude Code, Gemini CLI, Grok Build and Codex each keep a list of folders the person trusts. A session opened in a trusted folder loads the instruction files and the settings it finds there, and its tools reach everything inside it. When the person has trusted the home folder, Downloads or Desktop as a whole, a session opened there reaches all their personal files, and loads any instruction file that is in the folder, one downloaded from the web included. Someone who slips hidden instructions to the agent, in a web page, an issue or a file it reads, then starts with that reach.

RosmarOps already reads these lists to know which project settings are in force:

- Claude Code: the `projects` entries of `~/.claude.json` with `hasTrustDialogAccepted`, and `permissions.additionalDirectories` in the settings files;
- Gemini CLI: `~/.gemini/trustedFolders.json`, with `TRUST_FOLDER`, `TRUST_PARENT` or `DO_NOT_TRUST` per path;
- Grok Build: `~/.grok/trusted_folders.toml`, `[folders."<path>"] trusted = true`;
- Codex: `[projects."<path>"] trust_level` in `CODEX_HOME/config.toml`.

## Decision

Signed by Albert: the proposal of 2026-12-12 (vigil `docs/research/2026-12-12-propuesta-carpeta-personal-confianza.md`) and its texts in English and Spanish. Built in BV-391.

- **The rule `home_folder_trusted`.** One finding per agent and folder when the home folder, Downloads or Desktop is on that agent's list: a Claude Code project entry accepted in the trust dialog, a Claude Code `additionalDirectories` folder in force, the folder a Gemini CLI entry trusts, a Grok Build trusted folder, or a Codex project with `trust_level = "trusted"`. Only the folder itself counts: a project folder inside the home folder does not fire. Folder trust switched off in Gemini CLI or Grok Build (every folder trusted) is a different situation, not reported by this rule.
- **What it reads.** Only the lists above, which the review already reads, and on Linux `~/.config/user-dirs.dirs` (a regular file of at most 64 KB), where the desktop names the Downloads and Desktop folders (`XDG_DOWNLOAD_DIR`, `XDG_DESKTOP_DIR`, `"$HOME/..."` or an absolute path). Without that file, or without a key in it, the folders are `~/Downloads` and `~/Desktop`.
- **Finding the folders** (`internal/knownfolders`). The home folder is the one the review already uses. On Windows, Downloads and Desktop come from `SHGetKnownFolderPath` (`FOLDERID_Downloads`, `FOLDERID_Desktop`), which follows the person's moves to OneDrive or another drive, loaded from the system folder as the ProgramData lookup is; never from the environment. On macOS they are `~/Downloads` and `~/Desktop`.
- **What it does not read.** Nothing inside those folders is listed or opened. The comparison resolves links with `filepath.EvalSymlinks`, which only asks the file system about each element of the path. A trust test parses `internal/knownfolders` and fails if it calls anything of `os` other than `Lstat`, and `Open` in the one function that opens `user-dirs.dirs`, or anything that walks or globs; another feeds the report files inside the trusted folders and checks that no output carries their names.
- **Comparison.** Separators as `/`, no trailing separator, links resolved, and case folded on Windows and macOS (whose file systems ignore it by default), not on Linux. When two folders are the same (a Desktop set to the home folder), the home folder wins and only one finding is made.
- **`additionalDirectories`.** Resolved as the review already resolves them for the agent's working folders: `~/` and `~\` against the home folder, an absolute path as it is, any other relative to the project of a project or local settings file. A folder in a project that is not trusted is not in force and does not fire.
- **A bare `~`.** A bare `~` in Claude Code's additionalDirectories is not resolved to the home folder: Claude Code's documentation does not say how it reads it (checked on 15-12-2026: settings-reference, permissions, settings, cli-reference). Not verified, left as before. Pages read: <https://code.claude.com/docs/en/settings-reference.md>, <https://code.claude.com/docs/en/permissions.md>, <https://code.claude.com/docs/en/settings.md>, <https://code.claude.com/docs/en/cli-reference.md>. A test fixes this behaviour (`"~"` alone does not fire), so that changing it is a visible decision.
- **Gemini CLI's trust, corrected.** The review now decides a Gemini CLI folder as Gemini CLI's `isPathTrusted` does (`packages/core/src/utils/trust.ts`): the entry that decides is the longest one whose effective folder is the folder or holds it; the effective folder is the entry's parent for `TRUST_PARENT` and the entry itself otherwise; `TRUST_FOLDER` and `TRUST_PARENT` trust that folder and everything inside it, `DO_NOT_TRUST` does not. Before, `TRUST_FOLDER` trusted only the exact folder, `TRUST_PARENT` the entry and below instead of its parent, and `DO_NOT_TRUST` never won over a shorter trusting entry. This also changes which Gemini CLI project settings the graph takes as in force. Gemini CLI resolves links on both sides; at rest the entries are compared as written.
- **Level and weight.** Yellow: RosmarOps reads only the list, never the folder, so it cannot know what the folder holds. Weight 0 (shown, not counted): no weight was signed for this rule, so the index stays at version 9 and no score or band changes; a weight is a later decision. It is in the «agent configuration» group of the index and the «agent» family of the report.
- **Texts**, signed, in English and Spanish, with the same pattern of keys as `wallet_reachable`: `finding.home_folder_trusted.title`, `.what` and `.why` with their `.multi` forms, `findings.when.home_folder_trusted`, `html.headline.home_folder_trusted` and its `.multi`, `html.meaning.home_folder_trusted`, `html.fix.home_folder_trusted`, and the labels of `{folder}`: `folder.home`, `folder.downloads`, `folder.desktop`. Two agents or more that trust the same folder share one row, with the agents joined.
- **Evidence.** The finding's `params.scope` is the folder's code (`home`, `downloads`, `desktop`), and its locations are the agents' list files (`~/.claude.json`, a settings file, `trustedFolders.json`, `trusted_folders.toml`, `config.toml`), never a path inside the folder.
- **Schema.** The rule enum of `report.v2` adds `home_folder_trusted`. `schema_version` stays 2; `graph.v2` does not change. It is re-derived on every run and is not in the findings memory's rule enum.
- **The factory pass** has no person's folders: a trusted folder is what the person chose, not a product default.

## Consequences

- A computer where an agent trusts the home, Downloads or Desktop folder shows one more yellow finding per agent and folder, listed «To review»; the agent's score and band do not change.
- The finding says the folder is trusted, not what is in it: RosmarOps does not know whether it holds instruction files or anything private.
- A trusted folder above the home folder (`/Users` or a drive's root) is not reported by this rule: only the three folders themselves are.
- A Gemini CLI project that a `TRUST_PARENT` entry on a sibling folder trusts, or that a `TRUST_FOLDER` on a parent folder trusts, now has its project settings in force in the graph, as in Gemini CLI.
