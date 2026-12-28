-- Categories group projects in the list. Names are unique without regard to case.
CREATE TABLE project_categories (
    id          bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    name        text NOT NULL,
    description text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX project_categories_name ON project_categories (lower(name));

-- A picture is a number: 1 to 13 name one of the fixed drawings (1 to 6 for
-- priorities), 10000 and up a row of avatars.
ALTER TABLE projects ADD COLUMN category_id bigint REFERENCES project_categories ON DELETE SET NULL,
    ADD COLUMN avatar_id bigint NOT NULL DEFAULT 1;
CREATE INDEX projects_category ON projects (category_id) WHERE category_id IS NOT NULL;
ALTER TABLE users ADD COLUMN avatar_id bigint NOT NULL DEFAULT 1;
ALTER TABLE issue_types RENAME COLUMN icon TO avatar_id;
ALTER TABLE issue_types ALTER COLUMN avatar_id TYPE bigint;
ALTER TABLE priorities ALTER COLUMN icon TYPE bigint;
-- The writer of the administration log reads the column by name.
SELECT audit_table('fields','issue_types','id','name','avatar_id','description');

-- Uploaded pictures, already cropped, scaled to 128 x 128 and written again as
-- PNG: nothing of the uploaded file is kept. Each belongs to exactly one owner
-- and goes with it.
CREATE TABLE avatars (
    id            bigint GENERATED ALWAYS AS IDENTITY (START WITH 10000) PRIMARY KEY,
    project_id    bigint REFERENCES projects ON DELETE CASCADE,
    issue_type_id integer REFERENCES issue_types ON DELETE CASCADE,
    account_id    text REFERENCES users ON DELETE CASCADE,
    priority_id   integer REFERENCES priorities ON DELETE CASCADE,
    content       bytea NOT NULL CHECK (octet_length(content) <= 2097152),
    format        text NOT NULL DEFAULT 'png' CHECK (format = 'png'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    created_by    text REFERENCES users ON DELETE SET NULL,
    CHECK (num_nonnulls(project_id, issue_type_id, account_id, priority_id) = 1)
);
CREATE INDEX avatars_project ON avatars (project_id) WHERE project_id IS NOT NULL;
CREATE INDEX avatars_issue_type ON avatars (issue_type_id) WHERE issue_type_id IS NOT NULL;
CREATE INDEX avatars_account ON avatars (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX avatars_priority ON avatars (priority_id) WHERE priority_id IS NOT NULL;

-- The projects a person opened in the web app lately; the newest 20 are kept.
CREATE TABLE recent_projects (
    account_id text NOT NULL REFERENCES users ON DELETE CASCADE,
    project_id bigint NOT NULL REFERENCES projects ON DELETE CASCADE,
    seen_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, project_id)
);
CREATE INDEX recent_projects_seen ON recent_projects (account_id, seen_at DESC);
CREATE INDEX recent_projects_project ON recent_projects (project_id);
