# 0049. Payment keys and wallets within an agent's reach

Date: 2026-12-06

## Context

An agent that can read a payment key or a crypto wallet's key can move money, and a wallet's key cannot be changed the way an API key can: whoever has it owns what the wallet holds. Until 0.23 RosmarOps:

- recognised six payment variable names (`PAYPAL_CLIENT_SECRET`, `PAYPAL_SECRET`, `ADYEN_API_KEY`, `SQUARE_ACCESS_TOKEN`, `BRAINTREE_PRIVATE_KEY`, `BRAINTREE_ACCESS_TOKEN`) only where a value sits under its variable (agent configuration, `.env` files), not in files tracked by git;
- did not recognise Stripe's webhook signing secret (`whsec_…`);
- did not know any wallet key, nor where desktop wallets keep their folders.

The wallet folders were read from each project's own code in December 2026 (vigil `docs/research/`).

## Decision

Decided by Albert (BV-343).

- **Payment keys.**
  - The six names are also built-in patterns, so they are found in project `.env` files, files tracked by git and their history too. Class medium, as before: the name does not tell a production key from a test one.
  - `whsec_` followed by its body is «Stripe webhook secret», class medium: it signs the events Stripe sends, it does not move money. In the HTML report it uses the generic key texts.
  - `sk_test_` is not recognised.
- **Wallet keys found by their value**, where RosmarOps already reads (MCP servers' configuration, `.env` files, git), class high:
  - a Bitcoin private key in WIF, counted only when its base58check checksum holds: «wallet private key»;
  - 64 hex characters, with or without `0x`, only under a variable named `PRIVATE_KEY`, `*_PRIVATE_KEY`, `WALLET_KEY`, `MNEMONIC`, `SEED_PHRASE` or `SEED` (without the name, that shape is any SHA-256): «wallet private key»;
  - a BIP-39 phrase of 12, 15, 18, 21 or 24 words from the English list, counted only when its checksum holds and only under `MNEMONIC`, `SEED_PHRASE` or `SEED`: «wallet recovery phrase». Loose phrases, without one of those names, are not looked for.
- **Wallet folders.** RosmarOps checks whether the folder of six desktop wallets exists, with its owner and permissions, and never opens a file in it nor lists it:

  | Wallet | Windows | macOS | Linux |
  |---|---|---|---|
  | Bitcoin Core | `%LOCALAPPDATA%\Bitcoin` | `~/Library/Application Support/Bitcoin` | `~/.bitcoin` |
  | Geth | `%LOCALAPPDATA%\Ethereum`, `%APPDATA%\Ethereum` | `~/Library/Ethereum` | `~/.ethereum` |
  | Electrum | `%APPDATA%\Electrum`, `%LOCALAPPDATA%\Electrum` | `~/.electrum` | `~/.electrum` |
  | Solana CLI | `%USERPROFILE%\.config\solana` | `~/.config/solana` | `~/.config/solana` |
  | Foundry | `~\.foundry\keystores` | `~/.foundry/keystores` | `~/.foundry/keystores` |
  | Hardhat (keystore) | `%APPDATA%\hardhat-nodejs\Config` | `~/Library/Preferences/hardhat-nodejs` | `$XDG_CONFIG_HOME/hardhat-nodejs` or `~/.config/hardhat-nodejs` |

  On Windows both Geth and both Electrum folders are candidates: telling which one the wallet uses would mean listing them. The options that move a wallet's folder (`-datadir`, `ELECTRUMDIR`, …) are not followed. A trust test checks the scanner only calls `os.Stat` and names no wallet file.
- **The graph.** A wallet folder that exists is a `credential` node of type `private_key`, `identified_by: path`, class high. An agent that can read the folder (a read rule on the folder, `folder/` or `folder/**` included) reaches it. `graph.v2` does not change.
- **The rule.** `wallet_reachable` replaces `cred_read_and_send` and `cred_readable` for a wallet folder: red when the agent can also send data out without a person approving, yellow when it can only read. Group credential; family Key. It proposes no action.
- **The score.** The index goes to version 8: `wallet_reachable` weighs 20 when red and 8 when yellow, with no ×1.5 for radius, and 0 before version 8.
- **Invariant 3.** A wallet recovery phrase's preview shows no characters at all, only its number of words (`recovery phrase · 12 words`): four letters are enough to know a word of the BIP-39 list. The invariant's text in CLAUDE.md, `docs/trust-model.md` and the README changes to: «The preview must be: first 4 chars + ` ... ` + last 4 chars of the matched value; for a wallet recovery phrase, no characters at all, only the number of words. Never the full value. Never the middle. Tested.» The trust tests fail if any word of a made-up phrase appears in any output.
- **Texts.** The English and Spanish texts of `wallet_reachable`, as signed. The three labels («Stripe webhook secret», «wallet private key», «wallet recovery phrase») are in the code, like the other credential labels, and are not translated.
- **Schemas.** `wallet_reachable` enters `report.v2`'s rule enum, the only schema change ([changelog](../../schemas/v2/CHANGELOG.md)).

## Consequences

- A computer with one of the six wallets, within reach of an agent, shows a wallet finding and a lower score: the index is at version 8.
- A wallet folder RosmarOps does not know, or moved with an option, is not reported. A key inside a wallet folder is not reported by its value: the folder is never opened.
- The rules version stays at 6, so the next run compares with the previous one; a wallet finding shows as new.
- The usage statistics (`usage.v1`), while they are on (after their notice was shown, unless the person turned them off; ADR 0067), count `wallet_reachable` like any other rule code (`rules.AllRules`): the code and how many, never which wallet.
