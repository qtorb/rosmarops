# 0093. Home Assistant's MCP server, and the catalog entry kept in the report

Date: 2026-12-29

Extends the MCP catalog of `mcp_external_action` (known MCP servers whose tools act outside the computer).

## Context

Home Assistant's MCP server integration (Home Assistant 2026.12.4, https://www.home-assistant.io/integrations/mcp_server/, read on 29 December 2026) serves `/api/mcp` and `/api/mcp/<set>`, which let an agent use Home Assistant as an administrator, and `/api/mcp/assist`, which controls only the devices exposed to voice assistants. An agent set up with one of them can change the person's home without asking. Codex and Grok Build CLI also declare remote servers with `url` in `[mcp_servers.<id>]`, which RosmarOps did not read. Albert signed the scope, the schema change and the texts on 29 December 2026.

## Decision

1. **A new category, `home`, and two catalog entries.** Both are for the service «Home Assistant», category `home`, and both write. They are listed in this order, because the first entry that matches wins:
   - `home_assistant_assist` matches a URL path ending in `/api/mcp/assist`;
   - `home_assistant` matches a path ending in `/api/mcp`, or starting with `/api/mcp/` and going on after it.

   A path that only contains `/api/mcp` (`/other/api/mcp/x`) or extends it (`/api/mcpx`) matches neither. The new catalog field `url_prefix` matches from the first character of the path. The catalog version is 2026-12-29.

2. **Codex and Grok Build CLI read `url`.** `[mcp_servers.<id>] url` is read as a streamable HTTP server. As for every other agent, the URL is never written whole: only its origin and a salted `destination_ref` reach the graph.

3. **The texts depend on the entry.** The finding's title is the `home` one for both entries. Its «why» is `why.home` for `home_assistant` and `why.home.assist` for `home_assistant_assist`. Its «what to do» is `action.home` (turn on Read-only, or use `/api/mcp/assist` and expose only what it needs). The Spanish title of `calendar`, which was missing, is added. All are the signed texts.

4. **The report keeps the entry: `params.mcp_id`.** `findings[].params` in `report.v2` adds the optional `mcp_id`, the id of the catalog entry the server matched. The findings window (`rosmarops findings`, and the window «Fix it» opens) reads `report.v2.json` back. From `mcp_id` and the catalog it gets back the category, the entry's «why» and the provider's own-confirmation note (Stripe, Shopify Checkout, HubSpot, Supabase). Who approves comes from the agent's line in `agents_overview.services`, which names the finding.

   Before this change the window lost the category too, and showed the title and «why» of every `mcp_external_action` finding as bare keys. A report written before `mcp_id` still opens: its category comes from the services line, and the window shows the category's general «why».

5. **Schema changes.** In `report.v2`, `params.mcp_id` and `home` in the services `category` enum. In `space-view.v1`, `home` in the same enum. Nothing else changes; the graph does not change.

## Not covered

- Whether the Home Assistant instance is reachable from the internet or only at home.
- The Home Assistant token, by name.
- The link with «My home».
