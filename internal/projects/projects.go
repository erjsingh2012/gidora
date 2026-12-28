// Package projects stores projects and who can see them.
package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/events"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
	"github.com/occupysaas/gidora/internal/pictures"
)

// Service answers the project operations.
type Service struct {
	DB   *pgxpool.Pool
	Auth *auth.Service
}

// Routes adds the project operations.
func (s *Service) Routes(mux *http.ServeMux) {
	const project, member = "/rest/api/3/project/{projectIdOrKey}", "/rest/gidora/1/project/{projectIdOrKey}/member"
	mux.HandleFunc("GET /rest/api/3/project/search", s.Auth.Require(s.search))
	mux.HandleFunc("GET /rest/api/2/project", s.Auth.Require(s.all))
	mux.HandleFunc("POST /rest/api/3/project", s.Auth.Require(s.create))
	mux.HandleFunc("GET "+project, s.Auth.Require(s.Get))
	mux.HandleFunc("PUT "+project, s.Auth.Require(s.update))
	mux.HandleFunc("DELETE "+project, s.Auth.Require(s.remove))
	mux.HandleFunc("POST "+project+"/archive", s.Auth.Require(s.archive))
	mux.HandleFunc("GET "+project+"/statuses", s.Auth.Require(s.statuses))
	mux.HandleFunc("GET "+member, s.Auth.Require(s.members))
	mux.HandleFunc("GET /rest/gidora/1/project/{projectIdOrKey}/group", s.Auth.Require(s.groups))
	mux.HandleFunc("PUT "+member+"/{accountId}", s.Auth.Require(s.changeMembers))
	mux.HandleFunc("DELETE "+member+"/{accountId}", s.Auth.Require(s.changeMembers))
	s.detailRoutes(mux)
}

// Project is a project, as stored.
type Project struct {
	ID                          int64
	Key, Name, Description, URL string
	Lead                        auth.User
	// Only projects in the trash have a time. DeletedBy is empty if unknown.
	Deleted   *time.Time
	DeletedBy string
	// Only archived projects have a time. They can be in the trash too.
	Archived   *time.Time
	ArchivedBy string
	Types      []metadata.Type     // that it offers, in order
	Priorities []metadata.Priority // that it offers, in order
	// Avatar names the picture it shows: a fixed drawing or an upload.
	Avatar   int64
	Category *Category
}

func (p Project) API(origin string, viewer auth.User) api.Project {
	id, self := strconv.FormatInt(p.ID, 10), selfLink(origin, p.ID)
	kind, style := api.ProjectProjectTypeKeySoftware, api.ProjectStyle("classic")
	lead, no, yes := p.Lead.API(origin, viewer), false, true
	types := metadata.TypesAPI(p.Types, origin)
	out := api.Project{
		Self: &self, Id: &id, Key: &p.Key, Name: &p.Name, Description: &p.Description, Lead: &lead,
		ProjectTypeKey: &kind, Style: &style, Simplified: &no, IsPrivate: &yes, IssueTypes: &types,
	}
	if p.URL != "" {
		out.Url = &p.URL
	}
	links := pictures.URLs(origin, "project", p.Avatar)
	out.AvatarUrls = &api.AvatarUrlsBean{N16x16: new(links["16x16"]), N24x24: new(links["24x24"]), N32x32: new(links["32x32"]), N48x48: new(links["48x48"])}
	if p.Category != nil {
		out.ProjectCategory = new(p.Category.API(origin))
	}
	if p.Deleted != nil {
		out.Deleted, out.DeletedDate = &yes, new(p.Deleted.UTC())
	}
	if p.Archived != nil {
		out.Archived, out.ArchivedDate = &yes, new(p.Archived.UTC())
	}
	return out
}

// Link returns the short form of a project, as it appears inside an issue.
func Link(origin string, id int64, key, name string) api.Project {
	text, self, kind, no := strconv.FormatInt(id, 10), selfLink(origin, id), api.ProjectProjectTypeKeySoftware, false
	return api.Project{Self: &self, Id: &text, Key: &key, Name: &name, ProjectTypeKey: &kind, Simplified: &no}
}

func selfLink(origin string, id int64) string {
	return fmt.Sprintf("%s/rest/api/3/project/%d", origin, id)
}

