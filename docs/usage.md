# Using stashbox-go

## Connecting

```go
c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey(key))
me, err := c.Me(ctx)
```

The endpoint is the URL Stash calls a stash-box endpoint; `/graphql` is added
when missing. The API key is on your user page on the server. Only `Config`
works without one.

The default HTTP client gives up after 30 seconds and never retries. Pass your
own with `WithHTTPClient`. A public stash-box is a shared service: keep the
number of requests in flight low.

A redirect is followed only when it keeps the host, the method and https (or
moves from http to https). Any other is an error, because following it would
hand the API key to another host or turn the query into a GET.

## Looking things up

`Find…` calls for one record return `(record, found, err)`; not finding it is
no error.

```go
scene, found, err := c.FindScene(ctx, id)
studio, found, err := c.FindStudioByName(ctx, "Example Studio")
tag, found, err := c.FindTagByNameOrAlias(ctx, "example")
```

- Lookups by id also return **deleted** records, with `Deleted` set. A
  performer merged into another has `MergedIntoID`.
- Lookups by name ignore case and want the whole name. Aliases count only in
  `FindTagByNameOrAlias`.
- What the server does not know is the zero value: `""`, `0` or a nil pointer.
- Dates are text, because they may be partial: `2020-05-01`, `2020-05` or
  `2020`.

`FindScenesByID` fetches many scenes, 40 to a request, and leaves out of its
map those the server does not have.

## Fingerprints

```go
matches, err := c.FindScenesByFingerprints(ctx, [][]stashbox.Hash{
    {{Algorithm: stashbox.OSHash, Value: oshash}, {Algorithm: stashbox.PHash, Value: phash}}, // file 1
    {{Algorithm: stashbox.OSHash, Value: other}},                                             // file 2
})
// matches[0] has the scenes for file 1, matches[1] those for file 2
```

- A scene matches when any of the file's hashes does. How far apart phashes
  may be is the server's setting, 0 by default.
- The server takes 40 files in a request; longer lists are split.
- MD5 is refused: stash-box ignores it in lookups. Anything over 16 digits is
  refused too, since the server reads it as the hash 0.
- A match is what users submitted, and can be wrong. Compare
  `Fingerprint.Submissions` with `Reports`, and `Duration` with your file.

## Filters

```go
filter := stashbox.SceneFilter{
    ReleaseDate: &stashbox.DateFilter{Compare: stashbox.GreaterThan, Value: "2020-01-01"},
    TagIDs:      &stashbox.IDFilter{Match: stashbox.MatchAll, IDs: []string{tagA, tagB}},
}
scenes, total, err := c.FindScenes(ctx, filter, 1, 50)
```

Every field set must match. Deleted records are left out.

- `Title`, `Name` and the like match any part, ignoring case. `%` and `_` are
  wildcards there, as in SQL.
- `URL` matches the whole link exactly, whatever stash-box's schema says.
- `NotEquals` leaves out records without a value, as SQL does.
- Dates compare as text, so `2020` comes before `2020-01-01`.
- `NetworkID` covers a studio and those directly under it, no deeper.

**Filters stash-box ignores.** Its schema lists these, but v0.10.3 never looks
at them, and a query using one returns everything:

| query | ignored |
|---|---|
| scenes | `production_date`, `alias` |
| performers | `alias`, `eye_color`, `hair_color`, `height`, `cup_size`, `band_size`, `waist_size`, `hip_size`, `breast_type`, `career_start_year`, `career_end_year`, `tattoos`, `piercings` |
| tags | `text` |

They are not in the Go types. To find a performer by alias, use
`SearchPerformers`; for the rest, filter what you get. A live test notices when
the server starts applying one.

`Criteria` is merged last into the input sent, for a server that knows more
filters.

## Walking everything

```go
for scene, err := range c.AllScenes(ctx, filter) {
    if err != nil {
        return err
    }
    // …
}
```

Requests are made as the loop goes, 100 records each, and stop when it does.
Unless the filter sorts, the oldest records come first, so ones added meanwhile
land at the end. A record that moved between pages is returned once; one
deleted meanwhile can make another slip past unseen.

An unfiltered walk of a large public server is thousands of requests.

## Searching

`SearchScenes`, `SearchPerformers`, `SearchStudios` and `SearchTags` are
full-text searches, best match first.

- Scenes are found by title, code, date, performer names, and the names and
  aliases of the studio and its parent. **Any** word of the term is enough: the
  scenes matching most words come first, and the count includes the rest.
- Performers are found by name, disambiguation and alias, studios and tags by
  name and alias.

A term that is an id looks that record up instead, deleted or not, and so does
a link for scenes and performers. The server then ignores the page and the
gender: asking for page 2 returns the same record again.

## Choosing the fields

Each kind of record has a selection, `SceneFields` and so on, naming what is
fetched. Replace it for a whole client with `WithSceneFields`,
`WithPerformerFields`, `WithStudioFields` or `WithTagFields`:

```go
c := stashbox.NewClient(url, stashbox.WithAPIKey(key),
    stashbox.WithSceneFields(" id duration "))
```

Fields left out stay at their zero value, which looks like the server having no
value. Keep `id`. Two uses: asking for less when walking many records, and
servers that lack a field, which would otherwise refuse the whole query.

## Errors

| test | meaning |
|---|---|
| `errors.Is(err, ErrUnauthorized)` | the server rejected the API key (401) |
| `errors.Is(err, ErrForbidden)` | the user lacks the role, or no key was sent |
| `errors.Is(err, ErrRateLimited)` | too many requests (429) |
| `IsRetryable(err)` | 429, 502, 503, 504 or a timeout: worth trying again |

`*HTTPError` has the status, the start of the body and `RetryAfter`;
`*APIError` has the GraphQL messages. Errors about an argument, such as a blank
id, come back before anything is sent.
