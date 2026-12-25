# The app's copy of space-view.v1

`space-view.v1.schema.json` is copied byte for byte from qtorb/rosmarops-app at
commit `0372813c12be09f3207644850f2b719461c38d4f`, file
`tests/fixtures/space-view.v1.schema.json`. The app's `public/space-view.mjs`
`SCHEMA` is the same document without its `$schema`.

On top of that commit, `team_repositories[].files` and
`team_repositories[].files_more` are added as the app's brief BA-141 defines
them: the app's main does not have them yet. When BA-141 is merged, replace
this file from the app's commit, byte for byte, and update the commit above.

Also on top of that commit, `issues[]` and `findings[].issue` are added as
the program writes them (problems, one row each): the app's main does not have
them yet. The app's schema is closed, so until the app accepts both fields a
package that carries them is refused whole. When the app merges them, replace
this file from the app's commit, byte for byte, and update the commit above.

Also on top of that commit, the optional `channel` at the root (`store`,
`homebrew` or `other`: how the program was installed) is added as the program
writes it: the app's main does not have it yet, and its schema is closed, so
until the app accepts the field a package that carries it is refused whole.

`TestAppSpaceViewContract` validates the program's space-view packages against
it, with no network. When the app changes its copy, replace this file from the
new commit and update the commit above.

# The app's copy of usage.v1

`usage.v1.schema.json` is copied byte for byte from qtorb/rosmarops-app at
commit `a02a840`, file `tests/fixtures/usage.v1.schema.json`; the program's
`schemas/usage.v1.schema.json` is the same file.

`TestAppUsageContract` validates the program's usage packages (built by
`usage.Build`) against it and checks that a package with an extra field is
refused, with no network. When the app changes its copy, replace this file from
the new commit and update the commit above.
