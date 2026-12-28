# H6: Programs with an account of their own

Issue: [#345](https://github.com/occupysaas/gidora/issues/345), part of [After 1.0.0](README.md#after-100)

- **Track:** H, Webhooks and apps
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- An administrator creates an account for a program, gives it roles like a person, and it signs in with its secret (RFC 6749, 4.4).
- It can't use the web app and has no email.
- Its changes carry its name.
- The [study of apps](../designs/h5-app-study.md) says why this comes first.

## Out of scope

- Installing apps made for Jira.
- Dynamic registration.

## Code areas

- `internal/auth`
- `docs/oauth.md`

## Decisions needed

- Whether such an account can be an assignee or be mentioned.
- How a secret is replaced without a break.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/h6-program-accounts.md`.
3. Work on a branch named `h6-program-accounts`. The pull request says `Closes #345`.
