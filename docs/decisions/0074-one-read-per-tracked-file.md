# 0074. One read per tracked file, and the cheap repository checks first

Date: 2026-12-19

Extended by [0100](0100-tracked-files-by-blob-id.md): a file the index vouches for, already read in the run, is not opened again.

## Context

Each repository runs seven checks: hooks, `core.hooksPath`, the secrets in tracked files, the secrets in the history, `.env` files tracked, `package.json` lifecycle scripts and workflows, under one 60-second limit per repository (invariant 6).

The tracked-files check kept a cache of the secret matches of each content, shared by the worktrees and clones of one repository in a run. Its key was the blob id in git's index and the size on disk. To know whether the index still described a file, the check first computed the set of files that differ from the index (`gitLsFilesModified`): it opened every tracked file up to 2 MB and hashed it, then opened the same files a second time to scan them. That first pass opened files inside the forced-exclusion folders (`node_modules`, `dist` and the rest of invariant 5) and files that are binary by their extension, which the scan itself skips by name without opening. Every other tracked file was opened twice.

A worktree with `core.autocrlf=true` has CRLF lines where the index has LF ones, so every file looked changed and the cache was never used there.

The tracked-files and history checks are the slow ones. They ran before `.env` files, lifecycle scripts and workflows, so a repository that ran out of time lost those three cheap checks too.

## Decision

Signed by the owner on 2026-12-19 (options A and B of the time study of that day).

**A. The cache key is the content read.** The tracked-files check opens each tracked file once, with the read the scan already made, and keys the cache by the SHA-256 of those bytes. A content already scanned in the run, in another worktree or clone, is matched from the cache; a file changed on disk has another key and is scanned on its new bytes. `gitLsFilesModified` and the blob-id key are removed. The check still never opens a tracked file inside a forced-exclusion folder or a file that is binary by its extension, and it still never asks git whether a file differs from the index (that would run the repository's clean filter).

**B. The cheap checks first.** The order is: hooks, `core.hooksPath`, `.env` files tracked, lifecycle scripts, workflows, then the tracked files and the history. The limits do not change.

No schema change, no new write, no new text.

## Consequences

- `tests/trust/no_excluded_open_test.go` runs a review under strace and fails if the program opens a tracked file inside a forced-exclusion folder or a tracked binary by extension, or opens any other tracked file more than once. It failed on the code before this change.
- Two worktrees with `core.autocrlf=true` now share the cache (`TestTrackedCache_AutocrlfWorktreesShare`).
- The tracked-files log line no longer has `ls_files_modified_ms`.
- Hashing the bytes read costs one SHA-256 per file, instead of a second open and a git blob hash.
