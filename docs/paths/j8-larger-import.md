# J8: Try a larger import from Jira

Issue: [#350](https://github.com/occupysaas/gidora/issues/350), part of [After 1.0.0](README.md#after-100)

- **Track:** J, Jira import
- **Size:** Medium
- **Needs:** nothing
- **Notes:** maintainer-only

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- The only real import had 66 issues and one person. Repeat it with thousands of made-up issues, several people, sprints and files.
- Interrupt it and resume it.
- Record what differs in `docs/compat/observations/`, and fix it.

## Out of scope

- Anyone else's site.

## Code areas

- `internal/jira`
- `docs/import-from-jira.md`

## Decisions needed

- How to fill the site with made-up data within Jira's limits.

## How to start

1. This item is reserved for the maintainer.
2. Settle the decisions above in `docs/designs/j8-larger-import.md`.
3. Work on a branch named `j8-larger-import`. The pull request says `Closes #350`.
