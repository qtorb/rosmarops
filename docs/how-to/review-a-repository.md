# How to review a repository

`rosmarops repo` reviews the AI agent settings a repository carries: what somebody gets when they clone it, open it with their agent and trust the folder. It is meant for a place with no person's computer to review, such as a CI runner. It reads only the folder you give it and writes two JSON files in the folder you choose. The decision is [ADR 0080](../decisions/0080-repository-review.md).

```
rosmarops repo <path> --out <folder>
```

- `<path>` is the repository folder. It does not have to be a git repository: nothing of `.git` is read.
- `--out` is where the results go. It is required; the folder is created if it does not exist.

## What it reads

Only what is inside `<path>`:

- the settings files of each agent: Claude Code (`.claude/settings.json`, `.claude/settings.local.json`, `.mcp.json`, `.claude/agents/`), Grok Build (ex Cursor) (`.cursor/`), Codex (`.codex/config.toml`), Grok Build CLI (`.grok/`), Gemini CLI (`.gemini/settings.json`), GitHub Copilot (`.vscode/settings.json`, `.vscode/mcp.json`), Antigravity CLI (`.agents/mcp_config.json`), Continue (`.continue/`), OpenCode and Kilo Code, and Cline's hooks (`.clinerules/hooks/`, `.cline/hooks/`);
- the instruction files (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.cursorrules`, `.hermes.md` and the like) and the skills folders, by name only, as in every review.

It does not read your user folder, the environment variables, any managed or system settings, the Windows registry or the network, and it starts no other program. It keeps no state: it does not read or write `~/.rosmarops`.

It does not look for keys in the files or the history of the repository, and does not check workflows or dependencies. A key written in an agent's settings file (for example in the `env` of an MCP server in `.mcp.json`) is found, and shown only as its first and last four characters.

## How it differs from a review of your computer

- **An agent's own file is enough.** On your computer an agent exists when it is installed. Here an agent exists when the repository has a settings file of its own for it. `AGENTS.md`, `CLAUDE.md` or a skills folder alone bring no agent, since several agents load them; Hermes Agent, which keeps no settings file in a repository, is shown when the repository has its own `.hermes.md` or `HERMES.md`.
- **The folder counts as trusted.** A project's allow rules, MCP servers and hooks apply only once the person trusts the folder. The review answers what is in force then. The report says so: `"assumed": ["folder_trusted"]`.
- **Only findings of the repository.** A finding is kept when it stands on a file inside `<path>`. What an agent does out of the box, with nothing in the repository to cause it, is left out.
- **No score and no class.** A score measures a computer. Each agent in `index.agents`, and `index.machine`, has `"value": null` and `"unavailable": "repository_review"`.
- **Links.** A symbolic link is followed only when it leads to something inside `<path>`. One that leads outside is never opened, nor looked at on the other side; it is listed in `coverage.sources_failed` with the reason `link_outside_folder`, and the status is then at least yellow.

## What it writes

Two files in `--out`, and nothing anywhere else:

- `report.v2.json`: the findings, with `"mode": "repository"`, `"integrity": "checked_by_caller"` and `"assumed": ["folder_trusted"]`;
- `graph.v2.json`: the graph, with `"mode": "repository"`.

Both follow the same schemas as a review of a computer (`schemas/v2/`). There is no HTML report yet. When it works the command prints only its log lines, on the error output, and exits with 0 whatever the findings are: read `status` in `report.v2.json` (`green`, `yellow` or `red`).

The paths in the results are the absolute paths on the machine that ran the review. The fingerprints and ids are keyed with a random value made for that one run and never written, so they cannot be compared between two runs, and `host_id` names no computer.

## Check the binary yourself

Every other command compares the program with the one that ran before on that computer. `rosmarops repo` cannot: a runner starts empty each time. So you check it: compare the SHA-256 of the binary you downloaded with the one published with the release, before running it. The report records that it was left to you (`"integrity": "checked_by_caller"`).
