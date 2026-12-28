# A27: People's pictures in the app, and unused uploads

Issue: [#348](https://github.com/occupysaas/gidora/issues/348), part of [After 1.0.0](README.md#after-100)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The web app shows the drawing that someone chose beside their name. Now only programs that use the API do.
- The dialogs list the pictures uploaded to a project, issue type or priority, and can delete them.
- A limit for how many each can have.

## Out of scope

- Uploading a picture of a person.

## Code areas

- `web/src`
- `internal/avatars`

## Decisions needed

- What is shown until someone chooses a drawing.
- The limit, and what happens at it.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a27-peoples-pictures.md`.
3. Work on a branch named `a27-peoples-pictures`. The pull request says `Closes #348`.
