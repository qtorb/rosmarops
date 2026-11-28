# 0044. Google API keys are recognised where RosmarOps already reads

Date: 2026-11-28

## Context

Google publishes `gemini-api`, a command-line tool that lets an agent with a terminal call Gemini models. Its guide asks the person to put `GEMINI_API_KEY` in the shell and in the agent's environment.

A Google API key starts with `AIza`. RosmarOps had no pattern for it and no `google` service (reading BV-315, vigil `docs/research/2026-11-27-bv-315-lectura.md`). So an `AIza…` key in a project's `.env` or in `~/.gemini/.env` produced no credential at all. In an MCP server's `env`, it showed only as a secret known by its variable's name, with no service.

## Decision

Signed by Albert on 28-11 at 20:54 (block 234, BV-316, piece 1 of the advisor's proposal of 28-11).

- **A built-in pattern, `google_api_key`.**
  - The regex is `\bAIza[0-9A-Za-z_-]{35}`, with the prefilter literal `AIza`.
  - The shape is Google's own example on https://docs.cloud.google.com/docs/authentication/api-keys («API key components», read 2026-11-28): «The API key string is an encrypted string, for example, AIzaSyDaGmWKa4JsXZ-HjGw7ISLn_3namBGewQe», that is `AIza` and 35 characters of `[A-Za-z0-9_-]`.
  - The pattern has no closing `\b`: a key may end in `-`, and the match must be the key alone, because the preview and the fingerprint are taken from the match.
  - The preview follows the usual rule: the first four characters, « ... », the last four.
- **A service, `google`.** The pattern maps to an `api_key` of the service `google` in `credentialKinds`. The report's `serviceNames` shows it as «Google (Gemini)», the same in every language.
- **Where it applies: only where RosmarOps already reads.**
  - project `.env` files, the git tree and its history;
  - `~/.gemini/.env` and the other credential files;
  - MCP servers' `env` and headers. There the value pattern now wins over the secret-by-name rule, so the key is `google`, not `generic_secret`.

Nothing new is read: not shell profiles, not the Windows registry, not `~/.config/gemini-api/`, not the OS keychain. No schema, invariant, rule or class changes.

## Not done: the HTML's name and impact for this key

The HTML report names a key by the catalog keys `html.cred.<service>.name` and `.impact`, for example «Your OpenAI key» and «With it anyone can spend on your account.». There is no `html.cred.google.*` text. A Google key therefore shows in the HTML finding cards as «A secret» and «We could not tell which service it belongs to.».

The block allows only the service name, so this needs signed texts:
- `html.cred.google.name`;
- `.impact`, or listing `google` with the model APIs that use `html.cred.model_api.impact`.

The Markdown, the space and the table's links use «Google (Gemini)».

## Consequences

- **Score.** A Google key is `api_key` of service `google`. The class table (`classOf` in `internal/rules/rules.go`) does not list it, so it is unclassified, which counts as medium. It gives `cred_read_and_send` (yellow) when an agent that reaches it can send data out, and otherwise the posture «readable without asking», like a model API key. No rule changed.
- **Score changes.** A person whose `.env` holds a Gemini key now sees it, and their score can go down.
