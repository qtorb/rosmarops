# 0061. An agent that holds its own Home Assistant token

Date: 2026-12-13

## Context

Home Assistant's MCP server lets an agent control the devices of a home: lights, locks, garage doors (ADR 0059). An agent that reaches Home Assistant through it is the case `mcp_external_action` already covers.

An agent can also hold a Home Assistant token of its own: the long-lived access token the MCP server is given, in its headers or its environment, or one in a file the agent can read. With it the agent does not need the MCP server: it can call Home Assistant's API directly, and nothing between the agent and Home Assistant sees the call, neither the MCP server nor anything that watches it. Home Assistant records what it does as the person who created the token. A bench on a real Home Assistant (December 2026) showed it: the token an MCP server is given works the same from a plain HTTP client, and Home Assistant's history shows the person as the author.

Home Assistant's access tokens are JWTs, so RosmarOps already reads them as `jwt_token` credentials, by fingerprint only. What it did not know was that a given JWT is for Home Assistant.

## Decision

Decided by Albert (BV-379, 13-12).

- **A new rule, `home_assistant_own_token`.** Red, confidence high, one finding per agent, whatever the number of ways it holds the token.
- **Two conditions, either is enough.**
  - The agent loads, in force, Home Assistant's MCP server (the catalog match of ADR 0059), and that server receives a credential, or its configuration names the variable its token comes from: Codex's `bearer_token_env_var` or `env_http_headers`, or a `${NAME}` (`${env:NAME}` in Cursor) in a header or in an `env` entry whose name says it holds a secret.
  - The agent holds a JWT read next to a Home Assistant address: in the same MCP server entry (a community server's `HA_URL` and `HA_TOKEN`), the same settings `env` block, or the same `.env` file; and it holds it because a server it loads receives it, its own settings give it to it, or it can read that file without asking. An address is Home Assistant's when its host is `homeassistant.local`, ends in `.ui.nabu.casa`, or its port is 8123: the host conditions of the catalog entry of ADR 0059.
- **Nothing new is read.** RosmarOps does not read the person's environment, nor any file it did not already read. A variable is known by its name only; a token by its fingerprint. The address is only compared, in memory, and never kept. The mark that a credential is for Home Assistant (`Node.HomeAssistant`) and the variable names (`Node.TokenVars`) ride on the nodes in memory only: graph.v2 does not change.
- **The report.** `report.v2`'s rule enum adds `home_assistant_own_token`; `schema_version` stays 2 (additive change, Albert 13-12). The finding carries the agent's name and, when known, the variable's name, never the token. Its title is one signed sentence, with a «What it means» line and a step of its own. Its family is «Keys», its group the keys group. It is not tracked in the findings memory, like `wallet_reachable`.
- **The texts** say «a long-lived token» and «revoke it in your Home Assistant profile», without the token's lifetime or the path of Home Assistant's menus, which could not be checked against an official source from the environment where this was built. The English and Spanish texts and the release-notes line were signed by Albert on 2026-12-13.
- **The score.** Weight 10, as `wallet_reachable`. The Agent Posture Score's index goes to version 10; with an earlier version the finding weighs 0, so a comparison with an earlier run shows the change as a change of method.

## Consequences

- An agent that holds a Home Assistant token gets a red finding, and its score goes down by up to 10. A JWT it can read in a `.env` file can also keep its credential finding (`cred_readable` or `cred_read_and_send`): that finding is about reading a key, this one about acting in the home without the MCP server.
- The space accepts the new rule code without a change (`space-view.v1` takes any rule code of the right shape).
- Not covered: a token passed in a server's `args`; a token in the person's environment that no configuration names; an OAuth sign-in to Home Assistant's MCP server (Claude Code keeps it in its own credentials file, which RosmarOps reads only as Claude Code's account); a connector added in Claude or ChatGPT, which lives in the person's account.
- Tests: `TestIsHomeAssistantAddress`, `TestCredentialSource`, `TestTokenVarNames` and `TestHomeAssistantCredentialMarked` (the graph step), `TestHomeAssistantOwnToken` and its companions (the rule), `TestReadCodex_RemoteMCPTokenEnvVars` (Codex's variable names, never read), `TestHomeAssistantOwnTokenWeights` (the index), and `TestNoHomeAssistantTokenInOutputs` (the binary's run: the finding for Claude Code and Codex, and no file it writes holds the token or the address's path).
