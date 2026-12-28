# A28: More commands of jira-cli

Issue: [#349](https://github.com/occupysaas/gidora/issues/349), part of [After 1.0.0](README.md#after-100)

- **Track:** A, REST API
- **Size:** Medium
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Make these work: `issue worklog`, `issue watch`, `issue unlink`, `issue view --comments`, and the date words of `issue list`.
- Try `epic list`, `epic add`, `epic remove`, `sprint add` and `sprint close`.
- CI covers each command that works.

## Out of scope

- Changes to jira-cli itself.

## Code areas

- `compat/jira-cli.sh`
- `docs/compat/clients.md`

## Decisions needed

- Which operations of version 2 of the API are answered, as some commands need them.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a28-more-jira-cli.md`.
3. Work on a branch named `a28-more-jira-cli`. The pull request says `Closes #349`.
