// Package issuetypes lets administrators manage issue types, and the schemes
// that say which of them a project offers.
package issuetypes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/issues"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/pictures"
	"github.com/occupysaas/gidora/internal/workflows"
)

// badAvatar answers an avatarId that the type may not show.
var badAvatar = fmt.Sprintf("Choose a drawing from 1 to %d, or a picture uploaded to this issue type.", len(pictures.Of("issuetype")))

type service struct{ *auth.Service }

// Routes adds the operations. The list of all types is with the other lists, in metadata.
func Routes(mux *http.ServeMux, accounts *auth.Service) {
	s := service{accounts}
	const path = "/rest/api/3/issuetype"
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/project", accounts.Require(s.ofProject))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.update))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
	mux.HandleFunc("GET "+path+"/{id}/alternatives", accounts.Require(s.alternatives))
	mux.HandleFunc("GET /rest/api/3/project/{projectId}/hierarchy", accounts.Require(s.hierarchy))
	s.schemeRoutes(mux)
}

var (
	adminsOnly = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage issue types.")
	missing    = httpapi.Fail(http.StatusNotFound, "The issue type was not found.")
)

func field(status int, name, message string) error {
	return &httpapi.Error{Status: status, Fields: map[string]string{name: message}}
}

// named returns the type that r names, if viewer may know it.
func named(r *http.Request, db metadata.Querier, viewer string) (metadata.Type, []metadata.Type, error) {
	all, err := metadata.ReadTypes(r.Context(), db, viewer)
	if err != nil {
		return metadata.Type{}, nil, err
	}
	t, ok := metadata.FindType(all, r.PathValue("id"), "")
	if !ok {
		return t, nil, missing
	}
	return t, all, nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	t, _, err := named(r, s.DB, u.AccountID)
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, t.API(s.Origin(r)))
	return nil
}

func (s service) ofProject(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	id, err := strconv.ParseInt(q.Get("projectId"), 10, 64)
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "projectId must be a whole number.")
	}
	if q.Has("level") && !slices.Contains([]string{"-1", "0", "1"}, q.Get("level")) {
		return httpapi.Fail(http.StatusBadRequest, "level can be -1, 0 or 1.")
	}
	all, err := metadata.ProjectTypes(r.Context(), s.DB, u.AccountID, id)
	if err != nil {
		return err
	}
	if len(all[id]) == 0 {
		return httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	types := slices.DeleteFunc(all[id], func(t metadata.Type) bool { return q.Has("level") && q.Get("level") != strconv.Itoa(t.Level) })
	httpapi.JSON(w, http.StatusOK, metadata.TypesAPI(types, s.Origin(r)))
	return nil
}

// hierarchy answers with the types that a project offers by level, in the order of
// the published example. A level without types is left out.
func (s service) hierarchy(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := strconv.ParseInt(r.PathValue("projectId"), 10, 64)
	if err != nil {
		return httpapi.Fail(http.StatusBadRequest, "projectId must be a whole number.")
	}
	all, err := metadata.ProjectTypes(r.Context(), s.DB, u.AccountID, id)
	if err != nil {
		return err
	}
	if len(all[id]) == 0 {
		return httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	levels := []api.ProjectIssueTypesHierarchyLevel{}
	for _, l := range []struct {
		level int
		name  string
	}{{metadata.StandardLevel, "Base"}, {metadata.EpicLevel, "Epic"}, {metadata.SubtaskLevel, "Subtask"}} {
		types := []api.IssueTypeInfo{}
		for _, t := range all[id] {
			if t.Level == l.level {
				types = append(types, api.IssueTypeInfo{Id: new(int64(t.ID)), Name: &t.Name, AvatarId: new(int64(t.Icon))})
			}
		}
		if len(types) > 0 {
			levels = append(levels, api.ProjectIssueTypesHierarchyLevel{Level: new(int32(l.level)), Name: &l.name, IssueTypes: &types})
		}
	}
	httpapi.JSON(w, http.StatusOK, api.ProjectIssueTypeHierarchy{ProjectId: &id, Hierarchy: &levels})
	return nil
}

// change runs do for an administrator, with types and schemes locked.
func (s service) change(ctx context.Context, u auth.User, do func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		if err := metadata.LockTypes(ctx, tx, true); err != nil {
			return err
		}
		return do(tx)
	})
}

