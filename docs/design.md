# Design

## The server's code decides, not its schema

stash-box's schema promises more than the server does: filters that are never
applied, a "like" match that is an exact one, limits that are not mentioned.
What this library documents was read in the server's source and is checked on a
real server by the live suite.

A filter that is silently dropped matches everything, which is the worst way to
fail. So filters the server ignores are absent from the Go types, and a filter
it would drop for being empty or using an unsupported comparison is an error
before anything is sent.

## One tested release

The selections name fields directly, and GraphQL refuses a whole query over one
unknown field. Supporting a range of versions would mean asking each server for
its schema first. Instead each minor version targets one stash-box release, in
the README's table and in `TestedStashBoxVersion`.

Other software offers the same API with gaps. That is what the replaceable
selections are for; such servers are otherwise untested.

## Iterators rather than whole lists

A public stash-box holds hundreds of thousands of scenes. `AllScenes` returns
an iterator, so memory stays flat and stopping early stops the requests.

## Found, not found

One-record lookups return a `found` value, as in stash-go: an unknown id is an
ordinary answer from a shared database, not a failure.

## Selections left out

`Performer.scenes` stops at 10 records without saying so; `FindScenes` with
`PerformerIDs` does not. `Performer.studios` costs the server a query per
performer, so it has its own call, `PerformerStudios`. The rest of what is not
selected is listed in `TestSelectionsCoverTheSchema` with its reason.

## Versioning

Versions describe the Go API. A new stash-box target is a minor version, as is
new surface; before 1.0 a minor version may also break callers, and the
changelog then says how to adapt. The text of the `…Fields` constants and the
set of struct fields grow with the server and are not part of the promise.
