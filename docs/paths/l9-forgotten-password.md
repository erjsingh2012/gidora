# L9: Let people reset a forgotten password

Issue: [#343](https://github.com/occupysaas/gidora/issues/343), part of [After 1.0.0](README.md#after-100)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The sign-in page offers a link by email to people who forgot their password. Today an administrator has to send it.
- The answer is the same whether or not the address has an account.
- Requests are limited, like repeated sign-ins.
- Without a mail server, or with passwords turned off, the page doesn't offer it.

## Out of scope

- Signing in by email without a password.

## Code areas

- `internal/auth`
- `web/src`

## Decisions needed

- How long the link works.
- What someone gets who signs in only with a provider.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l9-forgotten-password.md`.
3. Work on a branch named `l9-forgotten-password`. The pull request says `Closes #343`.
