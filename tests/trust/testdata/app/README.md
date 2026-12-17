# The app's copy of space-view.v1

`space-view.v1.schema.json` is copied byte for byte from qtorb/rosmarops-app at
commit `0372813c12be09f3207644850f2b719461c38d4f`, file
`tests/fixtures/space-view.v1.schema.json`. The app's `public/space-view.mjs`
`SCHEMA` is the same document without its `$schema`.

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
