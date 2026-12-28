package projects

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/audit"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/pictures"
)

// detailRoutes adds the categories, the recent projects, the project types and
// the checks for keys and names.
func (s *Service) detailRoutes(mux *http.ServeMux) {
	const category, project = "/rest/api/3/projectCategory", "/rest/api/3/project"
	mux.HandleFunc("GET "+category, s.Auth.Require(s.categories))
	mux.HandleFunc("POST "+category, s.Auth.Require(s.createCategory))
	mux.HandleFunc("GET "+category+"/{id}", s.Auth.Require(s.category))
	mux.HandleFunc("PUT "+category+"/{id}", s.Auth.Require(s.updateCategory))
	mux.HandleFunc("DELETE "+category+"/{id}", s.Auth.Require(s.removeCategory))
	mux.HandleFunc("GET "+project+"/recent", s.Auth.Require(s.recent))
	mux.HandleFunc("GET "+project+"/type", httpapi.Handle(s.projectTypes))
	mux.HandleFunc("GET "+project+"/type/accessible", s.Auth.Require(func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		return s.projectTypes(w, r)
	}))
	// project/type/{projectTypeKey} and its accessible form would clash with
	// project/{projectIdOrKey}/component and the like, which are as specific, so
	// these take every other path of the same length and answer only for type.
	mux.HandleFunc("GET "+project+"/{projectIdOrKey}/{projectTypeKey}", httpapi.Handle(s.projectType))
	mux.HandleFunc("GET "+project+"/{projectIdOrKey}/{projectTypeKey}/{accessible}", s.Auth.Require(func(w http.ResponseWriter, r *http.Request, _ auth.User) error {
		if r.PathValue("accessible") != "accessible" {
			return errNoPath
		}
		return s.projectType(w, r)
	}))
	mux.HandleFunc("GET /rest/api/3/projectvalidate/key", s.Auth.Require(s.validateKey))
	mux.HandleFunc("GET /rest/api/3/projectvalidate/validProjectKey", s.Auth.Require(s.validKey))
	mux.HandleFunc("GET /rest/api/3/projectvalidate/validProjectName", s.Auth.Require(s.validName))
}

var (
	errNoPath           = httpapi.Fail(http.StatusNotFound, "There is nothing at this address.")
	errNoCategory       = httpapi.Fail(http.StatusNotFound, "The project category was not found.")
	errCategoryNameUsed = httpapi.Fail(http.StatusConflict, "Another project category has this name.")
	errCategoryAdmins   = httpapi.Fail(http.StatusForbidden, "Only server administrators can change project categories.")
)

// Category groups projects in the list.
type Category struct {
	ID                int64
	Name, Description string
}

// API returns c in the API's format.
func (c Category) API(origin string) api.ProjectCategory {
	id := strconv.FormatInt(c.ID, 10)
	self := origin + "/rest/api/3/projectCategory/" + id
	return api.ProjectCategory{Self: &self, Id: &id, Name: &c.Name, Description: &c.Description}
}

func (s *Service) categories(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	rows, err := s.DB.Query(r.Context(), "SELECT id, name, description FROM project_categories ORDER BY lower(name), id")
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
	if err != nil {
		return err
	}
	origin, out := s.Auth.Origin(r), make([]api.ProjectCategory, len(found))
	for i, c := range found {
		out[i] = c.API(origin)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// categoryID reads the category's ID from the path. A bad one is not found.
func categoryID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, errNoCategory
	}
	return id, nil
}

func readCategory(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id int64, lock string) (Category, error) {
	var c Category
	err := db.QueryRow(ctx, "SELECT id, name, description FROM project_categories WHERE id = $1"+lock, id).Scan(&c.ID, &c.Name, &c.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errNoCategory
	}
	return c, err
}

func (s *Service) category(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	id, err := categoryID(r)
	if err != nil {
		return err
	}
	c, err := readCategory(r.Context(), s.DB, id, "")
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, c.API(s.Auth.Origin(r)))
	return nil
}

// categoryChange is what creating and changing a category send.
type categoryChange struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

// check trims the name and returns what is wrong. A new category needs a name.
func (c *categoryChange) check(create bool) error {
	errs := map[string]string{}
	if c.Name != nil {
		c.Name = new(strings.TrimSpace(*c.Name))
	}
	if c.Name == nil && create || c.Name != nil && (*c.Name == "" || utf8.RuneCountInString(*c.Name) > 255) {
		errs["name"] = "Enter a name of up to 255 characters."
	}
	if c.Description != nil && utf8.RuneCountInString(*c.Description) > 1000 {
		errs["description"] = "Enter a description of up to 1000 characters."
	}
	if len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	return nil
}

