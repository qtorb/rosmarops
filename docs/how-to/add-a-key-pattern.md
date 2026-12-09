# How to recognise a new kind of key

RosmarOps recognises a key by its value: a built-in pattern finds it, and the pattern's entry says which service it belongs to. This page adds one. The worked example is `google_api_key` ([ADR 0044](../decisions/0044-google-api-keys.md)).

## Before you start

- A new built-in pattern changes what the report shows, and every pattern needs the owner's approval. Agree it first and write an ADR.
- Take the shape from the vendor's own documentation, and cite the page and the date in a comment.
- Recognising a key never means reading a new place. The pattern runs where RosmarOps already reads: credential files, project `.env` files, the git tree and its history, and MCP servers' `env` and headers.

## Steps

1. **The pattern.** In `internal/scan/secrets/patterns.go`, add an entry to `builtinSpecs` with an id, a type label and an RE2 regex.
   - Make the match the key alone: the preview (first four, « ... », last four) and the fingerprint are taken from it.
   - Add the literal every match contains to `builtinPrefilters`. A file without it is not run through the regex.
   - When no literal is in every match, give it a shape in `builtinShapes` instead: a cheap check every match passes, such as a run of 51 base58 characters. `TestBuiltinPrefiltersAreNecessary` fails if a pattern has neither.
   - When the value has no shape of its own, anchor the pattern on the variable's exact name and add the id to `contentSpan` in `internal/scan/secrets/refs.go`, so the secret is the value without the name; add the name to `paymentKeyByName` in `internal/graph/credentials.go` too, for agents' configuration and `.env` files. Amazon Bedrock's `AWS_BEARER_TOKEN_BEDROCK` is the worked example ([ADR 0050](../decisions/0050-amazon-bedrock-key.md)).
   - When the shape alone finds too much, add a check its match must pass in `builtinValidators`, such as a checksum. A match that fails it is not a key anywhere: in files, in `.env` values or in agents' configuration. The wallet keys are the worked example ([ADR 0049](../decisions/0049-payment-and-wallet-keys.md)).
2. **The service.** In `internal/graph/credentials.go`, map the id to a credential type and a service in `credentialKinds`. `TestCredentialKind_EveryBuiltinPatternMapped` fails until you do.
3. **The name.** In `internal/report/v2_markdown.go`, add the service's display name to `serviceNames`. The Markdown, the space and the first screen's links use it.
4. **The HTML texts.** The HTML's finding cards use the catalog keys `html.cred.<service>.name` and `html.cred.<service>.impact`. Without them the key shows as «A secret». These are visible texts: the owner supplies them ([change-a-text.md](change-a-text.md)).
5. **The class.** `classOf` in `internal/rules/rules.go` decides how much the key weighs. A service it does not list is unclassified, which counts as medium. Changing it is a rule change for the owner.
6. **Tests.**
   - Add a fake key to `fakeSecrets` in `tests/trust/no_full_secret_leak_test.go`, so every leak test runs with it.
   - Add a test that the key comes out with its service in each place it can be read.
   - Add a test of the strings that only look like a key.
