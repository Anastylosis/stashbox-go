# Using stashbox-go

This guide goes by task and does not name every call:
[pkg.go.dev](https://pkg.go.dev/github.com/Anastylosis/stashbox-go) does.

**Reading** · [connecting](#connecting) · [looking things up](#looking-things-up) · [fingerprints](#fingerprints) · [filters](#filters) · [walking everything](#walking-everything) · [searching](#searching) · [choosing the fields](#choosing-the-fields)

**Writing** · [submitting fingerprints](#submitting-fingerprints) · [drafts](#drafts) · [edits](#edits) · [changing records](#changing-records) · [pictures](#pictures)

**The rest** · [notifications](#notifications) · [users](#users) · [ThePornDB](#theporndb) · [errors](#errors)

---

## Connecting

```go
c := stashbox.NewClient("https://box.example.test/graphql", stashbox.WithAPIKey(key))
me, err := c.Me(ctx)
```

The endpoint is the URL Stash calls a stash-box endpoint; `/graphql` is added
when missing. The API key is on your user page on the server. Only `Config`,
signing up and resetting a password work without one.

The default HTTP client gives up after 30 seconds and never retries. Pass your
own with `WithHTTPClient`, and name your program with `WithUserAgent`. A public stash-box is a shared service: keep the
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

`FindScenesByID` and `FindPerformersByID` fetch many records, 40 to a request, and
leave out of their map those the server does not have. An id that is no UUID fails the whole call.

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
land at the end. Sorting by anything many records share, such as a birth date
or a title, is less safe: stash-box does not fix the order among equals, so one
could be missed between two pages. A record that moved between pages is returned once; one
deleted meanwhile can make another slip past unseen.

An unfiltered walk of a large public server is thousands of requests.

## Searching

`SearchScenes`, `SearchPerformers`, `SearchStudios` and `SearchTags` are
full-text searches, best match first.

```go
found, err := c.SearchScenes(ctx, stashbox.SceneSearch{Term: "example title", PerPage: 20})
// found.Scenes is the page, found.Count the number of matches in all
```

- Scenes are found by title, code, date, performer names, and the names and
  aliases of the studio and its parent. **Any** word of the term is enough: the
  scenes matching most words come first, and the count includes the rest.
- Performers are found by name, disambiguation and alias, studios and tags by
  name and alias.

A term that is an id looks that record up instead, deleted or not. So does a
link for scenes and performers, except that deleted scenes are left out and
`Count` for scenes is only what was returned: set `PerPage` high enough. The
server then ignores the page and the gender: page 2 is page 1 again.

## Choosing the fields

Each kind of record has a selection, `SceneFields` and so on, naming what is
fetched. Replace it for a whole client with `WithSceneFields`,
`WithPerformerFields`, `WithStudioFields` or `WithTagFields`:

```go
c := stashbox.NewClient(url, stashbox.WithAPIKey(key),
    stashbox.WithSceneFields(" id duration "))
```

A wider selection does not widen the Go types: a scene's performers, studio and
tags hold a few fields each, and `FindPerformer` or `Execute` gets the rest.

Fields left out stay at their zero value, which looks like the server having no
value. Keep `id`. Two uses: asking for less when walking many records, and
servers that lack a field, which would otherwise refuse the whole query.

## Submitting fingerprints

```go
err := c.SubmitFingerprint(ctx, sceneID, stashbox.FingerprintInput{
    Hash:     stashbox.Hash{Algorithm: stashbox.OSHash, Value: oshash},
    Duration: 1801,
}, stashbox.ClaimMatch)
```

`ClaimWrong` says the hash does not belong to the scene and `ClaimWithdraw` takes
back either claim. `SubmitFingerprints` sends many, 1000 to a request, and
answers for each one.

- `SubmitFingerprint` succeeds for a scene the server does not have, and stores
  nothing. `SubmitFingerprints` reports it.
- A report counts only for a hash somebody submitted.
- The duration is required: without one the server stores nothing.

`MoveFingerprints` and `DeleteFingerprints` are for moderators and act on
everybody's submissions. `FingerprintClusters` finds scenes with similar
phashes.

## Drafts

A draft is an unfinished submission its owner completes on the website. It is
what Stash sends.

```go
id, err := c.SubmitSceneDraft(ctx, stashbox.SceneDraftInput{
    Title:      "Example",
    Studio:     &stashbox.DraftRef{Name: "Example Studio"},
    Performers: []stashbox.DraftRef{{Name: "Example Performer", ID: performerID}},
    Image:      jpeg,
})
```

- Drafts expire; `Expires` says when.
- A studio id the server does not know makes the draft unreadable, and
  `FindDrafts` fails until it is deleted. Give an id only when it came from this
  server.
- `DraftEntity.Known` tells a record the server found from a bare name.

## Edits

Users change records by proposing an edit, which others vote on.

```go
edit, err := c.SubmitSceneEdit(ctx,
    stashbox.EditRequest{Operation: stashbox.OpModify, TargetID: sceneID, Comment: "from the cover"},
    &stashbox.SceneDetails{Title: new("Better Title"), Director: new("")})
```

In the details of an edit:

- nil leaves a field alone;
- a pointer to the zero value, such as `new("")`, clears it;
- a list replaces the whole list, and an empty, non-nil one clears it.

(`new("text")` takes Go 1.26.)

| operation | target | details |
|---|---|---|
| `OpCreate` | none | all of the new record |
| `OpModify` | the record | what changes |
| `OpMerge` | the record to keep, with `MergeSourceIDs` | nil, or what changes too; a tag needs its `Aliases` |
| `OpDestroy` | the record | nil |

`UpdateSceneEdit` and its siblings replace the *whole* proposal, so pass
everything again; the votes so far are dropped.

`FindEdits` filters by user, status, target and your own vote. An `Edit` has the
new values in `Details` and the old in `OldDetails`; lists come as what was
added and removed.

**Check the status.** `ApproveEdit` and `VoteOnEdit` return no error when the
edit was accepted but could not be applied. `Status` is then `EditFailed`, and a
comment on the edit says why.

Before proposing a new record, `FindExistingScenes` and
`FindExistingPerformers` look for it among the records and the pending edits.
The edits include changes to existing records: only one whose `Operation` is
`OpCreate` proposes a new one.

## Changing records

`CreateScene`, `UpdateScene`, `DeleteScene` and their siblings change records at
once, without an edit or a vote, and take the MODIFY role.

- **A direct update empties every list it is not given.** So a nil list is
  refused: read the record first and pass its lists back. `UpdateTag` needs the
  description too.
- `UpdateScene` also replaces the fingerprints, and hands them all to you unless
  `UserIDs` says whose they are.
- An id, a gender or a number cannot be cleared this way; use an edit. A text
  is stored as empty rather than as unknown, which looks the same here.
- **A direct delete is for good.** An edit with `OpDestroy` only marks the record
  deleted.

`UpdateSite` replaces the site: a field left empty is cleared. The two category
updates change only what is set.

## Pictures

`CreateImage` uploads a picture of up to 10 MiB, given as `File`, and returns the
id to put in `ImageIDs`. Given a `URL` it only records the address: the server does not
fetch it, and v0.10.3 holds one such picture at a time.

## Notifications

`FindNotifications`, `UnreadNotifications`, `MarkNotificationRead` and
`MarkAllNotificationsRead` are the bell on the website. `AllNotifications` walks
them all; to mark unread ones as read, collect them first, because each one marked moves
the rest forward a place.
`SetNotificationSubscriptions` replaces what you are told about; the server
silently drops types your role does not allow.

## Users

`User` is what anyone may see. `Account` adds the email, roles and invites, and
only its owner and admins can fetch one. The API key is not selected;
`RegenerateAPIKey` makes a new one, and the old stops working.

- `DeleteUser` leaves the user's pending edits open.
- `UpdateUser` always replaces the roles, so nil is refused.
- `FindAccounts` can only filter by a part of the name or the email.
- Asking to reset the password of an unknown address succeeds.
- Invite codes from `CreateInviteCodes` work once unless `Uses` says otherwise.
  The server takes a missing number as no limit, whatever its schema says;
  `UnlimitedUses` asks for that.

`FindAudits` is the log of what moderators did to edits and comments.

## ThePornDB

ThePornDB offers a part of this API. Checked in December 2026, reading only:

- **Works:** `Me`, `FindScene`, `FindScenesByFingerprints`, `FindPerformer`,
  `FindPerformers`, `FindStudio`, `FindTags`. The total that comes with a list
  counts only the page.
- **Fails there:** `FindScenes` (it answers with no list), `SearchPerformers`
  (status 500).
- **Its own way:** search scenes with `LegacySearchScenes`, and limit 0; it lacks what
  `SearchScenes` calls.
- **Not offered:** the other searches, sites, edits, `Version`, `Config`.
- It has fingerprint submission, drafts and favorites; those are untested.

Its fingerprints have no reports, so scenes need their own selection:

```go
c := stashbox.NewClient(url, stashbox.WithAPIKey(key), stashbox.WithSceneFields(`
    id title details release_date production_date duration director code deleted created updated
    urls { url site { id name } }
    studio { id name parent { id name } }
    tags { id name }
    images { id url width height }
    performers { as performer { id name disambiguation gender deleted } }
    fingerprints { hash algorithm duration submissions user_submitted created updated }`))
```

## Errors

| test | meaning |
|---|---|
| `errors.Is(err, ErrUnauthorized)` | the server rejected the API key (401) |
| `errors.Is(err, ErrForbidden)` | the user lacks the role, or no key was sent |
| `errors.Is(err, ErrRateLimited)` | too many requests (429) |
| `errors.Is(err, ErrRedirect)` | the endpoint moved; use the final URL |
| `errors.Is(err, ErrInvalidArgument)` | refused for an argument |
| `IsRetryable(err)` | 429, 502, 503, 504 or a timeout: looks temporary |

A write that timed out may still have been carried out, so look before sending
it again: a second `CreateScene` makes a second scene.

`*HTTPError` has the status and the start of the body, `*APIError` the GraphQL
messages, and both have `RetryAfter`. An `ErrInvalidArgument`, such as for a blank
id, comes back before the call is sent; the server may refuse others.