// changeCategory runs write for a server administrator, in a transaction that
// the administration log records.
func (s *Service) changeCategory(ctx context.Context, u auth.User, write func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var admin bool
		if err := tx.QueryRow(ctx, "SELECT active AND administrator FROM users WHERE account_id = $1 FOR SHARE", u.AccountID).Scan(&admin); err != nil {
			return err
		}
		if !access.Administer.Allows(admin, nil) {
			return errCategoryAdmins
		}
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
			return err
		}
		return write(tx)
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "project_categories_name" {
		return errCategoryNameUsed
	}
	return err
}

func (s *Service) createCategory(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !u.Administrator {
		return errCategoryAdmins
	}
	body, err := httpapi.Read[categoryChange](w, r)
	if err != nil {
		return err
	}
	if err := body.check(true); err != nil {
		return err
	}
	var c Category
	err = s.changeCategory(r.Context(), u, func(tx pgx.Tx) error {
		return tx.QueryRow(r.Context(), `INSERT INTO project_categories (name, description) VALUES ($1, coalesce($2, ''))
			RETURNING id, name, description`, body.Name, body.Description).Scan(&c.ID, &c.Name, &c.Description)
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusCreated, c.API(s.Auth.Origin(r)))
	return nil
}

func (s *Service) updateCategory(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := categoryID(r)
	if err != nil {
		return err
	}
	if !u.Administrator {
		return errCategoryAdmins
	}
	body, err := httpapi.Read[categoryChange](w, r)
	if err != nil {
		return err
	}
	if err := body.check(false); err != nil {
		return err
	}
	var c Category
	err = s.changeCategory(r.Context(), u, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `UPDATE project_categories SET name = coalesce($2, name), description = coalesce($3, description)
			WHERE id = $1 RETURNING id, name, description`, id, body.Name, body.Description).Scan(&c.ID, &c.Name, &c.Description)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoCategory
		}
		return err
	})
	if err != nil {
		return err
	}
	out := c.API(s.Auth.Origin(r))
	httpapi.JSON(w, http.StatusOK, api.UpdatedProjectCategory{Self: out.Self, Id: out.Id, Name: out.Name, Description: out.Description})
	return nil
}

// removeCategory deletes a category. Its projects are left without one.
func (s *Service) removeCategory(w http.ResponseWriter, r *http.Request, u auth.User) error {
	id, err := categoryID(r)
	if err != nil {
		return err
	}
	if !u.Administrator {
		return errCategoryAdmins
	}
	err = s.changeCategory(r.Context(), u, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), "DELETE FROM project_categories WHERE id = $1", id)
		if err == nil && tag.RowsAffected() == 0 {
			return errNoCategory
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// recentLimit is how many recent projects are kept for each person.
const recentLimit = 20

// seen remembers that u opened project p in the web app. API tokens and
// programs send an Authorization header, and reading a project isn't opening
// it for them. Once every few minutes is enough. Someone who is changing the
// project has it locked: then this visit isn't remembered, so that reading never
// waits. A failure is only logged, because the project was read all the same.
func (s *Service) seen(r *http.Request, u auth.User, p int64) {
	if r.Header.Get("Authorization") != "" || u.Program != "" {
		return
	}
	err := pgx.BeginFunc(r.Context(), s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `INSERT INTO recent_projects (account_id, project_id)
			SELECT u.account_id, p.id FROM users u, projects p
			WHERE u.account_id = $1 AND p.id = $2 AND p.id IN (SELECT visible_projects($1)) AND NOT EXISTS (SELECT 1 FROM recent_projects
				WHERE account_id = $1 AND project_id = $2 AND seen_at >= now() - interval '5 minutes')
			FOR KEY SHARE OF u, p SKIP LOCKED
			ON CONFLICT (account_id, project_id) DO UPDATE SET seen_at = now()
			WHERE recent_projects.seen_at < now() - interval '5 minutes'`, u.AccountID, p)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(r.Context(), `DELETE FROM recent_projects WHERE account_id = $1 AND project_id NOT IN
			(SELECT project_id FROM recent_projects WHERE account_id = $1 ORDER BY seen_at DESC, project_id DESC LIMIT $2)`, u.AccountID, recentLimit)
		return err
	})
	if err != nil && r.Context().Err() == nil {
		slog.Warn("a recent project was not remembered", "error", err)
	}
}

