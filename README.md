# stashbox-go

[![CI](https://github.com/Anastylosis/stashbox-go/actions/workflows/ci.yml/badge.svg)](https://github.com/Anastylosis/stashbox-go/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/Anastylosis/stashbox-go/branch/master/graph/badge.svg)](https://codecov.io/gh/Anastylosis/stashbox-go)
[![Go Reference](https://pkg.go.dev/badge/github.com/Anastylosis/stashbox-go.svg)](https://pkg.go.dev/github.com/Anastylosis/stashbox-go)
[![Release](https://img.shields.io/github/v/release/Anastylosis/stashbox-go)](https://github.com/Anastylosis/stashbox-go/releases/latest)

A Go client for the GraphQL API of a [stash-box](https://github.com/stashapp/stash-box)
server, the kind of shared metadata database StashDB runs on.

To talk to a [Stash](https://stashapp.cc) server instead, see
[stash-go](https://github.com/Anastylosis/stash-go).

## Install

```sh
go get github.com/Anastylosis/stashbox-go
```

It needs Go 1.26 or later. The package is called `stashbox`.

## Quick start

The API key is on your user page on the server.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Anastylosis/stashbox-go"
)

func main() {
	ctx := context.Background()
	c := stashbox.NewClient("https://box.example.test/graphql",
		stashbox.WithAPIKey(os.Getenv("STASHBOX_API_KEY")), stashbox.WithUserAgent("example/1.0"))

	// One entry per file, with every hash you have of it.
	matches, err := c.FindScenesByFingerprints(ctx, [][]stashbox.Hash{
		{{Algorithm: stashbox.OSHash, Value: "00000000000000a1"}},
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range matches[0] {
		fmt.Println(s.ReleaseDate, s.Title)
	}
}
```

More [examples](https://pkg.go.dev/github.com/Anastylosis/stashbox-go#pkg-examples) are on
pkg.go.dev, and [docs/usage.md](docs/usage.md) goes through the API by task.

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
- **Writes that say what they lose.** stash-box answers yes to some calls it
  drops, and empties what an update leaves out. Where that can be known
  beforehand, the call is refused before anything is sent.

## What it covers

The whole API: looking up and searching scenes, performers, studios, tags and
sites; submitting fingerprints, drafts and edits; voting and commenting;
notifications; and what moderators and admins do to records, users and invites.

That is **36 of stash-box's 36 queries and 65 of its 65 mutations**, not
counting deprecated ones. A test keeps that sentence true.

`Execute` runs any query with the same transport, auth and errors.

## Which stash-box it works against

| stashbox-go | stash-box |
|---|---|
| v0.1 to v0.3 | v0.10.3 |

`TestedStashBoxVersion` holds the same. Servers that imitate stash-box's API
may lack fields it selects, and GraphQL then refuses the whole query;
`WithSceneFields` and its siblings replace the selection. ThePornDB is one, and
[docs/usage.md](docs/usage.md#theporndb) says what works there.

## Documentation

- [docs/usage.md](docs/usage.md) — the API by task
- [pkg.go.dev](https://pkg.go.dev/github.com/Anastylosis/stashbox-go) — every call and type
- [CHANGELOG.md](CHANGELOG.md) — what changed in each release
- [docs/design.md](docs/design.md) — why it is shaped this way
- [docs/testing.md](docs/testing.md) — how the tests check it against the real thing
- [CONTRIBUTING.md](CONTRIBUTING.md) — adding to it, and cutting a release

## Status

Before 1.0, and the Go API may still change between minor versions.

## License

MIT — see [LICENSE](LICENSE). `testdata/schema/` is stash-box's own schema,
MIT too; only the tests use it, and it is never compiled into your program.
