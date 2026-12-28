# A29: Move issues to another project in bulk

Issue: [#353](https://github.com/occupysaas/gidora/issues/353), part of [After 1.0.0](README.md#after-100)

- **Track:** A, REST API
- **Size:** Large
- **Needs:** nothing

## Scope

If this seems to need more, raise it on the issue rather than widening the item.

- Choose issues in the search and move them to another project.
- Ask for what the new project needs, such as a type, a status or required fields.
- The old key keeps leading to the issue.
- Sub-tasks, links, files, comments and history come along.

## Out of scope

- Undoing a move.

## Code areas

- `internal/issues`
- `web/src`

## Decisions needed

- What happens to sprints, versions, components and security levels that the new project doesn't have.
- Which published operations it follows.

## How to start

1. Claim the issue (see [Claiming](README.md#claiming)).
2. Settle the decisions above in `docs/designs/a29-move-issues.md`.
3. Work on a branch named `a29-move-issues`. The pull request says `Closes #353`.
