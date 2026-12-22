## What

<!-- One or two sentences: what does this change do? -->

## Why

<!-- The problem it solves or the behavior it fixes. Link issues. -->

## Checklist

- [ ] `go test ./...` passes — the suite must stay hermetic, driving `httptest` stubs and reaching no real server
- [ ] `golangci-lint run` clean
- [ ] New or changed calls are checked on the dev rig (`dev/reset.sh && dev/test.sh`)
- [ ] Docs updated if the surface changed (README, docs/usage.md, docs/design.md)
