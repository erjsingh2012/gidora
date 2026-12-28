package metadata

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/api"
)

// Type is an issue type. Icon is the number of a drawing in the web app.
type Type struct {
	Entry
	Icon    int
	Level   int  // see the constants
	Default bool // for new issues, in the project that it was read for
}

// The levels of types. An epic is above other issues, and a sub-task below one.
const (
	SubtaskLevel  = -1
	StandardLevel = 0
	EpicLevel     = 1
)

// ReadTypes returns the issue types that viewer may know.
func ReadTypes(ctx context.Context, db Querier, viewer string) ([]Type, error) {
	rows, err := db.Query(ctx, `SELECT id, name, description, avatar_id, level FROM issue_types
		WHERE id IN (SELECT visible_issue_types($1)) ORDER BY id`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (t Type, err error) {
		err = row.Scan(&t.ID, &t.Name, &t.Description, &t.Icon, &t.Level)
		return t, err
	})
}

// ProjectTypes returns the types that projects offer, in the order people see
// them. Without IDs it does so for every project that viewer sees.
func ProjectTypes(ctx context.Context, db Querier, viewer string, projects ...int64) (map[int64][]Type, error) {
	rows, err := db.Query(ctx, `SELECT p.id, t.id, t.name, t.description, t.avatar_id, t.level, t.id IS NOT DISTINCT FROM s.default_type_id
		FROM projects p JOIN issue_type_schemes s ON s.id = p.issue_type_scheme_id
		JOIN issue_type_scheme_items i ON i.scheme_id = s.id JOIN issue_types t ON t.id = i.type_id
		WHERE p.id IN (SELECT visible_projects($1)) AND (cardinality($2::bigint[]) = 0 OR p.id = ANY($2)) ORDER BY i.position, t.id`,
		viewer, append([]int64{}, projects...))
	if err != nil {
		return nil, err
	}
	all := map[int64][]Type{}
	var project int64
	var t Type
	_, err = pgx.ForEachRow(rows, []any{&project, &t.ID, &t.Name, &t.Description, &t.Icon, &t.Level, &t.Default}, func() error {
		all[project] = append(all[project], t)
		return nil
	})
	return all, err
}

// NewProjectTypes returns the types that a new project offers.
func NewProjectTypes(ctx context.Context, db Querier) ([]Type, error) {
	rows, err := db.Query(ctx, `SELECT t.id, t.name, t.description, t.avatar_id, t.level, t.id IS NOT DISTINCT FROM s.default_type_id
		FROM issue_type_schemes s JOIN issue_type_scheme_items i ON i.scheme_id = s.id JOIN issue_types t ON t.id = i.type_id
		WHERE s.id = 1 ORDER BY i.position, t.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (t Type, err error) {
		err = row.Scan(&t.ID, &t.Name, &t.Description, &t.Icon, &t.Level, &t.Default)
		return t, err
	})
}

// LockTypes keeps the types and what projects offer as they are, or for a change,
// keeps everyone else away from them. Take this lock after those of projects,
// screens, issues and workflows, and before that of resolutions.
func LockTypes(ctx context.Context, tx pgx.Tx, change bool) error {
	lock := "pg_advisory_xact_lock_shared"
	if change {
		lock = "pg_advisory_xact_lock"
	}
	_, err := tx.Exec(ctx, "SELECT "+lock+"(hashtext('issue types'))")
	return err
}

// FindType returns the type with this ID, or if id is empty, with this name.
func FindType(all []Type, id, name string) (Type, bool) {
	for _, t := range all {
		if id != "" && strconv.Itoa(t.ID) == id || id == "" && strings.EqualFold(t.Name, name) {
			return t, true
		}
	}
	return Type{}, false
}

// FirstType returns what a new issue starts with. all must have a type.
func FirstType(all []Type) Type {
	for _, t := range all {
		if t.Default {
			return t
		}
	}
	// A sub-task needs a parent, so it's no start.
	for _, t := range all {
		if t.Level != SubtaskLevel {
			return t
		}
	}
	return all[0]
}

// API returns the type in the API's format.
func (t Type) API(origin string) api.IssueTypeDetails {
	return api.IssueTypeDetails{
		Self: ptr(fmt.Sprintf("%s/rest/api/3/issuetype/%d", origin, t.ID)), Id: ptr(strconv.Itoa(t.ID)), AvatarId: ptr(int64(t.Icon)),
		Name: &t.Name, Description: &t.Description, Subtask: ptr(t.Level == SubtaskLevel), HierarchyLevel: ptr(int32(t.Level)),
	}
}

// TypesAPI returns types in the API's format.
func TypesAPI(all []Type, origin string) []api.IssueTypeDetails {
	out := make([]api.IssueTypeDetails, len(all))
	for n, t := range all {
		out[n] = t.API(origin)
	}
	return out
}