func administrator(ctx context.Context, tx pgx.Tx, u auth.User) error {
	var admin bool
	if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
		return err
	}
	if !access.Administer.Allows(admin, nil) {
		return adminsOnly
	}
	return nil
}

// decode reads a request of an administrator, and refuses what it doesn't know.
func decode[T any](w http.ResponseWriter, r *http.Request, u auth.User) (in T, err error) {
	if !access.Administer.Allows(u.Administrator, nil) {
		return in, adminsOnly
	}
	body, err := httpapi.Read[json.RawMessage](w, r)
	if err != nil {
		return in, err
	}
	strict := json.NewDecoder(bytes.NewReader(body))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&in); err != nil {
		return in, httpapi.Fail(http.StatusBadRequest, "The request has a field that isn't supported here, or a value of the wrong type.")
	}
	return in, nil
}

// details are what types and schemes have in common.
type details struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

// check removes the spaces around the texts and says what is wrong with them.
func (d *details) check(longName, longDescription int) map[string]string {
	errs := map[string]string{}
	if d.Name != nil {
		*d.Name = strings.TrimSpace(*d.Name)
		if n := utf8.RuneCountInString(*d.Name); n == 0 || n > longName || strings.ContainsAny(*d.Name, "\r\n\x00") {
			errs["name"] = fmt.Sprintf("Use a name of 1 to %d characters on one line.", longName)
		}
	}
	if d.Description != nil {
		*d.Description = strings.TrimSpace(*d.Description)
		if utf8.RuneCountInString(*d.Description) > longDescription || strings.ContainsRune(*d.Description, 0) {
			errs["description"] = fmt.Sprintf("The description can have at most %d characters.", longDescription)
		}
	}
	return errs
}

var digits = regexp.MustCompile(`^[0-9]+$`)

func (d *details) checkType() map[string]string {
	errs := d.check(60, 255)
	if d.Name != nil && digits.MatchString(*d.Name) {
		errs["name"] = "Use a name that isn't only a number, because searches also take the ID."
	}
	return errs
}

