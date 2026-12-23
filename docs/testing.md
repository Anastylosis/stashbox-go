# Testing

```sh
go test ./...                   # offline, against stubs
dev/reset.sh && dev/test.sh     # live, against a throwaway stash-box
```

## Offline

`schema_test.go` checks every request the tests send against the stash-box
schema in `testdata/schema/`, query and variables alike, so a misspelt field
fails the run even though the stub would have answered. More tests compare the
library with that schema:

- every selected field has a place in its Go type, at every depth, and back;
- every field, filter and input in the schema is used, or excluded with a
  reason;
- the constants are exactly the server's enum values;
- the README's coverage numbers are right.

`TestSent` and `TestLookups` pin the exact variables of single calls, which the
schema cannot tell: a swapped pair of ids is valid too.

`TestSweepOfEveryMethod` finds the client's methods by reflection and checks
that each reports a broken server and keeps the API key out of its error.

stash-box writes some defaults as `False`, which is not valid GraphQL; the
files are kept as they are and corrected as they load.

## The dev rig

`dev/reset.sh` wipes and starts a stash-box v0.10.3 with its database on
`http://localhost:9996`, seeds invented records, and writes
`dev/credentials.env` (ignored by git) with the login, two API keys and the ids
of what it made. It needs Docker, `curl`, `jq` and `openssl`. The first run
builds the Postgres image, which takes a few minutes: stash-box needs two
extensions no stock image has. That image is for amd64 only.

Docker Hub has no tags for stash-box releases, so `dev/docker-compose.yml` pins
the image by digest.

The rig holds a scene with every field filled, a sparse one, a deleted one, 240
fillers for paging, a performer with another merged into it, a studio and its
parent, and a second user who may only read. A Mailpit on
`http://localhost:9995` catches the mail the server sends.

The live suite (`-tags integration`) depends on those records and writes to the
server, so it skips unless `STASHBOX_RIG=1`. `integration_test.go` reads;
`integration_writes_test.go` makes its own records and users and deletes them
again, so the suite can be repeated. Edits and audit entries stay behind. After
a failed run, start over with `dev/reset.sh`. CI runs the same two commands.

It never runs against a public server.

## A new stash-box release

`stash-box-release.yml` runs the live suite against a new release every Monday
and opens an issue with what failed and what changed in the schema. The same
here, with `RIG_VERSION=v0.11.0` set for each: `dev/reset.sh`, `dev/test.sh` and
`dev/diff.sh`. The rig then runs the image tagged `latest`, which is the newest
release.

1. Replace the directory in `testdata/schema/` and `TestedStashBoxVersion`, and
   run the tests: they list what no longer fits.
2. Read what changed in the server's query code, not only its schema.
3. Put the new digest in `dev/docker-compose.yml` and run the live suite.
