# Security policy

Report a security problem in private. Don't open a public issue for one.

## How to report

Email **security@occupysaas.com**, or use
[private vulnerability reporting](https://github.com/occupysaas/gidora/security/advisories/new)
on this repository.

Say which version or commit you used, how to reproduce the problem, and what an
attacker gains. Don't include:

- passwords, tokens or keys that work
- real people's data
- the address or account details of a live site

If a credential has leaked, revoke it first. Please wait until a fixed release
is published before describing the problem in public. We'll say when that is.

## Supported versions

| Version | Security fixes |
| --- | --- |
| The latest release, from 1.0.0 on | Yes, while it is the latest |
| The release before that | For 90 days after the newer release |
| Pre-releases, and anything else | No |

A published version is never replaced. The fix is a new release.
Pre-releases are not patched. Fixes for them come with the next release.

## How soon

One person maintains Gidora, so these are targets, not a contract.

- We confirm that a report arrived within 7 days.
- If someone who is not signed in can read or change other people's data, or take over an account: a fix, or a way to block it, within 30 days.
- Any other security problem: a fix in the next release, and within 90 days.
