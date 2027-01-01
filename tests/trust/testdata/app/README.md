# The app's copy of space-view.v1

`space-view.v1.schema.json` is copied byte for byte from qtorb/rosmarops-app at
commit `37f005574ffdc92b739fbe0cfda65160c3a42bd4`, file
`tests/fixtures/space-view.v1.schema.json`. The app's `public/space-view.mjs`
`SCHEMA` is the same document without its `$schema`. That commit is deployed
on app.rosmarops.com and admits every field the program sends, the optional
`findings[].fix_kind`, `findings[].target_agent_id`, `findings[].service` and
`issues[].id` included.

`TestAppSpaceViewContract` and `TestTeamRepositoryAppContract` validate the
program's space-view packages against it, with no network. The app's schema is
closed: a package with a field it does not know is refused whole. So when the
program is to send a new field, the app adds it first; then replace this file
from the app's new commit, byte for byte, and update the commit above
(docs/how-to/release.md).

# The app's copy of usage.v1

`usage.v1.schema.json` is copied byte for byte from qtorb/rosmarops-app at
commit `a02a840`, file `tests/fixtures/usage.v1.schema.json`; the program's
`schemas/usage.v1.schema.json` is the same file.

`TestAppUsageContract` validates the program's usage packages (built by
`usage.Build`) against it and checks that a package with an extra field is
refused, with no network. When the app changes its copy, replace this file from
the new commit and update the commit above.
