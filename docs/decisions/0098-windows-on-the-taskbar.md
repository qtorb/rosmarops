# 0098. RosmarOps's windows show as RosmarOps on the taskbar

Date: 2026-12-31

Extends [0094](0094-start-window.md) (the start window).

## Context

RosmarOps's windows on Windows are WinForms drawn by `powershell.exe`: the start window, the findings window, connect, «Scan my network», usage statistics, the problem windows and the folder picker of the first use. Each sets the icon of `rosmarops.exe` on its form, but the taskbar groups a window under the identity of the process that owns it, its AppUserModelID. These processes had none of their own, so the taskbar showed PowerShell's icon. This happened with the Microsoft Store package as well as with the `.exe` of the release.

The start window's progress line also showed «claude-code-project». That is the scanner's label for the Claude Code files of a repository. It had no display name, and the line listed labels, not products. The same mistake could also show Claude Code twice.

## Decision

1. **Every window sets its process's AppUserModelID before it makes its form.** Each window script starts with `winpkg.TaskbarScript`. It reads one line from the standard input and calls `SetCurrentProcessExplicitAppUserModelID` before the script creates anything that draws. The line is base64 of `{"appid", "relaunchicon"}` (`winpkg.WindowIdentity`). The folder picker gets the same line as the first line of its input.
2. **The identity, in each case.** `rosmarops.exe` works it out and sends it, because it is the process the MSIX manifest starts (`internal/winpkg/taskbar.go`).
   - **From its package:** the value `GetCurrentApplicationUserModelId` gives `rosmarops.exe`, when it is RosmarOps's own application (`<family>!RosmarOps`, the manifest's `<Application Id>`, checked by a test). Nothing is set on the window: the taskbar takes the icon from the package.
   - **Without package identity** (the `.exe` of the GitHub release), or with any other value: the fixed `RosmarOps.RosmarOps`. Each form's window also gets `System.AppUserModel.RelaunchIconResource`, set to `<path of rosmarops.exe>,-1`. That is the program's icon, RT_GROUP_ICON 1 as `tools/winres` writes it. The window also gets `System.AppUserModel.ID` with the same value, because Windows uses the relaunch icon only on a window that has its own AppUserModelID. These two properties are set when the form's window is made, and again whenever it is made anew.
3. **Nothing is written outside the PowerShell process.** No registry key, no shortcut, no change to the manifest, no file. The calls into `shell32` (`SetCurrentProcessExplicitAppUserModelID`, `SHGetPropertyStoreForWindow` and the window's `IPropertyStore`) come from a class built in memory with `System.Reflection.Emit`, as the findings map already does. No compiler runs, so `Add-Type` writes no temporary files. If any of it fails, the window shows as before.
4. **Agent names in the progress line.** The scanner's label `claude-code-project` has the display name «Claude Code», the name Claude Code already had. The line lists each display name once, so a product read under two labels shows once. No text changed in the message catalog. A test checks that every label the Windows scanner can give an MCP source has a display name.

## Consequences

- `writeWindow` (`cmd/rosmarops/windowidentity_windows.go`) sends every window's script with the identity in front of it.
- On the `verify-windows` job, `TestTaskbarIdentityOnWindows` runs the real bootstrap on Windows PowerShell 5.1 and reads back, in both cases, the process's AppUserModelID and the form window's two properties.

## Not covered

- The folder picker's dialog is a window of its own that the script does not get hold of. It takes the process's AppUserModelID, but not the relaunch icon. Without package identity, that dialog can still show the icon of `powershell.exe`.
- `System.AppUserModel.RelaunchCommand` and its display name are not set. Pinning a RosmarOps window that runs without package identity is not covered.
- The console windows RosmarOps runs in (a review from the console, the integrity question) belong to the console host, not to RosmarOps.
