# E8: Try the macOS and Windows programs, and a restore

Issue: [#342](https://github.com/occupysaas/gidora/issues/342), part of [Before 1.0.0](README.md#before-100)

- **Track:** E, Release
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Start the released programs for macOS and Windows, sign in and use the demo.
- Restore a backup on another computer by following the README only, with files in the database and in a bucket.
- Correct the README where it doesn't work or isn't clear.
- 1.0.0 doesn't wait for this. Until it is done, the known gaps say so.

## Out of scope

- Signing the programs.

## Code areas

- `README.md`
- `cmd/gidora`

## Decisions needed

- Which versions of macOS and Windows count.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/e8-try-programs-and-backup.md`.
3. Work on a branch named `e8-try-programs-and-backup`. The pull request says `Closes #342`.
