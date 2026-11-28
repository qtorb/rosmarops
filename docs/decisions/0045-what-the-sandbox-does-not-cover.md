# 0045. What the sandbox does not cover, and three texts of the report

Date: 2026-11-28

## Context

- **The sandbox.** With a sandbox active, the agents table said that an agent runs any command «inside its sandbox», with nothing more. The documentation of Claude Code and of Codex, and Codex's code, say the sandbox only wraps terminal commands. The agent's local MCP servers and its hooks run outside it, with the person's permissions. This was read in BV-305 (vigil `docs/research/2026-11-26-bv-305-fuera-del-sandbox-memoria-skills.md`).
- **Three texts.** Albert's real report of 27-11 (0.20.0) showed three wordings to fix:
  - «Tu OpenAI está al alcance de…»;
  - folded problems whose title ended in a colon, because the list of agents was cut off («7 de tus agentes pueden reescribir sus propias instrucciones:»);
  - two problems with the same title, «La contraseña de una base de datos: al alcance de…».

## Decision

0.22 was signed by Albert on 28-11 at 22:27. The texts are literal, from the advisor's specification (vigil `docs/research/2026-11-28-0-22-fuera-del-sandbox-y-textos.md`, block 239). Albert signs them when the block passes.

1. **What the sandbox covers.**
   - `html.ov.scope.commands.sandbox` now reads «inside its sandbox, which only covers terminal commands».
   - A new line, `html.ov.scope.sandbox.outside`, sits right under a sandboxed «runs any command»: «The sandbox does not cover its MCP servers or hooks: they run with your permissions.»
   - The line shows for Claude Code, Codex, Cursor and Hermes Agent, when the agent has either of:
     - at least one local (stdio) MCP server it loads;
     - a hook of type command: Claude Code's command hooks, also as Cursor reads them, or Cursor's `hooks.json` and team hooks.
   - RosmarOps reads no hooks of Codex or Hermes Agent today, so for those two only their MCP servers turn the line on.
   - The rules set `OverviewAgent.RunsOutsideSandbox` in memory only. `report.v2.json` and its schema do not change.
   - The line is not a finding, and no score, level or class changes.
2. **A service's key.** `html.r3.group.cred.other` reads «Your {service} key is within reach of {n} agents.»
3. **Folded titles.** A folded problem shows only its title. So the single row of several agents with the same problem of their own shows, when folded, a version of its sentence without the list:
   - `html.r3.issue.own_instructions_many.short`;
   - `html.r3.issue.own_config_many.short`;
   - `html.r3.issue.acts_many.short`.

   Each is the sentence up to the colon, ending in a full stop. Open, the problem keeps its sentence with the list.
4. **The same database password twice (read only, nothing changed).** It is the same credential, split by rule:
   - the report groups a credential's findings into rows by rule and by the exact set of credentials (`report.credRows`);
   - a password has no service, so each row stands as its own problem.

   The agents that can send it out without anyone approving (`cred_read_and_send`, red) are one problem. Those that need a person to approve sending it (`cred_readable`, yellow) are another, with the same title and other agents. Two different passwords would also give two problems with the same title, each with its own `cred_…` id. `tests/trust/bv317_db_password_split_test.go` pins the first case. What to do about it is the advisor's decision.

## Not covered

- `html.r3.issue.config_many` («{n} of your agents can change other agents' settings: {agents}.») would also end in a colon when folded. The specification gives it no short text, so it is left as it is.
- The changed `html.ov.scope.commands.sandbox` is also shown for Grok Build with `profile = "strict"` and for Antigravity in auto mode, whose commands RosmarOps also places in a sandbox. The specification names only the four agents above, and the new line shows only for them.

## Consequences

- No new reading, schema, weight, level or limit.
- The ES and EN texts are literal; other languages fall back as today.
