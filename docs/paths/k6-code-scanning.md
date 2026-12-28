# K6: Decide the open code scanning alerts

Issue: [#336](https://github.com/occupysaas/gidora/issues/336), part of [Before 1.0.0](README.md#before-100)

- **Track:** K, Security
- **Size:** Small
- **Needs:** nothing
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Look at each open alert of GitHub's code scanning.
- Fix the real ones, with a test. Close the others with the reason.
- Keep the details out of public tickets, as [SECURITY.md](../../SECURITY.md) asks.

## Out of scope

- Other scanners.

## Code areas

- The files that the alerts name

## Decisions needed

- Whether a new alert should stop a pull request.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/k6-code-scanning.md`.
3. Work on a branch named `k6-code-scanning`. The pull request says `Closes #336`.