// recent answers the projects that u opened lately, newest first, if u still
// sees them and they aren't in the trash.
func (s *Service) recent(w http.ResponseWriter, r *http.Request, u auth.User) error {
	found, err := s.list(r.Context(), visible+` AND p.deleted_at IS NULL
		AND p.id IN (SELECT project_id FROM recent_projects WHERE account_id = $1)
		ORDER BY (SELECT seen_at FROM recent_projects WHERE account_id = $1 AND project_id = p.id) DESC, p.id DESC LIMIT $2`, u.AccountID, recentLimit)
	if err != nil {
		return err
	}
	origin, out := s.Auth.Origin(r), make([]api.Project, len(found))
	for i, p := range found {
		out[i] = p.API(origin, u)
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}

// projectType is a type of project in the API's format.
type projectType struct {
	Key                string `json:"key"`
	FormattedKey       string `json:"formattedKey"`
	DescriptionI18nKey string `json:"descriptionI18nKey"`
	Icon               string `json:"icon"`
	Color              string `json:"color"`
}

// software is the only type of project that Gidora has. The icon is the first
// fixed drawing, as SVG in base 64, which is how the type's icon is sent.
func software() projectType {
	drawing, _ := pictures.SVG("project", 1, 24)
	return projectType{Key: "software", FormattedKey: "Software", DescriptionI18nKey: "jira.project.type.software.description",
		Icon: base64.StdEncoding.EncodeToString(drawing), Color: "#0b5cad"}
}

func (s *Service) projectTypes(w http.ResponseWriter, _ *http.Request) error {
	httpapi.JSON(w, http.StatusOK, []projectType{software()})
	return nil
}

func (s *Service) projectType(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("projectIdOrKey") != "type" {
		return errNoPath
	}
	if r.PathValue("projectTypeKey") != "software" {
		return httpapi.Fail(http.StatusNotFound, "The project type was not found.")
	}
	httpapi.JSON(w, http.StatusOK, software())
	return nil
}

// keyTaken says whether a project has the key or had it before.
func (s *Service) keyTaken(ctx context.Context, key string) (bool, error) {
	var taken bool
	err := s.DB.QueryRow(ctx, "SELECT project_with_key($1) IS NOT NULL", key).Scan(&taken)
	return taken, err
}

// validateKey answers what is wrong with a key for a new project, in errors.
func (s *Service) validateKey(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	key, errs := r.URL.Query().Get("key"), map[string]string{}
	if !ValidKey(key) {
		errs["projectKey"] = "Use 2 to 10 capital letters or digits, starting with a letter."
	} else if taken, err := s.keyTaken(r.Context(), key); err != nil {
		return err
	} else if taken {
		errs["projectKey"] = "Another project uses this key."
	}
	httpapi.JSON(w, http.StatusOK, api.ErrorCollection{ErrorMessages: &[]string{}, Errors: &errs})
	return nil
}

// keyBase makes the start of a valid key from text: capital letters and digits,
// starting with a letter, 2 to 10 of them. Without letters it is ABC.
func keyBase(text string) string {
	var b strings.Builder
	for _, c := range strings.ToUpper(text) {
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' && b.Len() > 0 {
			b.WriteRune(c)
		}
	}
	base := b.String()
	if base == "" {
		return "ABC"
	}
	if len(base) == 1 {
		base += "X"
	}
	return base[:min(len(base), 10)]
}

// numbered returns base, then base with 2, 3 and so on at its end, each cut so
// that it fits in limit, which counts runes.
func numbered(base, sep string, limit, count int) []string {
	out := []string{base}
	for n := 2; len(out) < count; n++ {
		end := sep + strconv.Itoa(n)
		runes := []rune(base)
		keep := min(len(runes), limit-utf8.RuneCountInString(end))
		out = append(out, strings.TrimRightFunc(string(runes[:keep]), unicode.IsSpace)+end)
	}
	return out
}

// validKey answers the key, or one made from it that is valid and free.
func (s *Service) validKey(w http.ResponseWriter, r *http.Request, _ auth.User) error {
	key := r.URL.Query().Get("key")
	candidates := numbered(keyBase(key), "", 10, 1000)
	if ValidKey(key) {
		candidates = append([]string{key}, candidates...)
	}
	var free string
	err := s.DB.QueryRow(r.Context(), `SELECT k FROM unnest($1::text[]) WITH ORDINALITY AS t(k, n)
		WHERE project_with_key(k) IS NULL ORDER BY n LIMIT 1`, candidates).Scan(&free)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(http.StatusNotFound, "No free key could be made from this one.")
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, free)
	return nil
}

// validName answers the name, or one made from it that no project u sees has.
// Names don't have to differ, so projects that u can't see don't count.
func (s *Service) validName(w http.ResponseWriter, r *http.Request, u auth.User) error {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if runes := []rune(name); len(runes) > 80 {
		name = strings.TrimSpace(string(runes[:80]))
	}
	if name == "" {
		return httpapi.Fail(http.StatusNotFound, "No name could be made from this text.")
	}
	var free string
	err := s.DB.QueryRow(r.Context(), `SELECT k FROM unnest($2::text[]) WITH ORDINALITY AS t(k, n)
		WHERE NOT EXISTS (SELECT 1 FROM projects p WHERE lower(p.name) = lower(k) AND p.deleted_at IS NULL AND `+visible+`)
		ORDER BY n LIMIT 1`, u.AccountID, numbered(name, " ", 80, 100)).Scan(&free)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpapi.Fail(http.StatusNotFound, "No free name could be made from this text.")
	}
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, free)
	return nil
}
