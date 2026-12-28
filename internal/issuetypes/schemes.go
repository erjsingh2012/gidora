package issuetypes

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// usual is the scheme of projects without a choice. It can't be deleted.
const usual = 1

func (s service) schemeRoutes(mux *http.ServeMux) {
	admin := func(method, path string, h func(http.ResponseWriter, *http.Request, auth.User) error) {
		mux.HandleFunc(method+" "+path, s.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
			if !access.Administer.Allows(u.Administrator, nil) {
				return adminsOnly
			}
			return h(w, r, u)
		}))
	}
	const all = "/rest/api/3/issuetypescheme"
	const one = all + "/{scheme}"
	admin("GET", all, s.schemes)
	admin("POST", all, s.createScheme)
	admin("GET", all+"/mapping", s.mapping)
	admin("GET", all+"/project", s.projectSchemes)
	admin("PUT", all+"/project", s.assign)
	admin("PUT", one, s.updateScheme)
	admin("DELETE", one, s.removeScheme)
	admin("PUT", one+"/issuetype", s.addTypes)
	admin("PUT", one+"/issuetype/move", s.moveTypes)
	admin("DELETE", one+"/issuetype/{type}", s.removeType)
	admin("GET", "/rest/gidora/1/issue-types", s.catalogue)
}

var missingScheme = httpapi.Fail(http.StatusNotFound, "The issue type scheme was not found.")

type project struct{ ID, Key, Name string }

type scheme struct {
	ID                int64
	Name, Description string
	Default           *string // the type of new issues
	Types             []string
	Projects          []project
}

func (s scheme) id() string { return strconv.FormatInt(s.ID, 10) }

func (s scheme) api() api.IssueTypeScheme {
	return api.IssueTypeScheme{Id: s.id(), Name: s.Name, Description: &s.Description, DefaultIssueTypeId: s.Default, IsDefault: new(s.ID == usual)}
}

// readSchemes returns every scheme by ID, with the projects that viewer sees.
func readSchemes(ctx context.Context, db metadata.Querier, viewer string) ([]scheme, error) {
	rows, err := db.Query(ctx, `SELECT s.id, s.name, s.description, s.default_type_id::text,
			ARRAY(SELECT i.type_id::text FROM issue_type_scheme_items i WHERE i.scheme_id = s.id ORDER BY i.position, i.type_id),
			coalesce((SELECT json_agg(json_build_object('ID', p.id::text, 'Key', p.key, 'Name', p.name) ORDER BY p.key) FROM projects p
				WHERE p.issue_type_scheme_id = s.id AND p.id IN (SELECT visible_projects($1))), '[]')
		FROM issue_type_schemes s ORDER BY s.id`, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[scheme])
}

func findScheme(ctx context.Context, tx pgx.Tx, viewer, id string) (scheme, error) {
	all, err := readSchemes(ctx, tx, viewer)
	if err != nil {
		return scheme{}, err
	}
	n := slices.IndexFunc(all, func(s scheme) bool { return s.id() == id })
	if n < 0 {
		return scheme{}, missingScheme
	}
	return all[n], nil
}

