# How to add a personal-data app

When an agent trusts the home folder, `home_folder_trusted` names the desktop apps with personal data whose folder is there: Signal, Chrome, Outlook and the others on the list ([ADR 0102](../decisions/0102-personal-data-apps-in-home-folder-trusted.md)). This page adds an app, or another folder of an app already on the list.

## Before you start

- Adding an app changes what RosmarOps asks the system about and what the report says. It needs the owner's approval and a line in the ADR.
- Take the folder from the vendor's own help or from the app's source code, and cite the page or the file and the date in a comment. A folder found only in a third party's write-up does not go on the list.
- A folder, never a file inside it. RosmarOps asks only whether the folder exists; it never opens, lists or reads anything in it.
- Windows only. The list is empty on macOS and Linux until asking about those folders has been tried on a real computer, to see whether the system shows a privacy prompt.

## Steps

1. **The code.** In `internal/agentdirs/personalapps.go`, add a constant `App<Name>` with a stable code in lower case (`signal`, `telegram_desktop`). An app already on the list keeps its code.
2. **The folder.** In `PersonalAppDirs`, add an `add(App<Name>, base, elems...)` line. The base is one of the three folders Windows gives: `roaming` (`%APPDATA%`), `local` (`%LOCALAPPDATA%`) or `docs` (Documents). If the app needs another folder, add it to `knownfolders.AppFolders`, asked of Windows with `SHGetKnownFolderPath` and dropped when it is on the network, never read from the environment. Cite the source in the comment above the function.
3. **The name.** In `internal/report/orchestrator.go`, add the product name to `personalAppNames`. It is a product name, not a translated text.
4. **Tests.**
   - Add the folder to the expected list in `TestPersonalAppDirs` (`internal/agentdirs`).
   - Add the code to the apps `TestPersonalAppFoldersNeverOpened` (`tests/trust`) must find. If the app's files have names of their own, add them to that test's `names`, so no string in the reader or the list names them.
   - Run `go test ./internal/agentdirs/ ./internal/scan/personalapps/ ./internal/rules/ ./tests/trust/ ./cmd/rosmarops/`.
5. **Docs.** Add the row to the table in ADR 0102, or write a new ADR if the change is more than a row.

## What you must not do

- Open, list or read anything in the folder, or use a wildcard or a file's extension to find it.
- Name the path or the app in an error: the reader keeps only the error's kind.
- Write the list anywhere: it is in memory only, with `json:"-"` on `Params.Apps`.
