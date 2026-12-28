# H8: An example program and a guide

Issue: [#347](https://github.com/occupysaas/gidora/issues/347), part of [After 1.0.0](README.md#after-100)

- **Track:** H, Webhooks and apps
- **Size:** Small
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- A small program without dependencies that signs in with OAuth and receives webhooks.
- A guide that explains it step by step.
- CI runs it against each version.

## Out of scope

- A library for programs.

## Code areas

- `docs/oauth.md`
- `compat`

## Decisions needed

- What the example does, and in which language it is written.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h8-example-program.md`.
3. Work on a branch named `h8-example-program`. The pull request says `Closes #347`.
