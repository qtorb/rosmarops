# 0084. The space package says how the program was installed

Date: 2026-12-23

## Context

The space offers everybody a link to download the latest version. Somebody who installed RosmarOps from the Microsoft Store and follows it ends up with two copies of the program: the Store's and the downloaded one. The space cannot tell them apart, because nothing it receives says how the program was installed.

The program already works that out for the usage statistics (`usageChannel` in `cmd/rosmarops/cmd_usage.go`): the Microsoft Store's own package, checked the same way the integrity check does (`winpkg.IdentityIsOwn`: RosmarOps's own package family name, and the executable inside the package's installed folder); a Homebrew cellar in the executable's path; or anything else.

## Decision

- The space package (`space-view.v1`) gets an optional field at its root, `channel`, with one of `store`, `homebrew` or `other`.
- It is the same detection the usage statistics use. Nothing new is read: the process's package identity and the path of its own executable.
- It is always the real channel. The usage statistics replace it with `internal` on an installation marked as the RosmarOps team's; the space package does not, since the space of a team member must also offer the right way to update.
- It does not depend on the answer about usage statistics. It travels inside the encrypted package that the person already decided to send to their own space, and nowhere else.
- A value outside the three is left out, never written.
- `schema_version` stays `space-view.v1`. A package written before still validates.

## Consequences

- The field is one of three codes. It carries no path, no package name and no version.
- A space whose own schema is closed and does not know the field refuses a package that carries it, whole. The space has to accept `channel` before a version of the program that writes it is released.
- A test package built for a pull request counts as `store` while it keeps the Store's package name and publisher, and as `other` once it has a name of its own.
