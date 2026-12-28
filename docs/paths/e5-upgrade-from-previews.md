# E5: Check upgrades from every preview

Issue: [#335](https://github.com/occupysaas/gidora/issues/335), part of [Before 1.0.0](README.md#before-100)

- **Track:** E, Release
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- CI upgrades from 0.1.0 only. Do the same from 0.2.0-rc.1 and 1.0.0-rc.1, as the release text promises that these keep everything.
- Compare the answers before and after, as the check for 0.1.0 does.

## Out of scope

- A way back to an older version.

## Code areas

- `scripts/smoke-upgrade.sh`
- `.github/workflows/ci.yml`

## Decisions needed

- Whether each start is a job of its own, so that every job stays within 15 minutes.
- Which releases stay in the check after 1.0.0.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/e5-upgrade-from-previews.md`.
3. Work on a branch named `e5-upgrade-from-previews`. The pull request says `Closes #335`.
