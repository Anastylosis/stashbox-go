# Changelog

Release notes, written by hand once per release; see
[CONTRIBUTING.md](CONTRIBUTING.md#cutting-a-release).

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
