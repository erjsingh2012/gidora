# H7: Cards of programs on issues

Issue: [#346](https://github.com/occupysaas/gidora/issues/346), part of [After 1.0.0](README.md#after-100)

- **Track:** H, Webhooks and apps
- **Size:** Medium
- **Needs:** [H6](h6-program-accounts.md)

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A program sends data for an issue, and Gidora draws it as a card.
- A program never sees or shows more than its account may.
- The [study of apps](../designs/h5-app-study.md) describes the cards.

## Out of scope

- Frames with a program's own page.
- Code of others in the app.

## Code areas

- `internal`
- `web/src/issues`
- `api/overlay.json`

## Decisions needed

- What a card can hold, and how many an issue shows.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h7-program-cards.md`.
3. Work on a branch named `h7-program-cards`. The pull request says `Closes #346`.
