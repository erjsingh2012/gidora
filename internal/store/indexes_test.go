package store_test

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/store/storetest"
)

// Why these links between tables need no index. Without one, PostgreSQL reads
// the whole table on the left for every deleted row of the other table.
const (
	accounts = "accounts are never deleted, only deactivated"
	settings = "settings, so the table stays small"
	brief    = "rows stay only until the work is done"
)

var unindexed = map[string]string{
	"attachments(author_account_id)":              accounts,
	"automation_rules(actor)":                     accounts,
	"avatars(created_by)":                         accounts,
	"bulk_jobs(owner)":                            accounts,
	"bulk_recipients(change_id)":                  brief,
	"bulk_recipients(issue_id)":                   brief,
	"bulk_recipients(recipient)":                  accounts,
	"comments(author_account_id)":                 accounts,
	"components(lead_account_id)":                 accounts,
	"custom_options(field_id,context_id)":         settings,
	"custom_values(account_id)":                   accounts,
	"custom_values(field_id)":                     "fields are deleted rarely, and an index would slow down every change of a value",
	"field_context_projects(field_id,context_id)": settings,
	"field_parameters(field_id)":                  settings,
	"field_parameters(type_id)":                   settings,
	"field_scheme_items(field_id)":                settings,
	"field_scheme_items(field_id,context_id)":     settings,
	"issue_changes(author_account_id)":            accounts,
	"issue_type_schemes(id,default_type_id)":      settings,
	"issue_votes(account_id)":                     accounts,
	"issue_watchers(account_id)":                  accounts,
	"issues(archived_by)":                         accounts,
	"jira_imports(started_by)":                    accounts,
	"jira_run(started_by)":                        accounts,
	"oidc_attempts(session_hash)":                 brief,
	"permission_default(scheme_id)":               settings,
	"priority_schemes(id,default_priority_id)":    settings,
	"projects(archived_by)":                       accounts,
	"projects(deleted_by)":                        accounts,
	"projects(type_screen_scheme_id)":             settings,
	"projects(workflow_id)":                       settings,
	"role_default(role_id)":                       settings,
	"webhooks(owner)":                             accounts,
	"workflow_drafts(changed_by)":                 accounts,
	"workflow_overrides(type_id)":                 settings,
	"workflow_overrides(workflow_id)":             settings,
	"workflow_schemes(workflow_id)":               settings,
	"workflow_statuses(status_id)":                settings,
	"worklogs(author_account_id)":                 accounts,
	"worklogs(editor)":                            accounts,
}

// An index helps if it starts with the columns of the link. It may leave out
// rows, but only those where one of these columns is empty.
const linksWithoutIndex = `SELECT c.conrelid::regclass || '(' || (SELECT string_agg(a.attname, ',' ORDER BY k.n)
		FROM unnest(c.conkey) WITH ORDINALITY k(number, n) JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.number) || ')'
	FROM pg_constraint c WHERE c.contype = 'f' AND c.connamespace = 'public'::regnamespace AND NOT EXISTS (
		SELECT FROM pg_index i WHERE i.indrelid = c.conrelid AND i.indisvalid
			AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] @> c.conkey
			AND (i.indpred IS NULL OR EXISTS (SELECT FROM pg_attribute a WHERE a.attrelid = c.conrelid AND a.attnum = ANY(c.conkey)
				AND pg_get_expr(i.indpred, i.indrelid) = format('(%I IS NOT NULL)', a.attname))))
	ORDER BY 1`

func TestLinksHaveIndexes(t *testing.T) {
	t.Parallel()
	rows, err := storetest.New(t).Query(t.Context(), linksWithoutIndex)
	if err != nil {
		t.Fatal(err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, link := range found {
		left[link] = true
		if unindexed[link] == "" {
			t.Errorf("%s has no index. Add one, or say in this file why it needs none.", link)
		}
	}
	for link := range unindexed {
		if !left[link] {
			t.Errorf("%s has an index or is gone. Remove it from the list.", link)
		}
	}
}
