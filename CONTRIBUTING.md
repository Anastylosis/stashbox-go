# Contributing

## Adding to it

The goal is the whole API. A wrapped call has a typed signature, a short doc
comment, an offline test, a live test on the dev rig and a place in
[docs/usage.md](docs/usage.md). Read the server's code for each call: its
schema leaves out limits and names things it ignores (see
[docs/design.md](docs/design.md)).

Before sending a change:

```sh
go test ./... && golangci-lint run
dev/reset.sh && dev/test.sh
```

`go test ./...` must pass without a network. Test data is invented: `.test`
domains, made-up names. Comments in the code stay short; explanations go in
`docs/`. A dependency is fine where it does a job better than code written here
would.

## Cutting a release

Release notes are written by hand, once per release, in `CHANGELOG.md`; nobody
writes them per commit.

1. Draft from the commits since the last release:

   ```sh
   git log --reverse --format='- %s' "$(git describe --tags --abbrev=0)"..HEAD
   ```

2. Add `## vX.Y.Z (YYYY-MM-DD) — a few words` at the top of `CHANGELOG.md` and
   say what changed for someone using the library. Commit it as
   `changelog for vX.Y.Z`.
3. Tag with that section as the message, signed, and push the tag:

   ```sh
   v=vX.Y.Z
   { echo "$v"; echo; awk -v h="## $v " 'index($0, h) == 1 {f = 1; next} /^## v/ {f = 0} f' CHANGELOG.md; } |
       git tag -s "$v" -F -
   git push origin "$v"
   ```

A published version cannot be withdrawn: the module proxy keeps it.
