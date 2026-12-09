# 0052. Where Codex sends what it reads

Date: 2026-12-09

## Context

The agents table has a row «who receives what the agent reads»: the model provider. For Claude Code RosmarOps reads the provider variables of its settings; for Grok Build (ex Cursor) it is always Grok Build's servers. For Codex it said «Cannot be known from your disk», although Codex chooses its provider in its own `config.toml`. The keys were read from Codex's code (openai/codex 4e8df8d, `codex-rs/config/src/config_toml.rs` and `codex-rs/model-provider-info/src/lib.rs`).

## Decision

Decided by Albert (BV-355).

- `report.v2`'s recipient enum gains `openai_api` («OpenAI») and `local_server` («A server on this computer»). `schema_version` stays 2.
- RosmarOps reads `model_provider`, `openai_base_url` and `model_providers.<id>.base_url` from Codex's user `config.toml`, its profiles and the system `requirements.toml`. Each key comes from the highest layer that sets it: `requirements.toml`, then the profiles, then the user config. A project's `.codex/config.toml` does not count, even when trusted: a repository someone else wrote must not make the report say the model is somewhere safer.
  - Nothing set: `openai_api`, the product default, assumed (an option given when Codex starts cannot be read).
  - `ollama` or `lmstudio`: `local_server`.
  - `amazon-bedrock`, `amazon-bedrock-runtime`: `aws_bedrock`; `gcp`: `google_vertex`. These two clouds are also built-in providers of Codex and already have a recipient.
  - `openai_base_url` pointing elsewhere than `https://api.openai.com/v1`, a `base_url` for the chosen provider, or a provider of the person's own: `custom_gateway`.
- The addresses are compared while reading and never kept, emitted or shown.
- OpenCode stays `not_readable`.
- The factory pass clears these keys. The recipient changes no score.

## Consequences

- A Codex that runs against Ollama or LM Studio now says so; one that runs against OpenAI says «OpenAI» instead of «Cannot be known from your disk».
- Which profile is active is chosen when Codex starts and cannot be read: a profile that sets a provider counts as if it were in use.