const (
	tables = " FROM projects p JOIN users u ON u.account_id = p.lead_account_id LEFT JOIN project_categories c ON c.id = p.category_id WHERE "
	types  = `(SELECT json_agg(json_build_object('ID', t.id, 'Name', t.name, 'Description', t.description, 'Icon', t.avatar_id, 'Level', t.level,
			'Default', t.id IS NOT DISTINCT FROM s.default_type_id) ORDER BY i.position, t.id)
		FROM issue_type_schemes s JOIN issue_type_scheme_items i ON i.scheme_id = s.id JOIN issue_types t ON t.id = i.type_id
		WHERE s.id = p.issue_type_scheme_id)`
	priorities = `(SELECT json_agg(json_build_object('ID', pr.id, 'Name', pr.name, 'Description', pr.description, 'Colour', pr.colour, 'Icon', pr.icon,
			'Position', pr.position, 'Default', pr.id IS NOT DISTINCT FROM s.default_priority_id) ORDER BY pr.position, pr.id)
		FROM priority_schemes s JOIN priority_scheme_items i ON i.scheme_id = s.id JOIN priorities pr ON pr.id = i.priority_id
		WHERE s.id = p.priority_scheme_id)`
	// Every condition for projects starts with one of these. $1 is the viewer.
	visible = "p.id IN (SELECT visible_projects($1))"
	trashed = `(p.deleted_at IS NOT NULL
		AND EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator))`
)

func (s *Service) list(ctx context.Context, where string, args ...any) ([]Project, error) {
	return list(ctx, s.DB, where, args...)
}

