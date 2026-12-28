# L10: Try SCIM with a real provider

Issue: [#351](https://github.com/occupysaas/gidora/issues/351), part of [After 1.0.0](README.md#after-100)

- **Track:** L, Single sign-on
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Find out whether zeroauthy can send SCIM. If not, use another provider that can be run in CI.
- Create, change and deactivate people and groups from it.
- Correct what doesn't work, and add the steps to the guide.

## Out of scope

- Groups inside groups.

## Code areas

- `compat`
- `docs/single-sign-on.md`

## Decisions needed

- Which provider.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/l10-scim-provider.md`.
3. Work on a branch named `l10-scim-provider`. The pull request says `Closes #351`.
