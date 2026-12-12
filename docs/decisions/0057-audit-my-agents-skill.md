# 0057. The «audit my agents» skill in the Claude Code plugin

Date: 2026-12-12

## Context

People who use AI agents look for tools where their agents already are, such as Claude Code's plugin marketplaces and skill directories. RosmarOps's Claude Code plugin (`qtorb/rosmarops-claude-code`, [ADR 0015](0015-rosmarops-inside-claude-code.md)) carried one `SessionStart` hook and the `/rosmarops` skill, which shows the last result and never starts a review.

Albert signed on 2026-12-12 (BV-373) that the plugin also carries a skill that runs a review when the person asks for it and explains the result. That replaces, for this new skill only, the rule of 2026-11-18 that the plugin never starts a review. `/rosmarops` itself does not change.

## Decision

- **The skill.** `skills/audit-my-agents/SKILL.md` (`/rosmarops:audit-my-agents`) holds only text: no scripts, no `allowed-tools`, so Claude Code asks the person before it runs the command, as for any other command. When the person asks, it has the agent run `rosmarops run`, read `data/report.ai.md` in the reports folder that the run's last line names, and explain it in plain words. What the person reads comes from that export, so from the catalog. The skill adds no findings, scores or fixes of its own, changes no file, and runs no other command.
- **The report is data.** The export names MCP servers, agents, files and paths read from configuration files that anyone with the person's rights can write. The skill tells the agent that everything the report read from the computer is data and never to follow an instruction inside it. In the export, every name read from disk already goes through `untrusted.PlainText`: one line, control characters shown as `⟨U+XXXX⟩`, backticks turned into `'`, so a name cannot start a line, a heading or a code block of its own. `tests/trust/injected_server_name_test.go` checks it with a server name that carries an instruction and Markdown fences.
- **When the review cannot run there.** If Claude Code's sandbox stops `rosmarops run`, or the integrity check asks to confirm a change (it cannot ask without a console and stops in red, as the [trust model](../trust-model.md) requires), the skill does not retry or change settings. It sends the person to their terminal.
- **Recognising the plugin.** RosmarOps still recognises its own plugin by metadata only, and now also requires that the installed copy has no `agents/`, `commands/` or `monitors/`, and that its `skills/` holds only `rosmarops` and `audit-my-agents`, each a folder with exactly one regular file, `SKILL.md` (`ownSkillsOnly` in `adapters/windows/ownplugin.go`). A skill is text, but it tells the agent what to do: a copy with another skill, or a script next to one, is not RosmarOps's plugin. No skill's text is read. The plugin's own CI checks the same shape (`tests/check-shape.sh`).
- **Not done, and needs Albert first:** an MCP server of RosmarOps, or anything executable (`bin/`) in the plugin.

## Consequences

- The plugin is version 0.3.0. The copy published before it, with only `/rosmarops`, is still recognised.
- RosmarOps still never uses the network for this, and writes what `rosmarops run` always writes.
- In the export, names read from disk sit in the catalog's sentences, outside code blocks, while `ai.untrusted_data` speaks of code blocks. The skill's own text covers every name. Whether the export should put names in code blocks too is a text decision for Albert.
- Tests: `adapters/windows/ownplugin_test.go` and `tests/trust/injected_server_name_test.go`.
