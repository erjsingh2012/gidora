# I13: Try Gidora with a screen reader

Issue: [#341](https://github.com/occupysaas/gidora/issues/341), part of [Before 1.0.0](README.md#before-100)

- **Track:** I, Languages and accessibility
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Nobody has done this yet. Go through what the [accessibility design](../designs/i5-accessibility-pass.md) lists, with at least one screen reader.
- Fix small barriers. Open an issue for each larger one.
- Say in the known gaps what was tried, and with what.
- 1.0.0 doesn't wait for this. Until it is done, the known gaps say so.

## Out of scope

- A formal audit.

## Code areas

- `web/src`
- `docs/known-gaps.md`

## Decisions needed

- Which screen readers and browsers count.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/i13-screen-reader.md`.
3. Work on a branch named `i13-screen-reader`. The pull request says `Closes #341`.
