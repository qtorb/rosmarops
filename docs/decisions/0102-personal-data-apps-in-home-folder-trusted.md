# 0102. Personal-data apps named in home_folder_trusted, Windows only

Date: 2027-01-01

Extends [0069](0069-home-folder-trusted.md) (an agent that trusts the home, Downloads or Desktop folder) and follows the pattern of [0049](0049-payment-and-wallet-keys.md) (wallet folders found by their existence alone).

## Context

`home_folder_trusted` says that an agent trusts the person's home folder, so a session opened there reaches everything inside it. It cannot say what that is: RosmarOps reads only the agent's list, never the folder. The person has no way to weigh it.

Some desktop apps keep messages, mail, browsing history or sign-ins in a folder of the profile, at a place their vendor documents. On Windows several protect that data only with DPAPI, which does not keep one app of the same user from another; Telegram Desktop without a local passcode protects it with no secret at all. An agent that trusts the home folder reaches those folders.

The reading of these apps, with the sources for each path, is the research note of 31 December 2026 («lectura CTO-122»). Albert signed it on 1 January 2027, and then option A: the list stays in memory.

## Decision

- **What is checked.** On Windows, whether each of thirteen folders of ten apps exists, with `os.Stat` and nothing else:

  | App | Folder |
  |---|---|
  | Signal | `%APPDATA%\Signal` |
  | Telegram Desktop | `%APPDATA%\Telegram Desktop\tdata`, `%APPDATA%\Telegram Desktop UWP\tdata` |
  | Slack | `%APPDATA%\Slack`, `%LOCALAPPDATA%\Packages\91750D7E.Slack_8she8kybcnzg4\LocalCache\Roaming` |
  | Discord | `%APPDATA%\discord` |
  | Chrome | `%LOCALAPPDATA%\Google\Chrome\User Data` |
  | Edge | `%LOCALAPPDATA%\Microsoft\Edge\User Data` |
  | Brave | `%LOCALAPPDATA%\BraveSoftware\Brave-Browser\User Data` |
  | Firefox | `%APPDATA%\Mozilla\Firefox\Profiles` |
  | Thunderbird | `%APPDATA%\Thunderbird\Profiles` |
  | Outlook | `Documents\Outlook Files`, `%LOCALAPPDATA%\Microsoft\olk` |

  Only paths with an official or code source are on the list. The list is `Layout.PersonalAppDirs` in `internal/agentdirs`; the reader is `internal/scan/personalapps`.
- **Where the folders come from.** The roaming and local application data folders and Documents are asked of Windows with `SHGetKnownFolderPath` (`knownfolders.ResolveApps`), never read from the environment, so a folder the person moved is found where it is.
- **What is never done.** Nothing inside a folder is opened, listed or read. A network path is never asked about: a folder Windows places on a mapped network drive or at a `\\server\share` path is dropped before any question, because asking about it would open a connection to that server.
- **macOS and Linux: nothing.** The list is empty on both, whatever folders it is given, and the application data folders are not resolved there. On a Mac, asking about some of these folders may show a system privacy prompt; that has to be tried on a real Mac before the Mac paths are added.
- **What the person sees.** When the home folder's finding has at least one app inside that folder, the HTML report and the Workspace add one sentence to «What it means», with the product names joined by commas:
  - en: «Apps with personal data within reach on this computer: {apps}.»
  - es: «Aplicaciones con datos personales a su alcance en este ordenador: {apps}.»

  With no app, the sentence is not there. No other text changes. The Markdown report, the AI export and the findings window do not name the apps.
- **In memory only.** The list is `Params.Apps`, with `json:"-"`. It is not in `report.v2.json`, `report.json`, the state, the findings memory or the graph. It is in the HTML pages and, encrypted, in the results package. A report read back (the findings window, the confirmation window) has no list.
- **Errors say only their kind.** An error other than «not there» is `access denied` or `stat failed`, at most one of each, in the `personal_apps` scope; never the path or the app.
- **No schema changes.** `report.v2`, `graph.v2` and `space-view.v1` are unchanged: the sentence goes in `what_it_means`, which is free text.

## Consequences

- An agent that trusts the home folder now says what is within its reach, without RosmarOps ever looking inside those folders.
- Only an app's folder is known, not whether it holds an account or what is in it. A folder left by an uninstalled app counts as the app.
- The finding keeps its colour and weight 0; no index version changes.
- Adding an app, or the Mac paths, is a change to `PersonalAppDirs` with its source ([how to](../how-to/add-a-personal-data-app.md)); the Mac paths need the test on a real Mac first.

## Tests

- `tests/trust/personal_apps_test.go`: the folders are found with everything inside locked; the reader's code uses only `os.Stat` and the error values `fs.ErrNotExist` and `fs.ErrPermission`, nothing walks or globs, and no string names a file of an app; off Windows the list is empty and the reader has one caller; the sentence is in the HTML and the space view with apps, nowhere else, and nowhere without apps.
- `cmd/rosmarops/personalapps_test.go`: a whole review where asking about some folders fails; no file RosmarOps writes, other than the HTML pages and the sealed package, carries an app's name or folder.
- Unit tests of the list, the reader, the rule (only apps inside the trusted folder), `knownfolders.Inside` and `IsUNC`.
