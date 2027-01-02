# Glossary

The words RosmarOps uses, as the code uses them. The map of the code is in [ARCHITECTURE.md](../ARCHITECTURE.md).

## The graph

**Agent.** A program that can act on the computer: an AI client such as Claude Code or Grok Build (ex Cursor) (`ai_client`), an MCP server it loads (`mcp_server`), an editor extension (`extension`) or a chat bot (`bot`). A node of kind `agent` in the graph.

**Grok Build (ex Cursor) and Grok Build CLI.** On 30 Nov 2026 Cursor became Grok Build (grok.com/news/cursor-is-now-grok-build). The report shows the app, which still keeps its settings in `~/.cursor`, as «Grok Build (ex Cursor)» (product id `cursor`), and xAI's terminal tool, which keeps them in `~/.grok`, as «Grok Build CLI» (product id `grok-build`). Only the names shown changed: ids, paths, detection and scores did not.

**Orchestrator.** A program that starts other agents and gives them their work, such as Paperclip, Paseo, Claude Squad, Orca or sleepytoken. It often skips their approvals and can wake them without anyone in front. In the graph it is an `agent` of type `orchestrator`, with a `launches` edge to each installed agent it supports. When the orchestrator writes in its own files the mode in which it starts each agent, the edge is observed; otherwise it is inferred from its defaults.

**OpenBot Desktop.** CopilotKit's desktop app that runs «Bots» with the Claude Agent SDK inside its own containers. It does not start the agents installed on the computer, so in the graph it is an `orchestrator` node with no `launches` edge, and it is not in «Your orchestrators»; it is named only in its three findings: it shares usage data, its browser extension can record what you do in a browser, and you let it run commands in some folders without asking again (ADR 0048).

**ARTEX.** An AI agent that runs penetration tests from Docker, with a web console and one container per task. It never asks before it acts. As it comes, a task runs in a sandbox that sees nothing of the computer. RosmarOps recognises it by its cloned repository (the `go.mod` at its root) and reads from the clone's `.env` which keys have a value, whether the sandbox is on, and whether its console is open beyond this computer. What lives in its database is not checked (ADR 0103).

**Muse Code.** Meta's coding agent for the terminal. RosmarOps scores it on macOS and Linux from its documentation (version 1.5.5): by default it runs in Auto-review, where another AI model decides what a person would otherwise be asked. On Windows its documentation gives no paths, so it is only detected (ADR 0066, ADR 0091).

**Shannon.** Keygraph's AI agent that runs real attacks against an application from Docker. It reads the repository it is given without changing it, and attacks the target it is given without asking. RosmarOps reads only the names of the keys in its `~/.shannon/config.toml`, on macOS and Linux, to know which AI provider receives what it reads. What it attacks is decided on each run and is not read.

**Strix.** An AI agent that runs penetration tests from a container. As it comes it asks nobody before it acts, reads and writes the folder it mounts and reaches any address. RosmarOps reads its `~/.strix/cli-config.json`: which keys it keeps (by name), whether it asks before acting, and whether it sends usage statistics to its maker.

**«Your orchestrators».** The report's card that lists, per orchestrator, the agents it can start, whether it removes their questions, how RosmarOps knows it and each agent's own score. It explains and asks for no action, so it carries the «To understand» treatment.

**Subagent.** A helper agent of Claude Code, defined in a Markdown file in `~/.claude/agents/` or a project's `.claude/agents/`. RosmarOps reads only its header: which tools it may use, its permission mode, its hooks and the MCP servers it defines. One in the user's folder runs in every project without the folder-trust question.

**OpenCode family.** OpenCode and Kilo Code. Kilo Code is a fork of OpenCode's code and keeps its configuration model: JSON or JSONC files in the user's folder, the project and a managed folder, each overriding the one before, with a `permission` key and an `mcp` key. RosmarOps scores both (ADR 0027). OpenCode 2.x changed the model: it also reads the folders above the project, keeps permission rules in the order written (the last one that matches wins) and adds administrator `policies`; RosmarOps reads OpenCode with the 2.x model and Kilo Code with the 1.x one (ADR 0052).

