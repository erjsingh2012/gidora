# A16: Pictures and categories for projects

[Issue 224](https://github.com/occupysaas/gidora/issues/224)

## Why

Projects in the list look alike: only the key and the name tell them apart. A picture
makes them easy to find, and categories group them. People have no picture at all, and
the documented checks for keys and names, the list of recent projects and the project
types are missing from the API.

**Done means:** a project shows a picture, either one of the fixed drawings or one that
was uploaded; projects can be grouped by category; people pick a picture from the fixed
drawings; the 25 operations of the brief answer as Jira's descriptions say.

Out of scope: templates for projects.

## Decision 1: how uploaded pictures are made safe

W5 already makes pictures safe for previews, and the same code does it here:

- **Only PNG, JPEG and GIF** are read, with Go's own decoders. The content decides, not
  the name or the type in the request. WebP, SVG and everything else is refused with
  400: Go has no WebP decoder and an SVG can hold scripts.
- **The same ceilings as previews:** more than 200 million decoded bytes is refused
  before decoding, the first frame of a GIF is read, a camera's rotation note is applied.
  The whole upload is at most 2 MB; a larger one gets 413 before it is decoded. Two
  pictures at a time at most, as in W5.
- **Cropped from the top left, scaled and written again.** `x` and `y` (in pixels of the
  uploaded picture) default to 0 and `size` defaults to the smaller side, so the square
  starts at the top left. The web app sends none of them, so its uploads start at the
  top left too; moving the square is left for later (`docs/known-gaps.md`).
  The square is scaled down, never up, to 128 × 128 and **always written as PNG**
  (`format=png` is then always true for uploads). **The uploaded bytes are not kept**,
  so nothing else of the original survives: no metadata, no script, no hidden part.
- **Kept in the database**, in `avatars` (ids from 10000): the picture is small and
  always shown, so it doesn't go to the bucket W8 adds for files.
- **Served sizes** are names, not pixels: `xsmall`, `small`, `medium`, `large`, `xlarge`
  are 16, 24, 32, 48 and 128 pixels; a missing `size` is 128; anything else is 400.
  Uploads are always served as PNG and the fixed drawings as SVG, whatever `format`
  says, with the right `Content-Type`; an unknown `format` is 400. These pixel values
  and the format rule are our own (the descriptions give none) and are listed in
  `docs/compat/decisions.md`. Pictures carry the same careful headers as attachments:
  they are pictures from people and SVG.
- An avatar uploaded to a project, issue type or priority belongs to it and can be
  deleted; the fixed drawings cannot.

## Decision 2: what is stored

- `avatars (id, project_id, issue_type_id, account_id, priority_id, content, format,
  created_at, created_by)` — one row per uploaded picture, with **one nullable owner
  column per kind** (`ON DELETE CASCADE`, and a check that exactly one is set), so a
  picture goes with its owner. `content` is the stored PNG.
- Each owner keeps `avatar_id bigint`: 1 to 13 name a fixed drawing, 10000 and up name a
  row of `avatars`. `projects` and `users` get the column with default 1; `issue_types`
  keeps its existing column (renamed from `icon` to `avatar_id`); `priorities` keeps its
  `icon` as the same column, with its own six drawings (1 to 6, merged in #272).
- `project_categories (id, name, description)`: the name is unique without regard to
  case; `projects.category_id` references it and is set to null when a category goes.
- `recent_projects (account_id, project_id, seen_at)`: written only when a person opens
  a project in the web app — `getProject` with a browser session, not with API tokens or
  OAuth programs — at most once every few minutes for the same person and project; the
  newest 20 are kept for each person. If recording fails, the read still succeeds.

## Decision 3: the fixed drawings

- Every type but priority has the same 13 drawings the web app already has for issue
  types, numbered 1 to 13. No new art. Priorities keep their own six drawings, 1 to 6,
  and don't get the 13. `getAllSystemAvatars` lists them for the type it is given, with
  `id`, `fileName`, `isSystemAvatar: true` and the `urls`; an unknown type is 400.
- A new project, person or issue type shows drawing 1 until another is chosen. In the
  web app the first letter of the name is shown until a picture is chosen.
- `avatarUrls` appears on projects and people with the four sizes the contract names
  (16, 24, 32 and 48).

## Decision 4: who may do what

| Operation | Who |
|---|---|
| `getAllSystemAvatars`, `getAvatarImageByType`, project types | anyone, also without a token |
| `getAvatars`, `getAllProjectAvatars`, `getAvatarImageByOwner`, `getAvatarImageByID` | who may see the project, issue type or priority; for an issue type's custom picture, who can browse at least one project that uses the type; for a person, anyone signed in; 404 when the caller may not see the picture; a fixed drawing by ID to anyone, and 401 for a stranger by owner |
| `createProjectAvatar`, `updateProjectAvatar`, `deleteProjectAvatar` | who administers the project |
| `createIssueTypeAvatar`, `storeAvatar` (every type), `deleteAvatar` | server administrators |
| Category reads | anyone signed in; creating, changing and removing | server administrators |
| `getRecent` | the signed-in person's own list |
| `validateProjectKey`, `getValidProjectKey`, `getValidProjectName` | anyone signed in |
| a person's own picture | themselves, from the fixed drawings, through the people settings |

`updateProjectAvatar` takes the avatar `id` in the body. `deleteProjectAvatar` and
`deleteAvatar` refuse a fixed drawing with 400, and an avatar that belongs to another
owner with 404. Deleting the avatar a project shows falls back to drawing 1.

## Decision 5: categories, recent and types

- A category's `id` is text in the contract (`10000` and up); a project that names an
  unknown category on create or update gets 400. `categoryId: null` clears it. The
  project's answer carries `projectCategory` when it has one.
- `getRecent` answers at most 20 projects, newest seen first, only those the person can
  still see. A project in the trash is left out.
- Gidora has one project type, `software`: both lists answer it, the by-key operations
  answer it for `software` and 404 otherwise, and the accessible ones need a sign-in.
- `validateProjectKey` answers 200 with `errors.projectKey` when the key is taken or
  isn't a valid key; `getValidProjectKey` makes one up from the key it is given (or
  `ABC`), padded or trimmed to a key that is free; `getValidProjectName` does the same
  for a name and is 404 when nothing can be made of the text.
- Changes to categories and pictures are recorded in the administration log;
  `audit_table('projects', …)` gets its whole column list again, copied from the newest
  one plus ours.

## What changes

Two migrations, the next two numbers after the latest on `main` (0097 and 0098 when this was agreed; `main` is at 0102 today, so 0103 and 0104); `internal/avatars`
(pictures, fixed drawings, the operations), `internal/projects` (category, avatar and
recent columns, the checks and the category operations), `internal/issuetypes` and
`internal/priorities` (avatar column), `internal/people` (a person's picture), the
contract groups `A16` in `api/operations.json`, the mock, and the web: a picture (or the
first letter) in the project list and dialog, grouping by category, a categories page
for administrators, the picture of a person in the people pages.

## Tests

Upload PNG, JPEG and GIF; refuse WebP, SVG, a broken file, more than 2 MB and more than
200 million bytes; check the crop from the top left, the rotation, that the stored
bytes are PNG and carry no metadata; fixed drawings and custom ones, choosing, deleting
and the fallback; each permission above; categories with projects in them; recent order
and visibility; the three key and name checks. In the browser: the list grouped by
category, pictures in the dialog and the settings, the first letter until a picture is
chosen, a person's picture.