// changeScheme runs do for the scheme that r names, with types and schemes
// locked, and answers with 204.
func (s service) changeScheme(w http.ResponseWriter, r *http.Request, u auth.User, do func(tx pgx.Tx, on scheme) error) error {
	err := s.change(r.Context(), u, func(tx pgx.Tx) error {
		on, err := findScheme(r.Context(), tx, u.AccountID, r.PathValue("scheme"))
		if err != nil {
			return err
		}
		return do(tx, on)
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func page[T any](w http.ResponseWriter, r *http.Request, origin string, all []T) error {
	start, size, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	part, total := httpapi.Slice(all, start, size), int64(len(all))
	self, next, last := httpapi.PageLinks(r, origin, start, size, len(part), total)
	out := map[string]any{"values": part, "total": total, "startAt": start, "maxResults": size, "isLast": last, "self": self}
	if next != nil {
		out["nextPage"] = next
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

func (s service) schemes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	order, back := strings.CutPrefix(q.Get("orderBy"), "-")
	// An unescaped + in an address arrives as a space.
	switch order = strings.TrimLeft(order, "+ "); order {
	case "", "id":
	case "name":
		slices.SortStableFunc(all, func(a, b scheme) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	default:
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be id or name.")
	}
	if back {
		slices.Reverse(all)
	}
	out := []api.IssueTypeScheme{}
	for _, one := range all {
		if (!q.Has("id") || slices.Contains(q["id"], one.id())) && strings.Contains(strings.ToLower(one.Name), strings.ToLower(q.Get("queryString"))) {
			out = append(out, one.api())
		}
	}
	return page(w, r, s.Origin(r), out)
}

func (s service) mapping(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	out := []api.IssueTypeSchemeMapping{}
	for _, one := range all {
		if q.Has("issueTypeSchemeId") && !slices.Contains(q["issueTypeSchemeId"], one.id()) {
			continue
		}
		for _, id := range one.Types {
			out = append(out, api.IssueTypeSchemeMapping{IssueTypeSchemeId: one.id(), IssueTypeId: id})
		}
	}
	return page(w, r, s.Origin(r), out)
}

func (s service) projectSchemes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ids := r.URL.Query()["projectId"]
	if len(ids) == 0 {
		return httpapi.Fail(http.StatusBadRequest, "Name at least one projectId.")
	}
	all, err := readSchemes(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	out := []api.IssueTypeSchemeProjects{}
	for _, one := range all {
		var with []string
		for _, p := range one.Projects {
			if slices.Contains(ids, p.ID) {
				with = append(with, p.ID)
			}
		}
		if len(with) > 0 {
			out = append(out, api.IssueTypeSchemeProjects{IssueTypeScheme: one.api(), ProjectIds: with})
		}
	}
	return page(w, r, s.Origin(r), out)
}

// catalogue answers with everything that the settings page shows, read at one moment.
func (s service) catalogue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	out := api.IssueTypeCatalogue{Types: []api.IssueTypeInUse{}, Schemes: []api.IssueTypeSchemeInUse{}}
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id::text, t.name, t.description, t.avatar_id, t.level, coalesce(n.issues, 0),
				coalesce(n.issues, 0) > 0 OR EXISTS (SELECT 1 FROM field_contexts WHERE type_ids = ARRAY[t.id]) OR EXISTS (SELECT 1 FROM field_scheme_items WHERE type_ids = ARRAY[t.id])
			FROM issue_types t LEFT JOIN (SELECT i.type_id, count(*) AS issues FROM issues i WHERE `+access.VisibleIssue("i", "$1")+` GROUP BY i.type_id) n
				ON n.type_id = t.id
			WHERE t.id IN (SELECT visible_issue_types($1)) ORDER BY t.id`, u.AccountID)
		if err != nil {
			return err
		}
		var t api.IssueTypeInUse
		if _, err := pgx.ForEachRow(rows, []any{&t.Id, &t.Name, &t.Description, &t.AvatarId, &t.HierarchyLevel, &t.Issues, &t.InUse}, func() error {
			out.Types = append(out.Types, t)
			return nil
		}); err != nil {
			return err
		}
		all, err := readSchemes(ctx, tx, u.AccountID)
		for _, one := range all {
			entry := api.IssueTypeSchemeInUse{Id: one.id(), Name: one.Name, Description: one.Description, IsDefault: one.ID == usual,
				DefaultIssueTypeId: one.Default, IssueTypeIds: one.Types}
			entry.Projects = make([]struct {
				Id   string `json:"id"`
				Key  string `json:"key"`
				Name string `json:"name"`
			}, len(one.Projects)) // null would not fit the contract
			for n, p := range one.Projects {
				entry.Projects[n].Id, entry.Projects[n].Key, entry.Projects[n].Name = p.ID, p.Key, p.Name
			}
			out.Schemes = append(out.Schemes, entry)
		}
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// known checks a list of types: at least one, each once, and all of them exist. It
// returns all types.
func known(ctx context.Context, tx pgx.Tx, viewer string, ids []string, unknown error) ([]metadata.Type, error) {
	all, err := metadata.ReadTypes(ctx, tx, viewer)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, field(http.StatusBadRequest, "issueTypeIds", "Name at least one issue type.")
	}
	for n, id := range ids {
		if slices.Contains(ids[:n], id) {
			return nil, field(http.StatusBadRequest, "issueTypeIds", "Name each issue type once.")
		}
		if _, ok := metadata.FindType(all, id, ""); !ok || id == "" {
			return nil, unknown
		}
	}
	return all, nil
}

// subtask says whether id is a type for sub-tasks. They need a parent, so they can't
// be the default or all that a scheme has.
func subtask(all []metadata.Type, id string) bool {
	t, ok := metadata.FindType(all, id, "")
	return ok && t.Level == metadata.SubtaskLevel
}

// appendTypes adds types after the ones that a scheme has.
func appendTypes(ctx context.Context, tx pgx.Tx, id int64, types []string) error {
	_, err := tx.Exec(ctx, `INSERT INTO issue_type_scheme_items (scheme_id, type_id, position)
		SELECT $1::bigint, t.id::integer, t.n + coalesce((SELECT max(position) FROM issue_type_scheme_items WHERE scheme_id = $1), 0)
		FROM unnest($2::text[]) WITH ORDINALITY AS t(id, n)`, id, types)
	return err
}

var badDefault = field(http.StatusBadRequest, "defaultIssueTypeId", "Choose one of the issue types in the scheme that isn't for sub-tasks.")

func (s service) createScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		details
		Types   []string `json:"issueTypeIds"`
		Default *string  `json:"defaultIssueTypeId"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if in.Name == nil {
		in.Name = new("")
	}
	if errs := in.check(255, 4000); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	if in.Default != nil && !slices.Contains(in.Types, *in.Default) {
		return badDefault
	}
	var id int64
	ctx := r.Context()
	err = s.change(ctx, u, func(tx pgx.Tx) error {
		all, err := known(ctx, tx, u.AccountID, in.Types, field(http.StatusBadRequest, "issueTypeIds", "An issue type was not found."))
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(in.Types, func(id string) bool { return !subtask(all, id) }) {
			return field(http.StatusBadRequest, "issueTypeIds", "Add at least one issue type that isn't for sub-tasks.")
		}
		if in.Default != nil && subtask(all, *in.Default) {
			return badDefault
		}
		if err := tx.QueryRow(ctx, "INSERT INTO issue_type_schemes (name, description) VALUES ($1, coalesce($2, '')) RETURNING id", in.Name, in.Description).Scan(&id); err != nil {
			return saved(err, http.StatusConflict)
		}
		if err := appendTypes(ctx, tx, id, in.Types); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE issue_type_schemes SET default_type_id = $2::text::integer WHERE id = $1", id, in.Default)
		return err
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, api.IssueTypeSchemeID{IssueTypeSchemeId: new(strconv.FormatInt(id, 10))})
	return nil
}

// updateScheme keeps what the request leaves out. An empty default means the first type.
func (s service) updateScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		details
		Default *string `json:"defaultIssueTypeId"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if errs := in.check(255, 4000); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	return s.changeScheme(w, r, u, func(tx pgx.Tx, on scheme) error {
		if in.Default == nil {
			in.Default = on.Default
		} else if *in.Default == "" {
			in.Default = nil
		} else if all, err := metadata.ReadTypes(r.Context(), tx, u.AccountID); err != nil {
			return err
		} else if !slices.Contains(on.Types, *in.Default) || subtask(all, *in.Default) {
			return badDefault
		}
		_, err := tx.Exec(r.Context(), `UPDATE issue_type_schemes SET name = coalesce($2, name), description = coalesce($3, description),
			default_type_id = $4::text::integer WHERE id = $1`, on.ID, in.Name, in.Description, in.Default)
		return saved(err, http.StatusBadRequest)
	})
}

func (s service) removeScheme(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.changeScheme(w, r, u, func(tx pgx.Tx, on scheme) error {
		if on.ID == usual {
			return httpapi.Fail(http.StatusBadRequest, "The default issue type scheme can't be deleted.")
		}
		if len(on.Projects) > 0 {
			return httpapi.Fail(http.StatusBadRequest, "Projects use this scheme. First choose another one for them.")
		}
		if err := access.InTrash(r.Context(), tx, "p.issue_type_scheme_id = $1", on.ID); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), "DELETE FROM issue_type_schemes WHERE id = $1", on.ID)
		return err
	})
}

func (s service) addTypes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		Types []string `json:"issueTypeIds"`
	}](w, r, u)
	if err != nil {
		return err
	}
	return s.changeScheme(w, r, u, func(tx pgx.Tx, on scheme) error {
		if _, err := known(r.Context(), tx, u.AccountID, in.Types, missing); err != nil {
			return err
		}
		for _, id := range in.Types {
			if slices.Contains(on.Types, id) {
				return field(http.StatusBadRequest, "issueTypeIds", "An issue type is in this scheme already.")
			}
		}
		return appendTypes(r.Context(), tx, on.ID, in.Types)
	})
}

func (s service) moveTypes(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		Types    []string `json:"issueTypeIds"`
		After    *string  `json:"after"`
		Position *string  `json:"position"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if len(in.Types) == 0 || (in.After == nil) == (in.Position == nil) {
		return httpapi.Fail(http.StatusBadRequest, "Send issueTypeIds, and either after or position.")
	}
	return s.changeScheme(w, r, u, func(tx pgx.Tx, on scheme) error {
		for n, id := range in.Types {
			if slices.Contains(in.Types[:n], id) || !slices.Contains(on.Types, id) {
				return field(http.StatusBadRequest, "issueTypeIds", "Name issue types of this scheme, each once.")
			}
		}
		order := slices.DeleteFunc(slices.Clone(on.Types), func(id string) bool { return slices.Contains(in.Types, id) })
		at := 0
		switch {
		case in.After != nil:
			if at = slices.Index(order, *in.After) + 1; at == 0 {
				return field(http.StatusBadRequest, "after", "Name another issue type of this scheme.")
			}
		case *in.Position == "Last":
			at = len(order)
		case *in.Position != "First":
			return field(http.StatusBadRequest, "position", "Use First or Last.")
		}
		_, err := tx.Exec(r.Context(), `UPDATE issue_type_scheme_items i SET position = o.n
			FROM unnest($2::text[]) WITH ORDINALITY AS o(id, n) WHERE i.scheme_id = $1 AND i.type_id::text = o.id`, on.ID, slices.Insert(order, at, in.Types...))
		return err
	})
}

// inTheWay refuses a change because n issues have a type that would be missing.
func inTheWay(n int) error {
	if n == 0 {
		return nil
	}
	return &httpapi.Error{Status: http.StatusBadRequest, Fields: map[string]string{"issues": strconv.Itoa(n)},
		Message: fmt.Sprintf("Issues with a type that would no longer be offered: %d. First give them another type.", n)}
}

func (s service) removeType(w http.ResponseWriter, r *http.Request, u auth.User) error {
	return s.changeScheme(w, r, u, func(tx pgx.Tx, on scheme) error {
		id := r.PathValue("type")
		if !slices.Contains(on.Types, id) {
			return missing
		}
		all, err := metadata.ReadTypes(r.Context(), tx, u.AccountID)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(on.Types, func(other string) bool { return other != id && !subtask(all, other) }) {
			return httpapi.Fail(http.StatusBadRequest, "The scheme needs another issue type that isn't for sub-tasks. First add one.")
		}
		var n int
		if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM issues i JOIN projects p ON p.id = i.project_id
			WHERE p.issue_type_scheme_id = $2 AND i.type_id::text = $3 AND `+access.VisibleIssue("i", "$1"), u.AccountID, on.ID, id).Scan(&n); err != nil {
			return err
		}
		if err := inTheWay(n); err != nil {
			return err
		}
		if err := access.InTrash(r.Context(), tx, `p.issue_type_scheme_id = $1
			AND EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.type_id::text = $2)`, on.ID, id); err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), "DELETE FROM issue_type_scheme_items WHERE scheme_id = $1 AND type_id::text = $2", on.ID, id)
		return err
	})
}

// assign gives a project another scheme.
func (s service) assign(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		Scheme  string `json:"issueTypeSchemeId"`
		Project string `json:"projectId"`
	}](w, r, u)
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(in.Project, 10, 64)
	if err != nil {
		return httpapi.Fail(http.StatusNotFound, "The project was not found.")
	}
	ctx := r.Context()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if _, err := access.Require(ctx, tx, u.AccountID, id, access.Administer); err != nil {
			return err
		}
		if err := metadata.LockTypes(ctx, tx, true); err != nil {
			return err
		}
		to, err := findScheme(ctx, tx, u.AccountID, in.Scheme)
		if err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i WHERE i.project_id = $2 AND `+access.VisibleIssue("i", "$1")+`
			AND i.type_id NOT IN (SELECT type_id FROM issue_type_scheme_items WHERE scheme_id = $3)`, u.AccountID, id, to.ID).Scan(&n); err != nil {
			return err
		}
		if err := inTheWay(n); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "UPDATE projects SET issue_type_scheme_id = $2 WHERE id = $1 AND id IN (SELECT visible_projects($3))", id, to.ID, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
