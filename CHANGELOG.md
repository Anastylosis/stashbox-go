# Changelog

Release notes, written by hand once per release; see
[CONTRIBUTING.md](CONTRIBUTING.md#cutting-a-release).

## v0.3.0 (2026-12-31) — many performers, all notifications, the older search

For stash-box v0.10.3, as v0.2.0. Nothing breaks.

- `FindPerformersByID` reads many performers in one request, as `FindScenesByID` does
- `AllNotifications` walks every notification
- `LegacySearchScenes` runs the older scene search, for servers without the one
  `SearchScenes` needs, such as ThePornDB
- `ErrInvalidArgument` is behind every call refused for its arguments before anything is
  sent, so that a mistake can be told from a server's answer with `errors.Is`

## v0.2.0 (2026-12-23) — one shape for searches and filters

Still for stash-box v0.10.3. This release breaks callers of v0.1.0, so that 1.0
does not have to.

Constants say what they belong to. Replace:

| v0.1 | v0.2 |
|---|---|
| `Create`, `Modify`, `Destroy`, `Merge` | `OpCreate`, `OpModify`, `OpDestroy`, `OpMerge` |
| `Matches`, `ReportWrong`, `Withdraw` | `ClaimMatch`, `ClaimWrong`, `ClaimWithdraw` |
| `Abstained`, `Accepted`, `Rejected` | `VotedAbstain`, `VotedAccept`, `VotedReject` |

Calls take a struct, so they can gain options without breaking again:

| v0.1 | v0.2 |
|---|---|
| `SearchScenes(ctx, "x", 1, 20)` | `SearchScenes(ctx, SceneSearch{Term: "x", PerPage: 20})`, with `Scenes` and `Count` in the result |
| `SearchStudios(ctx, "x", 5)` | `SearchStudios(ctx, StudioSearch{Term: "x", Limit: 5})`, with `Studios` in the result |
| `SearchTags(ctx, "x", 5)` | `SearchTags(ctx, TagSearch{Term: "x", Limit: 5})`, with `Tags` in the result |
| `CreateImage(ctx, file)` | `CreateImage(ctx, ImageInput{File: file})` |
| `CreateImageFromURL(ctx, url)` | `CreateImage(ctx, ImageInput{URL: url})` |
| `FindAccounts(ctx, "x", 1, 25)`, `AllAccounts(ctx, "x")` | the same with `AccountFilter{NameOrEmail: "x"}` |
| `FindNotifications(ctx, kind, true, 1, 25)` | `FindNotifications(ctx, NotificationFilter{Type: kind, UnreadOnly: true}, 1, 25)` |

Ethnicity, eye color, hair color, breast type and the notification level have
their own types with constants, such as `EthnicityAsian`. A literal still works
in a comparison or a filter; `new("ASIAN")` becomes `new(EthnicityAsian)`, and a
string variable needs a conversion.

Fixed:

- A walk such as `AllScenes` goes on when the server caps the page, and ends with
  an error when it returns the same page again and again.
- `APIError` has `RetryAfter`, and the API key is taken out of its extensions and
  path too.
- `Me` fails when the server names no user, rather than returning an empty one.
- Now refused, because stash-box ignores them or does harm: trending scenes in
  ascending order, a proposal for an empty scene, changing an edit that destroys
  a record, `UserIDs` in a draft, a new user without `Roles`.

New: `ErrRedirect` for a refused redirect, `WithUserAgent`, and examples.

## v0.1.0 (2026-12-23) — the whole stash-box API

First release, for stash-box v0.10.3. It covers all 36 queries and 65 mutations
that are not deprecated.

- Reading: look up and search scenes, performers, studios, tags and sites, also
  by fingerprint. Large lookups are split to fit the server's limits, and
  iterators such as AllScenes walk any result page by page.
- Contributing: submit fingerprints, drafts, pictures and edits; vote, comment
  and read notifications.
- Moderating and administering: change records directly, and manage edits, sites,
  users and invites.
- Errors tell a refused key, a missing permission and a rate limit apart. The API
  key is never in an error's text and never follows a redirect to another host.
- Filters and writes that stash-box is known to ignore are left out or refused,
  because it reports success all the same.

ThePornDB offers the same API with gaps. Reading from it works with a smaller
scene selection, given in docs/usage.md; writing to it is untested.

No dependencies outside the tests. Needs Go 1.26 or newer. Before 1.0 a minor
version may still break callers, and this file will say how to adapt.
