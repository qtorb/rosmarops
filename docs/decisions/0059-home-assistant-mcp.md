# 0059. Home Assistant's MCP server and the «home» category

Date: 2026-12-12

## Context

Home Assistant ships its own MCP server (the `mcp_server` integration). Its main address exposes, by default, every set of AI tools, needs an administrator account, and its «Home Assistant» set can act on every entity without asking, including garage doors, which Home Assistant exposes by default. An agent set up with it can control the person's home.

The server is self-hosted, so the catalog cannot list its address: it is `http://homeassistant.local:8123`, a `https://<id>.ui.nabu.casa` address, or the person's own domain. Its path is fixed in Home Assistant's code (`homeassistant/components/mcp_server/http.py`): `/api/mcp`, `/api/mcp/<set id>` (`assist`, `homeassistant`, or one an integration adds) and the older `/mcp_server/sse` and `/mcp_server/messages/<id>`. The path `/api/mcp` alone is not enough: Microsoft Learn's documentation server (`https://learn.microsoft.com/api/mcp`) and every server built from Vercel's `mcp-handler` template use it too.

The catalog could only recognise a server by exact address, package, image or one path suffix. The reading is vigil `docs/research/2026-12-12-cto-86-home-assistant-mcp.md`.

## Decision

Signed by Albert on 2026-12-12 (CTO-86, points a to d; brief BV-377; the schemas and the texts the same day). The English texts are signed; the Spanish ones are his to write.

- **A new way to recognise a catalog server: `url_signals`.** Each signal is a path condition (`path`, the whole path, or `path_prefix`, a folder and anything inside it) and, optionally, a host condition (`ports`, `hosts`, `host_suffixes`): the address must then have one of them. Any one signal is enough. It is read from the `url` field or from a URL argument of a local bridge (`mcp-remote`, `mcp-proxy`), as for the other ways. `LoadMCPCatalog` refuses a signal with no path or both, a path that is not absolute, a prefix that does not end in `/`, a port that is not a number, an upper-case host, or a suffix without its leading dot. The catalog's format change is part of the signature.
- **Home Assistant is recognised by any of:**
  1. a path under `/mcp_server/`;
  2. `/api/mcp` or `/api/mcp/<id>` with port `8123`, the host `homeassistant.local` or a host ending in `.ui.nabu.casa`;
  3. `/api/mcp/homeassistant` or `/api/mcp/assist`, on any host.

  A bare `/api/mcp` on any other host is not recognised, not even as a hint: a false «your agent can open your door» costs more than a missed self-hosted proxy.
- **A new category, `home`**, with the existing rule `mcp_external_action`: no new rule or finding code. Like the other categories but money, it is yellow when the agent does not ask a person first and gives no finding when it does. It weighs 8 in the score (12 when set at user level), as every category but money, infrastructure and database: the weight rule does not change, so the index version does not either. Title, signed: «{agent} is set up to control devices in your home through {service} without asking you».
- **`/api/mcp/assist` is not read-only.** It reaches only the entities exposed to voice assistants, which can include garage doors and gates. The finding shows anyway; its evidence carries the assumption `mcp_exposed_entities_only`. The catalog marks that signal `limited: "exposed_only"`, and the narrow signal wins over the broad one when both match.
- **What the finding's help says:** RosmarOps cannot see whether Home Assistant's read-only option is on (a person who turned it on dismisses or accepts the finding as for any other), and it does not see a connector added in Claude or ChatGPT, which lives in the person's account with that company.
- **Nothing new is kept.** The address is used in memory to recognise the server; the graph keeps only its origin, as for every remote MCP server.

## Consequences

- RosmarOps only sees Home Assistant where the agent keeps its settings on the computer: Claude Code, Codex, OpenCode, Grok Build (ex Cursor) and the other agents it reads. The most common set-up, a connector in Claude or ChatGPT, stays invisible, and the help says so.
- `MCPCatalogVersion` becomes `2026-12-12`. The existing entries are recognised exactly as before, Shopify Checkout's path suffix included.
- **Schemas:** `home` is added to the category enum of `report.v2` (`agents_overview.services[].category`) and of `space-view.v1` (`services[].category`), and to the app's copy of `space-view.v1`. The change is additive and neither schema's version changes (signed by Albert on 2026-12-12). `tests/trust/app_contract_test.go` sends a package with Home Assistant to the app's copy.
- **Deployment order:** the space (app.rosmarops.com) is deployed with `home` before the program version that emits it is published. A program that emits `home` before the space admits it sends packages the space rejects. See [the release how-to](../how-to/release.md).
