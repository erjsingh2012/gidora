# W9: Tables in the text editor

Issue: [#352](https://github.com/occupysaas/gidora/issues/352), part of [After 1.0.0](README.md#after-100)

- **Track:** W, Issues
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Add, change and delete tables in descriptions and comments.
- A text with a table from the API or an import can be edited and loses nothing.
- It works with the keyboard, on a phone and from right to left.

## Out of scope

- Formulas and sorting.

## Code areas

- `web/src/richtext`

## Decisions needed

- Which parts of the published document format are supported, such as merged cells.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/w9-tables.md`.
3. Work on a branch named `w9-tables`. The pull request says `Closes #352`.
