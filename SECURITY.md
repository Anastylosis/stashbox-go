# Security Policy

## What the client looks after

stashbox-go holds a stash-box API key in memory and sends it only to the server
it was given:

- it is scrubbed from error text;
- a redirect to another host is refused.

What a stash-box answers was submitted by its users: treat names, details and
URLs as untrusted.

## Reporting a vulnerability

Report it privately with
[**Report a vulnerability**](https://github.com/Anastylosis/stashbox-go/security/advisories/new)
under the repository's Security tab; only the maintainers see it. Please do not open a
public issue for anything exploitable. There is no bug bounty program.
