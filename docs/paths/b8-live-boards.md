# B8: Show other people's changes on boards and issues

Issue: [#344](https://github.com/occupysaas/gidora/issues/344), part of [After 1.0.0](README.md#after-100)

- **Track:** B, Boards
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- An open board, backlog or issue shows what others change without a reload.
- It uses the connection that notifications have already.
- Nobody learns about an issue that they can't see.
- What someone is typing or dragging is never lost.

## Out of scope

- Editing a text together.
- Showing who else is looking.

## Code areas

- `internal/notifications`
- `web/src/boards`
- `web/src/issues`

## Decisions needed

- What the server sends: that something changed, or the change itself.
- How it works with many people on a large board.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/b8-live-boards.md`.
3. Work on a branch named `b8-live-boards`. The pull request says `Closes #344`.
