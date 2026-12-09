# 0050. Amazon Bedrock API keys

Date: 2026-12-09

## Context

Amazon Bedrock gives API keys that the AWS SDKs and the Bedrock documentation read from the variable `AWS_BEARER_TOKEN_BEDROCK`. Whoever has the key can call the account's models and spend on it, as with an OpenAI or Anthropic key. The key has no prefix of its own that tells it apart from other text, and a short-term key carries a signed request, so its value can hold `&` (`…&Version=1`). Until 0.24 RosmarOps did not recognise it.

## Decision

Decided by Albert (BV-353).

- **Where.** `AWS_BEARER_TOKEN_BEDROCK` is recognised by the variable's name, like the six payment names of [ADR 0049](0049-payment-and-wallet-keys.md): in agents' configuration and `.env` files (the name map in `internal/graph/credentials.go`), and in files tracked by git and their history (the built-in pattern `aws_bedrock_key_by_name`, with a prefilter). The value is taken without the name, `&` included, so the same key in a `.env` file and in git has one fingerprint.
- **Service and class.** The service is `aws_bedrock`, type `api_key`, class medium, the same as `openai`, `openrouter` and `anthropic`: it spends on the account's models; it does not open the rest of the AWS account.
- **Texts.** In the HTML report it is «Your Amazon Bedrock key» / «Tu clave de Amazon Bedrock» (`html.cred.aws_bedrock.name`, as signed), with the model keys' impact (`html.cred.model_api.impact`).
- **Invariant 3.** Its preview is the first four characters, « ... » and the last four of the value, as for any key.
- **Schemas and index.** No schema changes and the index stays at version 8: the key weighs like the other medium keys.

## Consequences

- A computer with a Bedrock key in a `.env` file, an agent's configuration or git shows a finding on it (`cred_readable`, `cred_read_and_send` or `cred_in_git`) and can score lower; one without it does not change, and neither do the factory scores.
- A Bedrock key under another variable name is not recognised: the value alone cannot be told apart.
- The usage statistics, when turned on, count these findings by their rule code, as any other; never the key nor its service.