// saved turns the error about a name that is taken into an answer.
func saved(err error, status int) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "issue_types_name":
			return field(status, "name", "Another issue type has this name.")
		case "issue_type_schemes_name":
			return field(status, "name", "Another issue type scheme has this name.")
		}
	}
	return err
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		details
		HierarchyLevel *int    `json:"hierarchyLevel"`
		Type           *string `json:"type"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if in.Name == nil {
		in.Name = new("")
	}
	errs := in.checkType()
	t := metadata.Type{Entry: metadata.Entry{Name: *in.Name}}
	if in.HierarchyLevel != nil {
		t.Level = *in.HierarchyLevel
		if t.Level < metadata.SubtaskLevel || t.Level > metadata.EpicLevel {
			errs["hierarchyLevel"] = "Use -1 for a sub-task, 0, or 1 for an epic."
		}
	}
	if in.Type != nil {
		subtask := *in.Type == "subtask"
		if !subtask && *in.Type != "standard" {
			errs["type"] = "Use standard or subtask."
		} else if in.HierarchyLevel != nil && subtask != (t.Level == metadata.SubtaskLevel) {
			errs["type"] = "The type and the hierarchyLevel don't fit together. Send one of them."
		} else if subtask {
			t.Level = metadata.SubtaskLevel
		}
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		return saved(tx.QueryRow(r.Context(), "INSERT INTO issue_types (name, description, level) VALUES ($1, coalesce($2, ''), $3) RETURNING id, description, avatar_id",
			in.Name, in.Description, t.Level).Scan(&t.ID, &t.Description, &t.Icon), http.StatusConflict)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, t.API(s.Origin(r)))
	return nil
}

// update keeps what the request leaves out.
func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		details
		AvatarID *int64 `json:"avatarId"`
	}](w, r, u)
	if err != nil {
		return err
	}
	errs := in.checkType()
	if in.AvatarID != nil && *in.AvatarID < 1 {
		errs["avatarId"] = badAvatar
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	var t metadata.Type
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `UPDATE issue_types SET name = coalesce($2, name), description = coalesce($3, description), avatar_id = coalesce($4, avatar_id)
			WHERE id::text = $1 RETURNING id, name, description, avatar_id, level`, r.PathValue("id"), in.Name, in.Description, in.AvatarID).Scan(&t.ID, &t.Name, &t.Description, &t.Icon, &t.Level)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err = saved(err, http.StatusConflict); err != nil || in.AvatarID == nil {
			return err
		}
		// The type is locked by the update: the picture must be a drawing or one
		// of its own uploads.
		ok, err := pictures.Mine(r.Context(), tx, "issuetype", strconv.Itoa(t.ID), *in.AvatarID)
		if err == nil && !ok {
			err = field(http.StatusBadRequest, "avatarId", badAvatar)
		}
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, t.API(s.Origin(r)))
	return nil
}

// alternatives lists the types of the same level that every project with issues of
// this type offers.
func (s service) alternatives(w http.ResponseWriter, r *http.Request, u auth.User) error {
	old, all, err := named(r, s.DB, u.AccountID)
	if err != nil {
		return err
	}
	rows, err := s.DB.Query(r.Context(), `WITH used AS (SELECT DISTINCT p.issue_type_scheme_id AS id FROM projects p
			WHERE EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.type_id = $2 AND `+access.VisibleIssue("i", "$1")+`))
		SELECT t.id FROM issue_types t WHERE NOT EXISTS (SELECT 1 FROM used
			WHERE (used.id, t.id) NOT IN (SELECT scheme_id, type_id FROM issue_type_scheme_items))`, u.AccountID, old.ID)
	if err != nil {
		return err
	}
	fits, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(t metadata.Type) bool {
		return t.ID == old.ID || t.Level != old.Level || !slices.Contains(fits, t.ID)
	})
	httpapi.JSON(w, http.StatusOK, metadata.TypesAPI(all, s.Origin(r)))
	return nil
}

// remove gives the issues of a type another one, and then deletes it.
func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		// This changes issues in any project. The order is that of a workflow change.
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		// Projects before the account, as everywhere, or two requests can block each other.
		if _, err := tx.Exec(ctx, "SELECT FROM projects WHERE id IN (SELECT visible_projects($1)) ORDER BY id FOR UPDATE", u.AccountID); err != nil {
			return err
		}
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		// Screens and field contexts name types too.
		if _, err := tx.Exec(ctx, "UPDATE screen_revision SET version = version + 1"); err != nil {
			return err
		}
		if err := metadata.LockTypes(ctx, tx, true); err != nil {
			return err
		}
		old, all, err := named(r, tx, u.AccountID)
		if err != nil {
			return err
		}
		const parameter = "alternativeIssueTypeId"
		var next metadata.Type // without an ID when there is none
		if id := r.URL.Query().Get(parameter); id != "" {
			var ok bool
			if next, ok = metadata.FindType(all, id, ""); !ok {
				return field(http.StatusNotFound, parameter, "The other issue type was not found.")
			}
			if next.ID == old.ID {
				return field(http.StatusConflict, parameter, "Choose another issue type than the one to delete.")
			}
			if next.Level != old.Level {
				return field(http.StatusBadRequest, parameter, "Choose an issue type of the same level. Otherwise parents and sub-tasks no longer fit.")
			}
		}
		if err := s.checkRemoval(ctx, tx, u, old, next); err != nil {
			return err
		}
		if next.ID != 0 {
			if err := workflows.ReplaceType(ctx, tx, u, old.ID, next.ID); err != nil {
				return err
			}
			if err := replace(ctx, tx, u, old, next); err != nil {
				return err
			}
		}
		for _, sql := range []string{
			"UPDATE field_contexts SET type_ids = array_remove(type_ids, $1) WHERE $1 = ANY(type_ids)",
			"UPDATE field_scheme_items SET type_ids = array_remove(type_ids, $1) WHERE $1 = ANY(type_ids)",
			// Also those of projects in the trash, or they would come back with them.
			"UPDATE type_screen_schemes SET mappings = mappings - $1::integer::text WHERE mappings ? $1::integer::text",
			"DELETE FROM issue_types WHERE id = $1",
		} {
			if _, err := tx.Exec(ctx, sql, old.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// checkRemoval says why old can't be deleted, if next takes its place.
func (s service) checkRemoval(ctx context.Context, tx pgx.Tx, u auth.User, old, next metadata.Type) error {
	// A scheme needs a type that isn't a sub-task, so only such a type can be the last.
	var usedBy []string
	if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT name FROM workflow_schemes WHERE id IN (SELECT scheme_id FROM workflow_overrides WHERE type_id=$1))`, old.ID).Scan(&usedBy); err != nil {
		return err
	}
	if len(usedBy) > 0 {
		return httpapi.Fail(409, "Used by "+strings.Join(usedBy, ", "))
	}
	var alone []string
	if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT name FROM issue_type_schemes s
		WHERE $2 AND EXISTS (SELECT 1 FROM issue_type_scheme_items i WHERE i.scheme_id = s.id AND i.type_id = $1)
		AND NOT EXISTS (SELECT 1 FROM issue_type_scheme_items i JOIN issue_types t ON t.id = i.type_id
			WHERE i.scheme_id = s.id AND i.type_id <> $1 AND t.level > -1) ORDER BY lower(name))`, old.ID, old.Level != metadata.SubtaskLevel).Scan(&alone); err != nil {
		return err
	}
	if len(alone) > 0 {
		list := strings.Join(alone, ", ")
		return &httpapi.Error{Status: http.StatusBadRequest, Message: "Without this issue type, these schemes would have only sub-tasks or nothing. First add another one: " + list + ".",
			Fields: map[string]string{"schemes": list}}
	}
	if err := access.InTrash(ctx, tx, "EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.type_id = $1)", old.ID); err != nil {
		return err
	}
	var used bool
	var lacking []string
	err := tx.QueryRow(ctx, `WITH affected AS (SELECT p.key, p.issue_type_scheme_id FROM projects p
			WHERE EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.type_id = $2 AND `+access.VisibleIssue("i", "$1")+`))
		SELECT EXISTS (SELECT 1 FROM affected) OR EXISTS (SELECT 1 FROM field_contexts WHERE type_ids = ARRAY[$2::integer]) OR EXISTS (SELECT 1 FROM field_scheme_items WHERE type_ids = ARRAY[$2::integer]),
			ARRAY(SELECT key FROM affected WHERE NOT EXISTS (SELECT 1 FROM issue_type_scheme_items i
				WHERE i.scheme_id = affected.issue_type_scheme_id AND i.type_id = $3) ORDER BY key)`, u.AccountID, old.ID, next.ID).Scan(&used, &lacking)
	switch {
	case err != nil:
		return err
	case used && next.ID == 0:
		return field(http.StatusNotFound, "alternativeIssueTypeId", "Issues or custom fields use this issue type. Choose another one for them.")
	case len(lacking) > 0:
		return field(http.StatusBadRequest, "alternativeIssueTypeId", "These projects have such issues but don't offer the other issue type: "+strings.Join(lacking, ", ")+".")
	}
	return nil
}

// replace puts next in the place of old, except in the lists of schemes.
func replace(ctx context.Context, tx pgx.Tx, u auth.User, old, next metadata.Type) error {
	if err := access.Upkeep(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, "UPDATE issues i SET type_id = $3 WHERE i.type_id = $2 AND "+access.VisibleIssue("i", "$1")+" RETURNING i.id", u.AccountID, old.ID, next.ID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if err := issues.Touch(ctx, tx, u, ids, issues.TypeChange(old, next)); err != nil {
		return err
	}
	for _, sql := range []string{
		`UPDATE field_contexts SET type_ids = ARRAY(SELECT DISTINCT t FROM unnest(array_replace(type_ids, $1, $2)) t ORDER BY t) WHERE $1 = ANY(type_ids)`,
		`UPDATE field_scheme_items SET type_ids = ARRAY(SELECT DISTINCT t FROM unnest(array_replace(type_ids, $1, $2)) t ORDER BY t) WHERE $1 = ANY(type_ids)`,
		`UPDATE issue_type_schemes s SET default_type_id = $2 WHERE default_type_id = $1
			AND EXISTS (SELECT 1 FROM issue_type_scheme_items i WHERE i.scheme_id = s.id AND i.type_id = $2)`,
	} {
		if _, err := tx.Exec(ctx, sql, old.ID, next.ID); err != nil {
			return err
		}
	}
	return nil
}