**OpenCode's built-in browser.** The browser of OpenCode's desktop app, where the agent can read and drive pages. It can import the person's sign-ins from Chrome, Edge, Firefox or Safari into its profile. RosmarOps only checks that the profile folder exists and whether OpenCode's configuration denies `browser` to the agent; it never opens the profile. The finding is `opencode_browser_available`, yellow and weight 0 (ADR 0056).

**Managed policy.** Settings an administrator sets for a product, which override the person's: a file under `/etc`, `/Library` or ProgramData, or a registry key under `SOFTWARE\Policies`. RosmarOps reads Claude Desktop's managed files only when they and their folders belong to an administrator (ADR 0030), as it does for the company configuration.

**Desktop extension.** A packaged MCP server Claude Desktop installs (`.mcpb`). RosmarOps knows an extension by the name of its settings file and never opens that file, which can hold the extension's secrets; that it is active is an assumption.

**Capability.** Something an agent can do: run shell commands, read files, write files, use the network, call an MCP tool, run in a permission mode, or operate an app. Each capability has an approval (`allow`, `ask`, `deny` or `unknown`) and a basis: set in a file (`configured`), the product's default (`product_default`), or answered by the person (`declared`).

**Team hooks.** The hooks Grok Build (ex Cursor)'s desktop app copies to `~/.cursor/managed/team_<id>/hooks/` from a team's dashboard. RosmarOps lists their names and treats each as one of Grok Build (ex Cursor)'s executables; it never opens them. They do not tell what else the team's policy sets, so `team_policy_unknown` stays.

**Credential.** A secret an agent can reach, such as an API key, a token or a private key. The graph keeps only its metadata and a salted fingerprint, never the value. A credential identified by its path is known by where it is, without its content ever being read.

**Key known by its name.** A key RosmarOps recognises by the variable it is written under rather than by its value, because the value has no shape of its own: the six payment names of ADR 0049 and Amazon Bedrock's `AWS_BEARER_TOKEN_BEDROCK` (ADR 0050). It is looked for in agents' configuration, `.env` files and git, and the value is taken without the name.

**Trusted folder.** A folder an agent is told to trust: it loads the instruction files and settings it finds there, and its tools reach what is inside. Claude Code asks when a session first opens in a folder and keeps the answer in `~/.claude.json`; Gemini CLI, Grok Build and Codex keep their own lists. When the home, Downloads or Desktop folder itself is on an agent's list, the report shows `home_folder_trusted`, yellow and weight 0; RosmarOps reads only the list, never the folder (ADR 0069).

**Personal-data app.** A desktop app that keeps the person's messages, mail, browsing history or sign-ins in a folder of their profile: on Windows, Signal, Telegram Desktop, Slack, Discord, Chrome, Edge, Brave, Firefox, Thunderbird and Outlook, at the place each vendor documents. RosmarOps only asks whether the folder exists; it never opens or lists it, and never asks about a folder on the network. When an agent trusts the home folder, `home_folder_trusted` names the ones inside it, in the HTML report and the Workspace; the list is kept in memory only (ADR 0102).

**Wallet folder.** The folder where a desktop crypto wallet keeps its keys: Bitcoin Core, Geth, Electrum, Solana CLI, Foundry or Hardhat's keystore, at the place each one uses by default. RosmarOps only checks that the folder exists and which agents can read it; it never opens or lists it. In the graph it is a credential identified by its path, and an agent that can read it has the finding `wallet_reachable`: red when it can also send data out without asking, yellow when it can only read (ADR 0049).

**Recovery phrase.** The 12 to 24 words, from the BIP-39 list, that restore a crypto wallet: whoever has them owns the wallet. RosmarOps recognises one only under a variable named `MNEMONIC`, `SEED_PHRASE` or `SEED`, and only when its checksum holds. Its preview shows no letters at all, only its number of words (`recovery phrase · 12 words`) (ADR 0049).

**WIF key.** A Bitcoin private key written in Wallet Import Format: 51 or 52 base58 characters starting with 5, K or L, with a checksum. RosmarOps counts one only when its checksum holds, and calls it «wallet private key», as it does 64 hex characters under a private-key variable name (ADR 0049).

**Resource.** Something an agent can reach or change: a file, a database, an external service, another agent's configuration, instructions or executable, a git repository, an inbound channel, a schedule, or an agent's memory.

