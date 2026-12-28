# I12: Translate the messages for pictures and categories

Issue: [#337](https://github.com/occupysaas/gidora/issues/337), part of [Before 1.0.0](README.md#before-100)

- **Track:** I, Languages and accessibility
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The 26 languages that can fall behind each lack the 26 messages that came with [A16](https://github.com/occupysaas/gidora/issues/224). Translate them.
- One AI model translates and another one checks, as for the other languages.
- `npm run check:locales` reports nothing missing or outdated.

## Out of scope

- New languages.
- A review by native speakers.

## Code areas

- `web/src/locales`
- `docs/translations`

## Decisions needed

- Whether a release may go out while messages are missing.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/i12-translate-new-messages.md`.
3. Work on a branch named `i12-translate-new-messages`. The pull request says `Closes #337`.
