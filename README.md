# stashbox-go

A Go client for the GraphQL API of a [stash-box](https://github.com/stashapp/stash-box)
server, the kind of shared metadata database StashDB runs on.

To talk to a [Stash](https://stashapp.cc) server instead, see
[stash-go](https://github.com/Anastylosis/stash-go).

```go
import "github.com/Anastylosis/stashbox-go"

c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey(key))

matches, err := c.FindScenesByFingerprints(ctx, [][]stashbox.Hash{
    {{Algorithm: stashbox.OSHash, Value: "00000000000000a1"}},
})
```

## What it gives you

- **No dependencies** outside the tests, and **your HTTP client**:
  `WithHTTPClient` takes whatever retry, proxy and timeout behaviour your
  program has.
- **Filters that filter.** stash-box accepts some 16 filters it never applies,
  so a query for green eyes returns everybody. Those are not in the Go types,
  and a filter it would drop for being empty is an error.
- **Errors you can branch on**: `ErrUnauthorized`, `ErrForbidden`,
  `ErrRateLimited`, `IsRetryable`.
- **The API key stays put**: never in an error's text, never carried to
  another host by a redirect.
- **Batches and pages done for you**: lookups by id or fingerprint are split
  to fit the server's limit, and `AllScenes` and its siblings walk any result
  as a Go iterator.

## What it covers

Reading scenes, performers, studios, tags and sites: by id, by name, by
fingerprint, by filter and by full-text search; the server's version and
settings, and who the API key belongs to.

That is **23 of stash-box's 36 queries and 0 of its 65 mutations**, not
counting deprecated ones. A test keeps that sentence true. Edits, drafts,
fingerprint submissions, notifications and administration are still to come.

`Execute` runs any query with the same transport, auth and errors.

## Which stash-box it works against

| stashbox-go | stash-box |
|---|---|
| unreleased | v0.10.3 |

`TestedStashBoxVersion` holds the same. Servers that imitate stash-box's API
may lack fields it selects, and GraphQL then refuses the whole query;
`WithSceneFields` and its siblings replace the selection. See
[docs/usage.md](docs/usage.md#choosing-the-fields).

## Documentation

- [docs/usage.md](docs/usage.md) — the API, call by call
- [docs/design.md](docs/design.md) — why it is shaped this way
- [docs/testing.md](docs/testing.md) — how the tests check it against the real thing
- [CONTRIBUTING.md](CONTRIBUTING.md) — adding to it, and cutting a release

## Status

Before 1.0, and the Go API may still change between minor versions.

## License

MIT — see [LICENSE](LICENSE). `testdata/schema/` is stash-box's own schema,
MIT too, used only by the tests and not part of what `go get` downloads.
