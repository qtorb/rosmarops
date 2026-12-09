# 0053. OpenCode's built-in browser

Date: 2026-12-09

## Context

OpenCode 2.4.0 (23 Nov 2026) added a built-in browser to its desktop app. It can import the person's sign-ins and history from Chrome, Edge, Firefox or Safari into one persistent profile, and the agent can read and drive the same pages. A session the agent drives there acts as the person on those sites.

The import is a menu action, not a setting, and the browser's settings are kept in the app's database (`drafts.sqlite`), which RosmarOps never opens. Without opening anything, only three things can be known: that the desktop app is there, that the browser's profile folder exists (the browser has been used), and whether OpenCode's configuration denies the browser to the agent.

Sources, read at the latest release, anomalyco/opencode v2.5.0 (`e6b216fd`, 2026-12-09):

- the app's data folder is Electron's `appData` joined with the app id `ai.opencode.desktop` (`packages/desktop/src/main/lifecycle/configure.ts:51-55`, `identity.ts:12-17`);
- the profile is the persistent partition `opencode-browser` (`packages/gui-plugins/src/browser/profile/index.ts:48-49`);
- a rule that denies `browser` refuses each browser call, and `ask` makes each one prompt (`packages/plugin-browser/README.md`; `src/machine.ts:18, 587`: the action is `browser`, the resource the operation).

Electron v44.9.1, the version OpenCode 2.5.0 pins, keeps a persistent partition in `<sessionData>/Partitions/<name>`, `sessionData` being `userData` by default (`shell/browser/electron_browser_context.cc:385-392`, `shell/common/electron_paths.cc:47-49`). Its `appData` is `%APPDATA%` on Windows, `~/Library/Application Support` on macOS and `$XDG_CONFIG_HOME` or `~/.config` on Linux (`shell/common/electron_paths.h`, `electron_paths.cc`).

## Decision

Signed by Albert on 2026-12-08 at 05:51 (0.24 proposal, point 5, which replaces what was signed on 2026-12-02); the Spanish texts at 06:48. Built in BV-356.

- **What is checked:** with `os.Lstat` only, that `<appData>/ai.opencode.desktop` and `<appData>/ai.opencode.desktop/Partitions/opencode-browser` are folders, not links. Nothing in them is opened or listed, and `drafts.sqlite` is never touched. The beta app (`ai.opencode.desktop.beta`) is not checked.
- **The rule `opencode_browser_available`:** OpenCode's agent has the finding when the profile folder exists and OpenCode's configuration, read as in ADR 0052, does not deny it the browser. Denied means: in the user's and the managed files, the last rule on every use of `browser` (an action pattern that matches `browser`, on every resource) is `deny`, or a `tool.use` policy denies every use of it. `ask` is not a denial. A project's own files are not counted: a browser denied in one project is still available in the others.
- **Level and weight:** yellow, weight 0. RosmarOps cannot tell whether sign-ins were imported, so the finding is shown and not counted; the index stays at version 8. It is in the «agent configuration» group and the «agent» family of the report.
- **Texts**, signed, in English and Spanish: `html.headline`, `html.meaning` and `html.fix.opencode_browser_available`, without parameters.
- **Schema:** the rule enum of `report.v2` adds `opencode_browser_available` (signed). `schema_version` stays 2; `graph.v2` does not change.
- **The factory pass** has no browser profile: a profile is what the person did with the app, not a product default, so the factory scores do not change.

## Consequences

- A computer where OpenCode's desktop browser has been used shows one more yellow finding for OpenCode, unless its configuration denies the browser. With weight 0, its score changes only through its band: an OpenCode with no other yellow or red finding goes from «contained» to «open gaps», as with every yellow finding of weight 0.
- The finding does not say whether sign-ins were imported, from which browser, or whether «Share sign-ins with remote servers» is on: that is only in the profile and the app's database.
- The desktop app alone does not make OpenCode present: the finding needs OpenCode's agent, found by its configuration folder.
- In the same change, the factory pass also takes out OpenCode 2.x's ordered rules and policies (ADR 0052), as it already took out the 1.x permission map.