// Read returns the project with this ID if viewer can see it, or nil.
func Read(ctx context.Context, db metadata.Querier, viewer auth.User, id int64) (*Project, error) {
	found, err := list(ctx, db, visible+" AND p.id = $2", viewer.AccountID, id)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// Event is what webhooks say about the project.
func (p Project) Event(origin string, viewer auth.User) map[string]any {
	viewer.Outside = true
	return map[string]any{
		"self": selfLink(origin, p.ID), "id": strconv.FormatInt(p.ID, 10), "key": p.Key, "name": p.Name,
		"projectLead": p.Lead.API(origin, viewer),
	}
}

func list(ctx context.Context, db metadata.Querier, where string, args ...any) ([]Project, error) {
	rows, err := db.Query(ctx, "SELECT p.id, p.key, p.name, p.description, p.url, p.deleted_at, coalesce(p.deleted_by, ''), p.archived_at, coalesce(p.archived_by, ''), "+types+", "+priorities+", p.avatar_id, c.id, c.name, c.description, "+
		auth.Columns+tables+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (p Project, err error) {
		l := &p.Lead
		var category struct {
			id                *int64
			name, description *string
		}
		err = row.Scan(&p.ID, &p.Key, &p.Name, &p.Description, &p.URL, &p.Deleted, &p.DeletedBy, &p.Archived, &p.ArchivedBy, &p.Types, &p.Priorities,
			&p.Avatar, &category.id, &category.name, &category.description, &l.AccountID, &l.Email, &l.DisplayName, &l.Administrator, &l.Active, &l.TimeZone)
		if category.id != nil {
			p.Category = &Category{ID: *category.id, Name: *category.name, Description: *category.description}
		}
		return p, err
	})
}

var notFound = httpapi.Fail(http.StatusNotFound, "The project was not found.")

// Find returns the project with this ID or key, also a key it had before. A
// project that u can't see is not found, so nobody learns that it exists.
func (s *Service) Find(ctx context.Context, u auth.User, idOrKey string) (Project, error) {
	id, err := strconv.ParseInt(idOrKey, 10, 64)
	if err != nil {
		id = 0 // no project has it
	}
	found, err := s.list(ctx, visible+" AND (p.id = project_with_key($2) OR p.id = $3)", u.AccountID, idOrKey, id)
	if err != nil {
		return Project{}, err
	}
	if len(found) == 0 {
		return Project{}, notFound
	}
	return found[0], nil
}

// find is Find for the project that r names.
func (s *Service) find(r *http.Request, u auth.User) (Project, error) {
	return s.Find(r.Context(), u, r.PathValue("projectIdOrKey"))
}

// Get answers with the project that r names.
func (s *Service) Get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	if r.Method == http.MethodGet {
		s.seen(r, u, p.ID)
	}
	out, origin := p.API(s.Auth.Origin(r), u), s.Auth.Origin(r)
	if p.Archived != nil {
		people, err := s.Auth.Users(r.Context(), []string{p.ArchivedBy})
		if err != nil {
			return err
		}
		if person, ok := people[p.ArchivedBy]; ok {
			out.ArchivedBy = new(person.API(origin, u))
		}
		var keys []string
		if err := s.DB.QueryRow(r.Context(), `SELECT ARRAY(SELECT permission FROM project_permissions
			WHERE project_id = $1 AND account_id = $2 AND project_id IN (SELECT visible_projects($2)))`, p.ID, u.AccountID).Scan(&keys); err != nil {
			return err
		}
		out.Properties = &map[string]any{"canRestore": access.AdministerProjects.Allows(u.Administrator, keys)}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// Visible returns every project that u can see and that isn't archived, by key.
// With keys, only those.
func (s *Service) Visible(ctx context.Context, u auth.User, keys []string) ([]Project, error) {
	return s.list(ctx, visible+` AND p.archived_at IS NULL AND (cardinality($2::text[]) = 0 OR p.id IN (SELECT project_with_key(k) FROM unnest($2::text[]) k))
		ORDER BY p.key`, u.AccountID, append([]string{}, keys...))
}

// all is a version 2 operation: a list without pages, for older clients.
func (s *Service) all(w http.ResponseWriter, r *http.Request, u auth.User) error {
	found, err := s.Visible(r.Context(), u, nil)
	if err != nil {
		return err
	}
	out := make([]api.Project, len(found))
	for i, p := range found {
		out[i] = p.API(s.Auth.Origin(r), u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// All issue types in a project use the same workflow.
func (s *Service) statuses(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	kinds := make([]int, len(p.Types))
	for n, t := range p.Types {
		kinds[n] = t.ID
	}
	byType, err := metadata.TypeStatuses(r.Context(), s.DB, u.AccountID, p.ID, kinds)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	out := make([]api.IssueTypeWithStatus, len(p.Types))
	for i, t := range metadata.TypesAPI(p.Types, origin) {
		entries := byType[p.Types[i].ID]
		all := make([]api.StatusDetails, len(entries))
		for n, e := range entries {
			all[n] = e.API(origin)
		}
		out[i] = api.IssueTypeWithStatus{Self: t.Self, Id: t.Id, Name: t.Name, Subtask: t.Subtask, Statuses: &all}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

var orders = map[string]string{
	"":     "p.key",
	"key":  "p.key",
	"name": "lower(p.name)",
	// Sorting by owner means by the key of the lead, which is the account ID here.
	"owner":       "p.lead_account_id",
	"deletedDate": "p.deleted_at",
}

func (s *Service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q := r.URL.Query()
	startAt, maxResults, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	name, direction := q.Get("orderBy"), "ASC"
	if after, ok := strings.CutPrefix(name, "-"); ok {
		name, direction = after, "DESC"
	} else {
		// An unescaped + in an address arrives as a space.
		name = strings.TrimLeft(name, "+ ")
	}
	order, ok := orders[name]
	if !ok {
		return httpapi.Fail(http.StatusBadRequest, "orderBy can be key, name, owner or deletedDate.")
	}
	if q.Has("propertyQuery") {
		return httpapi.Fail(http.StatusBadRequest, "propertyQuery is not supported.")
	}
	ids, keys := []int64{}, q["keys"]
	for _, text := range q["id"] {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return httpapi.Fail(http.StatusBadRequest, "id must be a whole number.")
		}
		ids = append(ids, id)
	}
	if len(ids) > 50 || len(keys) > 50 {
		return httpapi.Fail(http.StatusBadRequest, "At most 50 values are allowed for id and for keys.")
	}
	live, deleted := !q.Has("status") || slices.Contains(q["status"], "live"), slices.Contains(q["status"], "deleted")
	archived := slices.Contains(q["status"], "archived")
	// Every project is of type software.
	none := q.Has("typeKey") && !slices.Contains(strings.Split(q.Get("typeKey"), ","), "software")
	var category int64 // 0 is every category, and none
	if q.Has("categoryId") {
		if category, err = strconv.ParseInt(q.Get("categoryId"), 10, 64); err != nil || category <= 0 {
			return httpapi.Fail(http.StatusBadRequest, "categoryId must be the ID of a category.")
		}
	}
	var need access.Permission
	switch q.Get("action") {
	case "", "view", "browse":
	case "edit":
		need = access.AdministerProjects
	case "create":
		need = access.CreateIssues
	default:
		return httpapi.Fail(http.StatusBadRequest, "action can be view, browse, edit or create.")
	}

	where := `(($9 AND p.archived_at IS NULL OR $11 AND p.archived_at IS NOT NULL) AND ` + visible + ` OR $10 AND ` + trashed + `) AND ($8 = '' OR EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND administrator)
		OR EXISTS (SELECT 1 FROM project_permissions g
			WHERE g.project_id = p.id AND g.account_id = $1 AND g.permission = $8))
		AND NOT $2 AND (strpos(lower(p.key), lower($3)) > 0 OR strpos(lower(p.name), lower($3)) > 0)
		AND (NOT $4 OR p.id = ANY($5)) AND (NOT $6 OR p.key = ANY($7)) AND ($12::bigint = 0 OR p.category_id = $12)`
	args := []any{u.AccountID, none, q.Get("query"), len(ids) > 0, ids, len(keys) > 0, keys, need, live, deleted, archived, category}
	var total int64
	if err := s.DB.QueryRow(r.Context(), "SELECT count(*)"+tables+where, args...).Scan(&total); err != nil {
		return err
	}
	found, err := s.list(r.Context(), where+" ORDER BY "+order+" "+direction+", p.id LIMIT $13 OFFSET $14", append(args, maxResults, startAt)...)
	if err != nil {
		return err
	}
	deleters := []string{}
	for _, p := range found {
		deleters = append(deleters, p.DeletedBy, p.ArchivedBy)
	}
	people, err := s.Auth.Users(r.Context(), deleters)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	values := make([]api.Project, len(found))
	for i, p := range found {
		values[i] = p.API(origin, u)
		if person, ok := people[p.DeletedBy]; ok {
			values[i].DeletedBy = new(person.API(origin, u))
		}
		if person, ok := people[p.ArchivedBy]; ok {
			values[i].ArchivedBy = new(person.API(origin, u))
		}
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanProject{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

var validKey = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

func ValidKey(key string) bool { return validKey.MatchString(key) }

// change holds the fields that create and update share. Nil leaves one alone.
type change struct {
	key, name, description, url, lead *string
	avatar                            *int64
	// setCategory says whether category is meant: nil then takes it away.
	setCategory bool
	category    *int64
}

// apply checks the category and the picture of c in tx, where the project
// (0 for a new one) is locked, and gives them to it.
func (c change) apply(ctx context.Context, tx pgx.Tx, project int64) error {
	if c.setCategory && c.category != nil {
		var id int64
		err := tx.QueryRow(ctx, "SELECT id FROM project_categories WHERE id = $1 FOR KEY SHARE", *c.category).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpapi.Invalid(map[string]string{"categoryId": "Choose an existing category."})
		}
		if err != nil {
			return err
		}
	}
	if c.avatar != nil {
		ok, err := pictures.Mine(ctx, tx, "project", strconv.FormatInt(project, 10), *c.avatar)
		if err != nil {
			return err
		}
		if !ok {
			return httpapi.Invalid(map[string]string{"avatarId": "Choose one of the fixed avatars or one of the project's own."})
		}
	}
	_, err := tx.Exec(ctx, `UPDATE projects SET avatar_id = coalesce($2, avatar_id), category_id = CASE WHEN $3 THEN $4 ELSE category_id END
		WHERE id = $1`, project, c.avatar, c.setCategory, c.category)
	return err
}

// check trims the name and returns what is wrong.
func (c *change) check() map[string]string {
	errs := map[string]string{}
	if c.key != nil && !ValidKey(*c.key) {
		errs["projectKey"] = "Use 2 to 10 capital letters or digits, starting with a letter."
	}
	if c.name != nil {
		name := strings.TrimSpace(*c.name)
		c.name = &name
		if name == "" || utf8.RuneCountInString(name) > 80 {
			errs["projectName"] = "Enter a name of up to 80 characters."
		}
	}
	if c.url != nil && *c.url != "" {
		// Pages show it as a link, so it must not be able to run a script.
		if u, err := url.Parse(*c.url); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			errs["url"] = "Enter an address that starts with http:// or https://."
		}
	}
	return errs
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.CreateProject.Allows(u.Administrator, nil) {
		return httpapi.Fail(http.StatusForbidden, "Only an administrator can create a project.")
	}
	body, err := httpapi.Read[api.CreateProjectDetails](w, r)
	if err != nil {
		return err
	}
	c := change{key: &body.Key, name: &body.Name, description: body.Description, url: body.Url, lead: body.LeadAccountId,
		avatar: body.AvatarId, setCategory: body.CategoryId != nil, category: body.CategoryId}
	if c.lead == nil {
		c.lead = &u.AccountID
	}
	errs := c.check()
	if body.ProjectTypeKey != nil && *body.ProjectTypeKey != "software" {
		errs["projectTypeKey"] = "Only software projects are supported."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	var id int64
	err = s.save(r.Context(), u, 0, c.lead, func(tx pgx.Tx) (int64, error) {
		if err := TakeKey(r.Context(), tx, u.AccountID, 0, *c.key); err != nil {
			return 0, err
		}
		err := tx.QueryRow(r.Context(), `INSERT INTO projects (key, name, description, url, lead_account_id)
			VALUES ($1, $2, coalesce($3, ''), coalesce($4, ''), $5) RETURNING id`, c.key, c.name, c.description, c.url, c.lead).Scan(&id)
		if err != nil {
			return 0, err
		}
		if err := c.apply(r.Context(), tx, id); err != nil {
			return 0, err
		}
		return id, chooseNotifications(r.Context(), tx, u, id, body.NotificationScheme)
	})
	if err != nil {
		return err
	}
	self := selfLink(s.Auth.Origin(r), id)
	httpapi.JSON(w, http.StatusCreated, api.ProjectIdentifiers{Id: &id, Key: c.key, Self: &self})
	return nil
}

func (s *Service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	p, err := s.find(r, u)
	if err != nil {
		return err
	}
	body, err := httpapi.Read[struct {
		api.UpdateProjectDetails
		// null takes the category away, which an *int64 can't tell from leaving it out.
		CategoryID json.RawMessage `json:"categoryId"`
	}](w, r)
	if err != nil {
		return err
	}
	c := change{key: body.Key, name: body.Name, description: body.Description, url: body.Url, lead: body.LeadAccountId,
		avatar: body.AvatarId, setCategory: len(body.CategoryID) > 0}
	errs := c.check()
	if c.setCategory && string(body.CategoryID) != "null" {
		if err := json.Unmarshal(body.CategoryID, &c.category); err != nil {
			errs["categoryId"] = "Send the ID of a category, or null."
		}
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	err = s.save(r.Context(), u, p.ID, c.lead, func(tx pgx.Tx) (int64, error) {
		if c.key != nil {
			if err := TakeKey(r.Context(), tx, u.AccountID, p.ID, *c.key); err != nil {
				return 0, err
			}
		}
		_, err := tx.Exec(r.Context(), `UPDATE projects SET key = coalesce($2, key), name = coalesce($3, name),
			description = coalesce($4, description), url = coalesce($5, url), lead_account_id = coalesce($6, lead_account_id)
		WHERE id = $1 AND id IN (SELECT visible_projects($7))`,
			p.ID, c.key, c.name, c.description, c.url, c.lead, u.AccountID)
		if err != nil {
			return 0, err
		}
		if err := c.apply(r.Context(), tx, p.ID); err != nil {
			return 0, err
		}
		return p.ID, chooseNotifications(r.Context(), tx, u, p.ID, body.NotificationScheme)
	})
	if err != nil {
		return err
	}
	r.SetPathValue("projectIdOrKey", strconv.FormatInt(p.ID, 10)) // the key may have changed
	return s.Get(w, r, u)
}

// chooseNotifications gives the project another notification scheme, which only
// server administrators may do. The scheme is locked after the project and what
// its permissions depend on, so nobody deletes it meanwhile.
func chooseNotifications(ctx context.Context, tx pgx.Tx, u auth.User, project int64, scheme *int64) error {
	if scheme == nil {
		return nil
	}
	if _, err := access.Require(ctx, tx, u.AccountID, project, access.Administer); err != nil {
		return err
	}
	var id int64
	err := tx.QueryRow(ctx, "SELECT id FROM notification_schemes WHERE id = $1 FOR SHARE", *scheme).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Invalid(map[string]string{"notificationScheme": "Choose an existing notification scheme."})
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE projects SET notification_scheme_id = $2 WHERE id = $1 AND id IN (SELECT visible_projects($3))", project, id, u.AccountID)
	return err
}

// TakeKey makes sure that no other project had this key, and remembers the one
// that the project gives up for it. A new project has the ID 0.
func TakeKey(ctx context.Context, tx pgx.Tx, viewer string, projectID int64, key string) error {
	// One at a time, so a key can't be given up and taken at the same moment.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('project keys'))"); err != nil {
		return err
	}
	var taken bool
	err := tx.QueryRow(ctx, "SELECT coalesce(project_with_key($1) <> $2, false)", key, projectID).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return httpapi.Invalid(map[string]string{"projectKey": "Another project uses this key."})
	}
	if _, err := tx.Exec(ctx, "DELETE FROM former_project_keys WHERE key = $1 AND project_id = $2 AND project_id IN (SELECT visible_projects($3))", key, projectID, viewer); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO former_project_keys (key, project_id) SELECT key, id FROM projects WHERE id = $1 AND key <> $2 AND id IN (SELECT visible_projects($3))", projectID, key, viewer)
	return err
}

// save runs write, which returns the project's ID, and makes the lead an administrator.
func (s *Service) save(ctx context.Context, u auth.User, project int64, lead *string, write func(pgx.Tx) (int64, error)) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		if project != 0 {
			if _, err := access.Require(ctx, tx, u.AccountID, project, access.AdministerProjects); err != nil {
				return err
			}
		} else {
			var admin bool
			if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
				return err
			}
			if !access.CreateProject.Allows(admin, nil) {
				return httpapi.Fail(403, "Only an administrator can create a project.")
			}
		}
		if lead != nil {
			var known bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE account_id = $1 AND active AND account_id IN (SELECT visible_users($2)))", lead, u.AccountID).Scan(&known); err != nil {
				return err
			}
			if !known {
				return httpapi.Invalid(map[string]string{"projectLead": "Choose an active person."})
			}
		}
		id, err := write(tx)
		if err != nil {
			return err
		}
		if lead != nil {
			if err := changeMember(ctx, tx, id, u.AccountID, *lead, access.LeadRole, false); err != nil {
				return err
			}
		}
		kind := events.ProjectUpdated
		if project == 0 {
			kind = events.ProjectCreated
		}
		return events.Queue(ctx, tx, events.Event{Kind: kind, Actor: u.AccountID, Project: id})
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "projects_key" {
		return httpapi.Invalid(map[string]string{"projectKey": "Another project uses this key."})
	}
	return err
}

func (s *Service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	undo := r.URL.Query().Get("enableUndo")
	p, err := s.find(r, u)
	if undo == "false" && errors.Is(err, notFound) && u.Administrator {
		return s.purge(w, r, u)
	}
	if err != nil {
		return err
	}
	sql := `WITH freed AS (DELETE FROM former_project_keys WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2)) RETURNING key)
		UPDATE projects SET deleted_at = now(), deleted_by = $2, trashed_keys = ARRAY(SELECT key FROM freed) WHERE id = $1`
	kind := events.ProjectSoftDeleted
	switch undo {
	case "", "true":
	case "false":
		kind = events.ProjectDeleted
		sql = "DELETE FROM projects WHERE id = $1"
	default:
		return httpapi.Fail(http.StatusBadRequest, "enableUndo must be true or false.")
	}
	err = pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		if _, err := access.RequireEvenArchived(r.Context(), tx, u.AccountID, p.ID, 0, access.AdministerProjects); err != nil {
			return err
		}
		// Its name may have changed before the lock.
		last, err := Read(r.Context(), tx, u, p.ID)
		if err != nil {
			return err
		}
		if last == nil {
			return notFound
		}
		if err := events.Queue(r.Context(), tx, events.Event{Kind: kind, Actor: u.AccountID, Project: p.ID, Body: last.Event(s.Auth.Origin(r), u)}); err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), sql+" AND id IN (SELECT visible_projects($2))", p.ID, u.AccountID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// purge deletes a project in the trash for good. It takes only the ID, because
// several projects in the trash can have had the same key.
func (s *Service) purge(w http.ResponseWriter, r *http.Request, u auth.User) error {
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		if err := audit.Record(r.Context(), tx, u.AccountID, "api"); err != nil {
			return err
		}
		found, err := list(r.Context(), tx, "p.id::text = $2 AND "+trashed+" FOR UPDATE OF p", u.AccountID, r.PathValue("projectIdOrKey"))
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return notFound
		}
		p := found[0]
		if _, err := tx.Exec(r.Context(), "DELETE FROM projects p WHERE p.id = $2 AND "+trashed, u.AccountID, p.ID); err != nil {
			return err
		}
		return events.Queue(r.Context(), tx, events.Event{Kind: events.ProjectDeleted, Actor: u.AccountID, Project: p.ID, Body: p.Event(s.Auth.Origin(r), u)})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
