# 0083. Claude Code's rules on one parameter of an MCP tool

Date: 2026-12-23

## Context

Since version 2.1.352, Claude Code accepts deny and ask rules that match one parameter of one MCP tool. Its documentation (`https://code.claude.com/docs/en/permissions#match-a-parameter-on-an-mcp-tool`, read 2026-12-23) gives the form and this example:

```json
{
  "permissions": {
    "deny": ["mcp__github__create_pull_request(repo:acme-private*)"]
  }
}
```

The same form in the `ask` list asks for the calls it matches («A deny or ask rule for an MCP tool's parameter also matches a call in these cases»). The page gives no separate example for `ask`; with the same form it is `"ask": ["mcp__github__create_pull_request(repo:acme-private*)"]`.

The page also says which rules Claude Code skips when it loads a settings file: «it skips rules such as `mcp__github(repo:x)` for a whole server, `mcp__github__*(repo:x)` for a tool pattern, and an MCP allow rule with parentheses», and «A parameter rule for an MCP tool must name one tool and a parameter».

Before this decision the settings reader already read such a rule without an error: it kept it as an `invoke_mcp_tool` capability, in force, with the whole rule as its `target_scope`. The only code that asks whether an MCP server is denied (`claudeMCPDisposition` in `internal/rules/mcpexternal.go`) compares the target with the three whole-server forms, so the rule was not counted as a deny of the server. That was true by the accident of a string comparison, not by design, and the graph did not say what kind of rule it was. The forms Claude Code skips were shown as in force.

## Decision

- A deny or ask rule that names one MCP tool and one parameter is a capability `invoke_mcp_tool`, in force, with its `rule` as written (secrets redacted, as in every rule) and the code `mcp_tool_parameter` as its `target_scope`.
- It is never a rule on the whole tool or on its server. Its target is a code, not a name, so nothing that asks «is this tool, or this server, denied or asked?» can count it. The tool counts for the score and the map exactly as it would without the rule.
- The forms Claude Code skips are kept in the graph as not in force, with the reason the schema already has, `rule_never_matches`: the same form in `allow`, on a whole server, on a tool pattern, or with no parameter name.
- A rule that is not `Tool` or `Tool(specifier)`, such as one with no closing parenthesis, is counted as malformed and the review goes on, as before.
- No new finding and no new text. The graph schema does not change: `target_scope` is a string that already holds codes, and `rule_never_matches` is already one of its reasons.

## Consequences

- RosmarOps does not say what a parameter rule protects. A person who wrote one sees the same findings as before; the rule is in the technical JSON only.
- The value of a parameter rule is not interpreted: no wildcard matching, no check that the tool or the parameter exists.
- The date the report shows («Agent knowledge reviewed on», `knowledge.ReviewedOn`) and the version of Claude Code's knowledge base do not move. That date is the last whole weekly review, it is shown to the person and it guards a release; on 2026-12-23 only the permissions page was read. That reading is noted here and next to the code (`ScopeMCPToolParameter` in `internal/graph/permissions.go`), with its address and date.
