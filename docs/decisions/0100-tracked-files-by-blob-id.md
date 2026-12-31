# 0100. Tracked files the index vouches for are not opened twice

Date: 2026-12-31

Extends [0074](0074-one-read-per-tracked-file.md) (one read per tracked file).

## Context

The tracked-files check caches each content's secret matches for the run. The key is the SHA-256 of the bytes read ([ADR 0074](0074-one-read-per-tracked-file.md)). To get that key, the check opened and read every tracked file, the binary ones with no listed extension included. That happened in every worktree and clone of a repository, even when the same content had been read a moment before.

On one Windows computer a worktree had 11,178 tracked files. 5,642 of them were skipped as binary, 4,153 were cache hits, and only 3 were scanned for secrets, yet the reads took 58.6 seconds of its 60. Seven worktrees of one repository and two of another ran out of time.

Albert signed the change below on 31 December 2026.

## Decision

- **The index tells what it knows.** The listing is now `git ls-files -v -s --debug --full-name`. `--debug` adds the size and modification time the index recorded for each file. This only reads the index: git compares nothing with the working tree, so no filter or other program of the repository's configuration runs. One more git call, `git rev-parse --git-path index`, finds the index file. Its time is read before the listing.
- **When the index vouches for a file**, RosmarOps trusts the blob id without opening the file. It decides this the way git itself does without reading the file. All of these must hold:
  - the entry is normal: not assume-unchanged, not skip-worktree, not in a conflict;
  - it is a regular file, not a link;
  - its size and modification time on disk, from one `Lstat`, are the ones the index recorded;
  - that time is older than the index file's, so the entry is not racily clean;
  - the recorded size is not 0.
- **The blob id keeps the verdict.** The run's cache keeps, for a vouched file, what it turned out to be when it was read: binary, or its matches. The key is the blob id and the size. The size is part of the key because one blob can be checked out as different bytes, for example after line-ending conversion. A vouched file whose blob and size are already in the cache is not opened or hashed: the cache answers. Every other file is read as before, and a file that changed on disk is read too.
- **Unchanged.**
  - What counts as binary: an extension of the list, or a NUL byte in the first 8,000 bytes of what was read.
  - The 2 MB limit, the 60 seconds per repository, every limit of invariant 6, and what is found.
  - The cache still lives in memory for one run only; nothing of it is written to disk.
- **The run log** adds `files_opened` and `blob_id_hits` to the tracked-files lines.

## Consequences

- In a repository with worktrees, only the first one reads each distinct content. A repeated file inside one repository is also read once.
- `TestTrackedFilesAnsweredByBlobID` builds a repository of 4,003 tracked files and three worktrees. They include binary files with no listed extension, repeated contents, a secret, an uncommitted change with a secret, a change of the same size, and an assume-unchanged file changed on disk. The findings are the same with and without blob ids. Files opened drop from 16,012 to 1,952 and read_ms from 83 to 24, on a Linux runner.