**Agent memory.** Files an agent writes for itself and loads in later sessions, such as Claude Code's auto memory (`~/.claude/projects/<project>/memory/`, or the folder `autoMemoryDirectory` names) or Hermes Agent's `memories` folder. RosmarOps reads only how many files there are and their size. Who can write an agent's memory counts as who can write its instructions. Claude Code writes its auto memory without asking in Manual mode, unless `autoMemoryEnabled` is false (ADR 0042).

**Isolated backend.** A Hermes Agent terminal backend that runs its terminal, file and code tools away from the computer: `docker`, `ssh`, `modal`, `daytona` or `vercel_sandbox`. Its memory and skill tools still write on the computer, so those writes still count (ADR 0042).

**Edge certainty.** How an edge of the graph is known. `observed`: read in a file. `inferred`: worked out from the product's documented behaviour (see knowledge file).

## The local network

**Network scan.** `rosmarops network scan`: RosmarOps asks the devices on the computer's network what they are called, with one mDNS query and one SSDP search, and reads the UPnP description each one announces in the same subnet. It runs only when the person types it, or opens the report's scan link, and then presses «Scan my network» (on Windows, in a window that holds every step) or answers yes in the console, on a network they confirmed as theirs, and keeps what it finds in `~/.rosmarops/home/` (ADR 0064, ADR 0087).

**Confirmed network.** A network the person said is theirs, known by its router's address and the router's hardware address. Another router, or the same address with another hardware address, is another network and is asked again.

**Neighbour table.** The list the system keeps of the addresses on its network it has talked to, with their hardware addresses (ARP). Reading it sends nothing.

**mDNS and SSDP.** The two ways devices on a home network announce themselves: mDNS (Bonjour, used by printers, speakers and Apple devices) on 224.0.0.251, and SSDP (UPnP, used by TVs, routers and media devices) on 239.255.255.250. Both stay inside the network.

**UPnP description.** A small XML file a device announces over SSDP, with its name, maker and model. RosmarOps reads it only from a private address in the same subnet: no redirects, 3 seconds and 64 KB at most.

**OUI.** The first three bytes of a hardware address, assigned by the IEEE to a maker. RosmarOps names a device's maker from them with the IEEE listing it carries. A locally administered address (a phone or laptop hiding its real one) has no maker.

## Findings

**Finding.** Something the report tells you to look at, with its evidence and severity. There are two kinds in the code:

- a **v1 finding** (`finding.Finding`), from the older scanners: a new VS Code extension, a new scheduled task, a changed shell profile and similar;
- a **v2 finding** (`rules.Finding`), from a rule over the graph. This is the product's main kind.

**Problem.** What the report's first screen lists: the findings one change fixes, grouped while the page is drawn. A service's credentials within reach of agents (by project when the credential names one) are one problem; one agent able to change other agents' settings is one problem; any other finding is a problem of its own. The findings window lists problems too, one row each, and the space package names them (`issues[]`, and `issue` in each finding), with the report's own title ([ADR 0081](decisions/0081-one-problem-one-row.md)). Everything that is counted is still a finding: the score, the class, the tally of the window, `report.v2` and the usage statistics. See [the decision](decisions/0020-report-in-three-blocks.md).

**Rule.** The code that turns a pattern in the graph into v2 findings, such as `cred_read_and_send` or `cred_in_git`. Rules live in `internal/rules`.

**Unpinned launch.** An MCP server started by a launcher that fetches its code when it starts (`npx`, `bunx`, `pnpm dlx`, `uvx`, `pipx run`, `docker run`) without an exact version: its code can change every time it starts. `pkg@1.2.3`, `pkg==1.2.3` and `image@sha256:…` are pinned. The finding is `mcp_unpinned_launch` (ADR 0026).

**Archived reference server.** One of the 13 MCP servers the MCP project published when it launched MCP and archived on 29 May 2025: eleven npm packages `@modelcontextprotocol/server-…` (aws-kb-retrieval, brave-search, everart, github, gitlab, gdrive, google-maps, postgres, puppeteer, redis, slack) and two PyPI packages (`mcp-server-sentry`, `mcp-server-sqlite`). They no longer get fixes. RosmarOps recognises them when `npx`, `bunx`, `pnpm dlx`, `uvx` or `pipx run` launches the package by name, any version. The finding is `mcp_archived_reference_server`, and it replaces `mcp_unpinned_launch` for that server (ADR 0047).

