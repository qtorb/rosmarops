# 0063. Flowise: detect it and flag the key beside the credentials

- Status: accepted (signed by the owner on 2026-12-08; the texts marked «to sign» below are proposed in the pull request)
- Date: 2026-12-13

## Context

Flowise is a tool to build AI agents and workflows. Installed with npm or npx, or with its official Docker Compose file, it keeps almost everything in `~/.flowise` (`%USERPROFILE%\.flowise` on Windows). The credentials it connects to are encrypted in `database.sqlite`, and by default the key that decrypts them is in clear in `encryption.key`, beside it. Whoever can read that folder can open every credential Flowise stores, which is the case RosmarOps already reports for n8n (`n8n_key_with_data`).

Flowise's real configuration is in the `.env` file of the installed package. That file can hold the key itself, passwords and AWS keys, so RosmarOps does not open it.

## Decision

1. **Detection, without opening anything.** Flowise is detected when `~/.flowise` is a folder, on Windows, macOS and Linux. In it, RosmarOps asks the system only whether `database.sqlite` and `encryption.key` exist and are regular files (`os.Stat`), with the key file's owner and permission bits. `encryption.key` is never opened, not even to see whether it is empty, and the database is never read. A trust test checks that the reader calls nothing of `os` but `Stat`, and runs the program on a folder with a known key to check that the key never reaches any file it writes. Flowise appears in the report like n8n: a detected product, with no agent score.
2. **The finding `flowise_key_with_data`.** Yellow, confidence high, when the folder holds both files. If the key was moved with `SECRETKEY_PATH`, or is given with `FLOWISE_SECRETKEY_OVERWRITE`, the file is not there and there is no finding. Its first piece of evidence is the folder, not an agent, so it weighs 0 and enters no agent's score; it still makes the run at least yellow. It is in the `keys` group: the `n8n` group is named after n8n, and a group of its own would change the report and space-view schemas. The report.v2 rule enum adds it (a signed schema change; `schema_version` stays 2).
3. **The key as a credential the agents can reach.** When the key sits beside the database, the key file is a credential identified by its path (service `flowise`, class high), like a wallet folder or Paperclip's `master.key`. An agent that can read it gets `cred_readable`, or `cred_read_and_send` when it can also send data out without asking. No new rule.
4. **The factory setting, assumed.** The finding carries the assumption «Assumed: Flowise's factory setting, which listens on every network interface and lets whoever reaches it first create the owner account.», shown under what RosmarOps does not know. It changes no score. RosmarOps checks no port and no connection.
5. **Usage statistics.** `flowise` joins the closed list of product names usage statistics may carry. The app accepts any name of lowercase letters, digits and hyphens, so it needs no change.

## What was not done, and why

- **The memory of findings does not track the rule**, like `n8n_key_with_data`: it is worked out again on every run from the folder. Adding it to the memory's rule enum would change that schema.
- **The version is not read a second time.** The global npm package `flowise` is already read, name and version only, by the global packages scan, which crosses it with the threat data like any other package. The report has no place for a detected product's version.
- **n8n's folder is not a credential.** The signed proposal says «the same mechanism as n8n's and the wallets'». Today only wallets and Paperclip's key are credentials known by their path; n8n's folder is a resource the finding stands on. Flowise uses both: the folder for its finding, the key file as a credential. Treating n8n's key the same way is a separate decision.

## Texts

English, signed on 2026-12-08: the finding's title, what and step, and the assumption. Proposed in the pull request, to sign: `findings.when.flowise_key_with_data` («If that Flowise instance is for testing and stores no real credentials.»), and the credential's name and impact in the HTML report, `html.cred.flowise.name` («The key to your Flowise credentials») and `html.cred.flowise.impact` («With it anyone can open every credential Flowise stores.»). Spanish is supplied by the owner.