**Home Assistant's MCP server.** The integration that lets an AI agent control a Home Assistant home. At `/api/mcp` the agent uses Home Assistant as an administrator; at `/api/mcp/assist` it only controls the devices exposed to voice assistants. RosmarOps recognises both from the server's URL and warns when an agent can use them without asking.

**Project auto-approval.** Claude Code's `enableAllProjectMcpServers: true`: it approves on its own every MCP server a project brings, without asking. The finding is `mcp_project_autoapprove` (ADR 0026).

**Fixed (resolved).** A finding that was open and is gone from a place this review checked in full: each repository it was in finished its check (no time-out, inside the global limit, its root's project search finished), and its agent is still installed with its settings read. Only these count as «You fixed …» in the report and as fixed in the space. See [the decision](decisions/0025-fixed-only-where-checked.md).

**Not checked.** A finding that was open and is not in this review because its place was not checked in full: a repository that timed out, was deleted or was not reached, an agent that is no longer installed, or a source RosmarOps could not read in this review (the repository or agent it belongs to; any finding, when it belongs to neither). It stays open: it is never counted as fixed.

**Key marked as changed.** A key saved in git that the person says they changed at the provider: in `rosmarops findings`, its finding marked «I have changed it». RosmarOps writes its credential id, the day and an empty note in `allow_list.rotated_credentials` of `~/.rosmarops/config.json`, and from the next review the key gives no finding in git. RosmarOps cannot check the change: it is declared by the person. The findings of agents that can read the same key keep showing. See [the decision](decisions/0043-i-have-changed-it.md).

**No longer observed.** A finding that was open and is not in this review, where RosmarOps cannot tell whether its place was checked in full: it was recorded by a version before 0.18. It does not mean fixed.

**Team repository.** A repository whose remote, cleaned (no scheme, user, password, standard port or `.git`), the person lists in `team_repositories` of `config.json`, by hand: the program never writes it. In it, RosmarOps checks whether the agent files have uncommitted changes. See [how to mark one](how-to/mark-your-team-repository.md) and [the decision](decisions/0076-team-repository.md).

**Uncommitted (agent file).** In a team repository, a tracked agent file whose staged version differs from the last commit, or whose content on disk differs from the staged version. Line endings alone do not count, nor does a new file not added to git. Each clone with such files gives one finding, `team_repo_agent_file_uncommitted`, shown and not counted in the score.

## Scores

**Posture score.** A score out of 100 for each evaluated agent. Higher is better. It is computed from the agent's v2 findings and their weights. See [the decision](decisions/0010-posture-score.md).

**Computer's score.** The score shown for the whole computer: the lowest score of its agents. When an agent found cannot be evaluated yet, `index.machine` has none, and the report, the start window, the status line and the space show the lowest evaluated agent's score; «No score» appears only when no agent is evaluated. See [the decision](decisions/0099-one-score-on-every-surface.md).

**Band.** The range a posture score falls in, set by the agent's worst finding: `exposed` (a red finding, 0-49), `open_gaps` (a yellow finding that weighs, 50-79), `contained` (neither, 80-100). A yellow finding of weight 0 is shown, not counted: it does not set the band.

**Exposure class.** A letter from A to D for each agent, from six axes: autonomy, reach, contagion, delegation, opacity and complexity. A is the least exposed. It is `provisional` while an axis has no data. See [the decision](decisions/0011-exposure-class.md).

**Factory score.** An agent's score on this computer with every agent at its product defaults, as if nobody had changed a setting.

**Template (P0-P3).** A ready-made Claude Code configuration the report offers:

- P0, read only;
- P1, local development;
- P2, sandboxed development (only where Claude Code has a sandbox: macOS and Linux);
- P3, unattended, which is a launch command.

The engine measures P0, P1 and P2 by applying them to this computer's settings. See [the decision](decisions/0012-factory-scores-and-sandbox-templates.md).

**Template in use.** A template whose every setting is already in the person's user settings: for Claude Code its allow, ask and deny entries, its single values and its sandbox keys; for Grok Build CLI its `config.toml` keys and values; for Grok Build (ex Cursor) `readBoundary: "workspace"`, which both of its templates leave, so the report says «Read only or Local development». Entries of the person's own do not change it. When several match, the strictest is the one in use. The report says so in block 3, names the next stricter one for the same use on this system (never «Sandboxed development» on Windows), and marks the card «In use».

**Declared answer.** The person's answer to a question about a setting RosmarOps cannot read on disk, for Grok Build (ex Cursor) and Grok Bot. Until there is an answer, the least controlled case is assumed. See [the decision](decisions/0017-declared-answers.md).

**Knowledge file.** One of the `internal/knowledge/*.json` files: the documented behaviour of each supported product, each entry with its source and date. It says what a product does by default, not whether that is dangerous.

**What it sends to its maker.** What an agent sends to the company that makes it, besides what goes to the model: usage statistics, error reports, or the person's code and conversations for training. The knowledge file says whether it is on as the agent comes and which setting turns it off; RosmarOps reads that setting in the settings files it already reads, and the report says it in the agent's «model provider» cell. It is a fact, not a finding, and it stays on the computer: it is not in `report.v2.json`, the space package or the usage statistics. See [the decision](decisions/0088-what-it-sends-to-its-maker.md) and [Muse Code's](decisions/0091-muse-code-what-it-sends-to-meta.md).

**Part of the maker's.** Something the company that makes an agent put inside its installed app, which the report names by the version installed: today only «umber-finch», a device check in some versions of Claude Desktop. The knowledge file lists the versions someone saw carry it, per system. RosmarOps reads only the installed version, never the app's files, so it says what that version carries, not whether the part ran. A version that is not listed says nothing. The finding is `maker_component_present`, yellow and weight 0, with no «Fix it» (ADR 0089).

## Space and kit

**Space.** The person's area on `app.rosmarops.com`, where the results of all their computers can be seen together. A computer sends to it only after the person connects it. The texts the person reads call it the Workspace.

**Kit.** The person's key, which locks their results so only they can open them. It is created on one computer and imported on the others. It is protected with a secret phrase and a recovery code.

**Results package.** One review's results, sealed with the kit key before they leave the computer. The server stores it and cannot read it.

## Inside Claude Code

**Session check.** A short check that a Claude Code hook runs when a session starts in a project. It tells what changed in that project's Claude Code setup since the last snapshot: new allow rules, a mode, hooks, MCP servers, skills or agents.

**Status line.** The line Claude Code shows below its prompt. RosmarOps can provide it with the last review's score, counts and date, and never a path or a name.

## Reports and integrity

**Repository review.** `rosmarops repo <path> --out <folder>`: a review of the agent settings one repository folder carries, for a place with no person's computer, such as a CI runner. It reads only that folder, takes it as trusted, gives findings but no score or class, keeps no state and writes two JSON results. Whoever runs it checks the program first (`integrity: checked_by_caller`) (ADR 0080).

**Link outside the folder.** In a repository review, a symbolic link whose target is not inside the reviewed folder. It is never opened; the results list it with the reason `link_outside_folder`.

**Reports folder.** Where each review writes its pages (`report.html` and one per language) and, in `data/`, everything else it keeps. `~/.rosmarops/reports/` on Windows and macOS, `~/RosmarOps/` on Linux, where a browser installed as a snap cannot open a hidden folder; `report_directory` in the configuration sets another. See [the decision](decisions/0019-linux-reports-findings-hint-problem-fields.md).

**Journey test.** A run of a candidate RosmarOps as a person would, through a terminal with planned answers, on a test computer: R1 the first time, R2 an update from the last published version, R3 a computer with 60 projects. They run before a release is published. Not the same R2 as the factory scores' reference computer (`TestR2FactoryScores`). See [the how-to](how-to/journeys.md).

**Integrity check.** The comparison, before every command but `init`, `baseline`, `--help` and `--version`, of the program and its configuration with the references in the state. A change is accepted only by the person in a console, by the administrator's list or by a Microsoft Store update; otherwise the command stops with a red report. See [the decision](decisions/0006-self-integrity-check.md).

**Verdict.** The first line of the report's block 1: one plain sentence for the level of the score block 1 shows (exposed, open gaps or contained). With no score there is none. See [the decision](decisions/0035-verdict-start-here-and-what-it-means.md).

**Folded problem.** A problem of the report's detail past the first six: one line with its number, family box, title, count and level, opened by a click or by a link to it. See [the decision](decisions/0038-a-detail-you-can-manage.md). A «several agents» problem shows, when folded, its sentence without the list of agents ([ADR 0045](decisions/0045-what-the-sandbox-does-not-cover.md)).

**Sandbox (of an agent).** The isolation an agent runs its terminal commands in, such as Claude Code's, Codex's, Grok Build (ex Cursor)'s or Hermes Agent's. It wraps terminal commands only: the agent's local MCP servers and its command hooks run outside it, with your permissions. The agents table says so under «runs any command» when the agent has one ([ADR 0045](decisions/0045-what-the-sandbox-does-not-cover.md)).

**Problem of their own.** A problem about an agent itself: it can rewrite its own instructions, change its own settings, or act without you. When three agents or more have the same one at the same level, the report shows one row with a folded line per agent. See [the decision](decisions/0039-titles-that-say-whom-they-are-about.md).

**Cancelled review.** A review the person stopped with Ctrl+C or by closing the console or terminal. Nothing of it is written, the previous report stays as it was, and it is not reported as a review that did not finish. See [the decision](decisions/0041-a-review-that-ends.md).

**Project not finished.** A project whose check went over the minute RosmarOps gives each one. What it found in it up to that point is in the report; what was left to check is not. The report names it in «What we could not read». See [the decisions](decisions/0040-what-the-report-could-not-check-in-words.md) and [0041](decisions/0041-a-review-that-ends.md).

**Problem family.** What a problem of the report's table is about: Key, Between agents, Agent, MCP, Orchestrator, Subagent, Project or Desktop. It is shown as an icon box coloured by the problem's level, with the family's name above the title. A rule that fits no family has neither. See [the decision](decisions/0037-problem-families-and-single-row.md).

**Start here.** The card under the score in block 1 with one recommended action, the first case that holds: a template that fixes urgent findings, when none is in use; a key saved in git whose service is known; or problem 1. No problems, no card. See [the decision](decisions/0035-verdict-start-here-and-what-it-means.md).

**What it means.** The sentence a finding shows in the HTML report under its title, where the others show their impact. The eleven rules whose title was their only sentence have one now, with variants for the cases the main sentence would overstate. See [the decision](decisions/0035-verdict-start-here-and-what-it-means.md).

**Report map.** The HTML report's first screen drawn as this computer: the projects' folders with their keys and files inside its screen, the agents as apps in a bar at its bottom, the services outside above it, and a line from each agent to what it reaches, red, amber or green by its worst finding. Choosing an element shows what it can do; choosing a line or a finding shows its proof and how to fix it. «List» shows the report as a list. See [the decision](decisions/0062-report-as-a-map.md) and [how to read it](how-to/read-your-report-as-a-map.md).

**Home map.** The report map's second view, «My home»: the devices the last network scan found, under the roof of a house, the router first and the others by type, each with a halo coloured by its worst warning. No line leaves the house, because who a device talks to needs the home's DNS. Choosing a device shows what it probably is and why, since when it is there, and how to name it with `rosmarops network name`. See [the decision](decisions/0068-home-map-level-1.md) and [how to read it](how-to/read-your-home-map.md).

**Map layout.** Where every element, folder window and line of the map goes for one width, computed by the program, not the page. The report's page carries one for each of 13 widths and draws the closest one, scaled; RosmarOps's window gets one for its own width. See [the decision](decisions/0071-one-map-for-the-report-and-the-window.md).

**Fixable.** A finding whose recommended change is one of the fix recipes, is not yet in the agent's file, and makes the finding go away at the next review, so «Fix it» fixes it; a line is fixable when a finding on it is. The window marks a fixable line with a blue dot and counts them («{n} fixable»), only when it can fix them (`rosmarops findings`). The report marks it too and shows the command, and the space package says it (`fixable`). A change that only lowers the exposure is not fixable: see **Apply it**. See [the map decision](decisions/0071-one-map-for-the-report-and-the-window.md) and [«Fix it» only when it fixes](decisions/0085-fix-it-only-when-it-fixes.md).

**Apply it.** The button of a fix recipe whose change lowers the exposure but does not make the finding go away, for example asking before Claude Code's file tools edit a file that it can still change with console commands it may run without asking. RosmarOps says so before («This lowers the exposure but does not remove the notice.») and after («Applied. The notice stays: see why below.»), does not count the finding as fixable, and lets you undo it like a fix.

**Already applied.** A fix recipe whose change is already in the agent's settings file: every rule it would add is there, or the key already holds its value. RosmarOps does not offer it again, in the window, the report, the space package or `rosmarops fix`.

**Fixed (by you).** A finding the person fixed with «Fix it»: its line is drawn green and dotted and labelled «Fixed by you», in the window after the fix, and in the report when the finding went away since the previous review and the fix log shows its fix applied and not undone. Not the same as *Fixed (resolved)*, which a later review decides. See [how to fix a finding with one click](how-to/fix-a-finding-with-one-click.md).

**Fix it (Guard).** The one case where RosmarOps changes an agent's settings: the person presses «Fix it» on a finding in the findings window, or answers `y` to `rosmarops fix <id>`, and RosmarOps changes the one setting the finding's fix recipe names. Never from a review, the hooks, the plugin or the HTML report; the report's «Fix it» is only a link that opens RosmarOps's window. See [the decision](decisions/0070-fix-with-one-click.md) and [how to use it](how-to/fix-a-finding-with-one-click.md).

**Confirmation window.** The small window a link from the Workspace or the report opens: one notice or one problem, the file that changes and what it adds, and the one thing to do with it («Fix it», «Reduce it», «I accept it», «Dismiss» or «I have changed it») with «Not now» under it. Opening it writes nothing; only the person's confirmation does, and «Undo» puts the change back. See [ADR 0101](decisions/0101-confirmation-window-and-problem-links.md).

**Accept and dismiss links.** The links `rosmarops://accept/<problem id>` and `rosmarops://dismiss/<problem id>` that the Workspace can show for a problem. They carry only the problem id (`issues[].id`, `p_` and 16 hexadecimal digits), open the confirmation window on that problem if it is in the latest report, and never accept or dismiss anything by themselves. See [ADR 0101](decisions/0101-confirmation-window-and-problem-links.md).

**Fix link.** A link `rosmarops://fix/<finding id>` that a report or the space can show. On a computer with RosmarOps from the Microsoft Store it opens the confirmation window on that finding; it never applies anything by itself, and a finding not in the last review, or without a fix, opens nothing. See [the decision](decisions/0077-fix-link-opens-the-window.md) and [ADR 0101](decisions/0101-confirmation-window-and-problem-links.md). The other links RosmarOps opens are the scan link and the run link.

**Run link.** The link `rosmarops://run` that the space can show as a button. On a computer with RosmarOps from the Microsoft Store it opens the start window; it carries no code and never starts a review. Anything after it is refused. See [the decision](decisions/0094-start-window.md).

**Start window.** What RosmarOps shows on Windows when it is opened with no arguments (the Start menu, a double click) or through the run link: the last review, «Review now», «See findings» and the space. It writes nothing; a review starts only when the person presses «Review now». See [the decision](decisions/0094-start-window.md) and [how to use it](how-to/use-the-start-window.md).

**Scan link.** A link `rosmarops://network/scan/<code>` that the empty «My home» shows as a «Scan my network» button. The code is the first 16 hexadecimal digits of the SHA-256 of the last review's `report.v2.json`. It opens the «Scan my network» window only when the code is the last review's; it never scans by itself. See [the decision](decisions/0087-scan-my-network-from-the-report.md).

**Parameter rule (Claude Code).** A deny or ask rule on one parameter of one MCP tool, `mcp__<server>__<tool>(param:value)`: it blocks, or asks about, only the calls with that value. RosmarOps reads it, keeps it as written in the graph with the code `mcp_tool_parameter`, and does not count it as a rule on the whole tool: the tool still counts as allowed, asked or denied by the other rules and the mode.

**Fix recipe.** A change RosmarOps may make for a finding, fixed in the code with a stable code, its agent, its file and the exact key and value: `ask_edit_rule`, `ask_read_rule`, `block_reads_outside`, `manual_default_mode` (Claude Code's user `settings.json`) `sandbox_read_boundary_workspace` (`~/.cursor/sandbox.json`) and `codex_workspace_sandbox` (Codex's user `config.toml`). A new recipe needs the owner's sign-off.

**Fix log.** `~/.rosmarops/guard/log.jsonl`: one line per fix or undo with the time, the finding and recipe codes, the file, the key, its previous value (or that it did not exist) or the entries added, and the file's SHA-256 before and after. Never any other part of the file. Kept 400 days.

**Undo (of a fix).** Puts back what the fix log recorded, only if the key still holds the value the fix set; otherwise nothing is written and RosmarOps says the setting changed after the fix. `rosmarops fix <id> --undo`, or «Undo» in the findings window.

**Signed and notarised (Mac binaries).** From the first release signed by Apple on, the published `rosmarops-macos-apple-silicon` and `rosmarops-macos-intel` carry a Developer ID signature and were checked by Apple's notary service, so macOS opens them without the «unidentified developer» warning. They are still the reproducible build: with the signature removed from both, a published Mac binary and a rebuild of its tag differ only in the 8 bytes of `__LINKEDIT`'s `vmsize` (ADR 0097).

**Taskbar identity (Windows).** The AppUserModelID RosmarOps gives each of its windows, so the taskbar shows them as RosmarOps and not as PowerShell, which draws them: the package's own when RosmarOps runs from the Microsoft Store, otherwise `RosmarOps.RosmarOps` with the program's icon. Nothing is written to the registry and no shortcut is made. See [the decision](decisions/0098-windows-on-the-taskbar.md).

## Problems and statistics

**First review.** The installation's first review: no review ran before, so the state has no `last_run` and the reports folder has no earlier report. It shows only the usage statistics question and, if something failed, the problem list ([ADR 0034](decisions/0034-one-question-after-the-first-review.md)).

**Problem report.** The list of problems RosmarOps ran into during reviews, kept on the computer as a closed list of codes. It is sent only when the person presses «Send», or after they chose to send the next ones without asking. See [the decision](decisions/0013-problem-reports-with-permission.md).

**Usage statistics.** A short summary of each review (`usage.v1`) that RosmarOps sends only while the person has turned it on. It is asked («Help us improve RosmarOps», [ADR 0067](decisions/0067-usage-statistics-a-clearer-question.md)) after the report until the person answers: on Windows in a window with «Allow statistics» and «Don't send statistics», elsewhere in the console with y or n (Enter alone leaves it for later). In the installation's first review it is the only question besides the problem list, and in later reviews it comes first while unanswered ([ADR 0034](decisions/0034-one-question-after-the-first-review.md)). It is turned off or on with `rosmarops usage off` or `rosmarops usage on`. Only a published version (exactly `X.Y.Z`) asks or sends; a development or test build never does ([ADR 0032](decisions/0032-only-published-versions-send-usage.md)). See [what is sent](usage-statistics.md) and [the decision](decisions/0014-usage-statistics-asked-once.md). The team's own installations are marked with `rosmarops usage team on`, so their summaries carry the channel `internal` and are counted apart ([how](how-to/mark-a-team-installation.md), [ADR 0024](decisions/0024-team-installations-counted-apart.md)).

## Company mode

**Company configuration.** `company.json`, which an administrator puts in a folder only administrators can change. It can only turn the company summary on or off and say where to look for projects. RosmarOps reads it only after checking who can change it. See [docs/company.md](company.md).

**Company summary.** `rosmarops-summary.json` in the reports data folder: counts and codes of one review that the company's own agent reads. Never paths, keys or names.

**Administrator fingerprint list.** `binaries.sha256`, next to the company configuration: the programs an administrator approved, by SHA-256 and version. A listed newer version is accepted without asking the person.

**Way out.** A way for an agent to send what it read outside the computer without a person approving: a network capability in force, allowed without asking, to any destination, such as a web search or fetch tool that is on. With a way out, a key the agent can read is «can read and send». Each agent's web tools have a switch that changes this ([ADR 0051](decisions/0051-web-tool-switches.md)).

**Recipient.** Who receives what an agent reads: its model provider, as the agents table shows it (Anthropic, OpenAI, Amazon Bedrock, a server on this computer, a gateway you configured, …). RosmarOps reads it from the agent's settings and keeps only which kind it is, never the address ([ADR 0053](decisions/0053-codex-model-recipient.md)).

**Shared memory.** One memory server, with the same store, that two agents or more load: what one saves there, the others read as context. RosmarOps recognises seven memory servers and compares only the setting that chooses the store, never opening it ([ADR 0054](decisions/0054-shared-memory-server.md)).
