// Package priorities lets administrators manage priorities, and the schemes
// that say which of them a project offers.
package priorities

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
	"time"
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

// icons is how many drawings there are for priorities. Their numbers start at 1.
var icons = int64(len(pictures.Of("priority")))

// badAvatar answers an avatarId that the priority may not show.
var badAvatar = fmt.Sprintf("Choose a drawing from 1 to %d, or a picture uploaded to this priority.", icons)

// usual is the scheme of projects without a choice. It can't be deleted.
const usual = 1

type service struct{ *auth.Service }

// Routes adds the operations. The list of all priorities is with the other lists,
// in metadata, and searchPriorities is here because it follows visibility.
func Routes(mux *http.ServeMux, accounts *auth.Service) {
	s := service{accounts}
	const path = "/rest/api/3/priority"
	mux.HandleFunc("POST "+path, accounts.Require(s.create))
	mux.HandleFunc("GET "+path+"/search", accounts.Require(s.search))
	mux.HandleFunc("PUT "+path+"/default", accounts.Require(s.setDefault))
	mux.HandleFunc("PUT "+path+"/move", accounts.Require(s.move))
	mux.HandleFunc("GET "+path+"/{id}", accounts.Require(s.get))
	mux.HandleFunc("PUT "+path+"/{id}", accounts.Require(s.update))
	mux.HandleFunc("DELETE "+path+"/{id}", accounts.Require(s.remove))
	s.schemeRoutes(mux)
	mux.HandleFunc("GET /rest/gidora/1/priorities", accounts.Require(func(w http.ResponseWriter, r *http.Request, u auth.User) error {
		if !access.Administer.Allows(u.Administrator, nil) {
			return adminsOnly
		}
		return s.catalogue(w, r, u)
	}))
}

var (
	adminsOnly    = httpapi.Fail(http.StatusForbidden, "Only server administrators can manage priorities.")
	missing       = httpapi.Fail(http.StatusNotFound, "The priority was not found.")
	missingScheme = httpapi.Fail(http.StatusNotFound, "The priority scheme was not found.")
)

func field(status int, name, message string) error {
	return &httpapi.Error{Status: status, Fields: map[string]string{name: message}}
}

func ptr[T any](v T) *T { return &v }

// change runs do for an administrator, with priorities and schemes locked.
func (s service) change(ctx context.Context, u auth.User, do func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		if err := metadata.LockPriorities(ctx, tx, true); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, u.AccountID, "api"); err != nil {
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

// details are what priorities and schemes have in common.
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
var colourPattern = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$`)

// priorityInput is the body of createPriority and updatePriority.
type priorityInput struct {
	details
	StatusColor *string `json:"statusColor"`
	AvatarID    *int64  `json:"avatarId"`
	IconURL     *string `json:"iconUrl"`
}

// checkPriority checks the fields that a priority request sends. With create,
// the name and the colour are required.
func (in *priorityInput) checkPriority(create bool) map[string]string {
	errs := in.check(60, 255)
	if in.Name == nil && create {
		errs["name"] = "Use a name of 1 to 60 characters on one line."
	} else if in.Name != nil && digits.MatchString(*in.Name) {
		errs["name"] = "Use a name that isn't only a number, because searches also take the ID."
	}
	if in.StatusColor != nil {
		*in.StatusColor = strings.TrimSpace(*in.StatusColor)
		if !colourPattern.MatchString(*in.StatusColor) {
			errs["statusColor"] = "Use a colour of 3 or 6 hex digits after #."
		}
	} else if create {
		errs["statusColor"] = "Use a colour of 3 or 6 hex digits after #."
	}
	// A new priority has no uploads yet; an update checks its own in the
	// transaction.
	if in.AvatarID != nil && (*in.AvatarID < 1 || create && *in.AvatarID > icons) {
		errs["avatarId"] = badAvatar
	}
	if in.IconURL != nil {
		errs["iconUrl"] = "Choose an icon with avatarId; iconUrl isn't supported."
	}
	return errs
}

// saved turns the error about a name that is taken into an answer.
func saved(err error, status int) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.ConstraintName {
		case "priorities_name":
			return field(status, "name", "Another priority has this name.")
		case "priority_schemes_name":
			return field(status, "name", "Another priority scheme has this name.")
		}
	}
	return err
}

func (s service) create(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[priorityInput](w, r, u)
	if err != nil {
		return err
	}
	if errs := in.checkPriority(true); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	icon := int64(1)
	if in.AvatarID != nil {
		icon = *in.AvatarID
	}
	var id int64
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		return saved(tx.QueryRow(r.Context(), `INSERT INTO priorities (name, description, colour, icon, position)
			SELECT $1, coalesce($2, ''), $3, $4, coalesce(max(position), 0) + 1 FROM priorities RETURNING id`,
			in.Name, in.Description, in.StatusColor, icon).Scan(&id), http.StatusConflict)
	})
	if err != nil {
		return err
	}
	idText := strconv.FormatInt(id, 10)
	httpapi.JSON(w, http.StatusCreated, api.PriorityId{Id: &idText})
	return nil
}

func (s service) get(w http.ResponseWriter, r *http.Request, u auth.User) error {
	all, err := metadata.ReadPriorities(r.Context(), s.DB, u.AccountID)
	if err != nil {
		return err
	}
	p, ok := metadata.FindPriority(all, r.PathValue("id"), "")
	if !ok {
		return missing
	}
	httpapi.JSON(w, http.StatusOK, metadata.PriorityAPI(p, s.Origin(r)))
	return nil
}

// update keeps what the request leaves out.
func (s service) update(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[priorityInput](w, r, u)
	if err != nil {
		return err
	}
	if errs := in.checkPriority(false); len(errs) > 0 {
		return httpapi.Invalid(errs)
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		var id int64
		err := tx.QueryRow(r.Context(), `UPDATE priorities SET name = coalesce($2, name), description = coalesce($3, description),
			colour = coalesce($4, colour), icon = coalesce($5, icon) WHERE id::text = $1 RETURNING id`,
			r.PathValue("id"), in.Name, in.Description, in.StatusColor, in.AvatarID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return missing
		}
		if err = saved(err, http.StatusConflict); err != nil || in.AvatarID == nil {
			return err
		}
		// The priority is locked by the update: the picture must be a drawing
		// or one of its own uploads.
		ok, err := pictures.Mine(r.Context(), tx, "priority", strconv.FormatInt(id, 10), *in.AvatarID)
		if err == nil && !ok {
			err = field(http.StatusBadRequest, "avatarId", badAvatar)
		}
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// search lists the priorities that the viewer may know. projectId limits them to
// those that the projects with those IDs offer, if the viewer sees them.
func (s service) search(w http.ResponseWriter, r *http.Request, u auth.User) error {
	startAt, maxResults, err := httpapi.Page(r.URL.Query(), 50, 100)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	onlyDefault, err := httpapi.Bool(q, "onlyDefault")
	if err != nil {
		return err
	}
	var all []metadata.Priority
	if q.Has("projectId") {
		var ids []int64
		for _, text := range q["projectId"] {
			id, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				return httpapi.Fail(http.StatusBadRequest, "projectId must be a whole number.")
			}
			ids = append(ids, id)
		}
		byProject, err := metadata.ProjectPriorities(r.Context(), s.DB, u.AccountID, ids...)
		if err != nil {
			return err
		}
		for _, id := range ids {
			for _, p := range byProject[id] {
				if n := slices.IndexFunc(all, func(x metadata.Priority) bool { return x.ID == p.ID }); n >= 0 {
					all[n].Default = all[n].Default || p.Default
				} else {
					all = append(all, p)
				}
			}
		}
		slices.SortStableFunc(all, func(a, b metadata.Priority) int {
			if a.Position != b.Position {
				return a.Position - b.Position
			}
			return a.ID - b.ID
		})
	} else {
		all, err = metadata.ReadPriorities(r.Context(), s.DB, u.AccountID)
		if err != nil {
			return err
		}
	}
	name := strings.ToLower(q.Get("priorityName"))
	found := []metadata.Priority{}
	for _, p := range all {
		if (q.Has("id") && !slices.Contains(q["id"], strconv.Itoa(p.ID))) ||
			!strings.Contains(strings.ToLower(p.Name), name) || onlyDefault && !p.Default {
			continue
		}
		found = append(found, p)
	}
	origin, total := s.Origin(r), int64(len(found))
	values := []api.Priority{}
	for _, p := range httpapi.Slice(found, startAt, maxResults) {
		values = append(values, metadata.PriorityAPI(p, origin))
	}
	self, next, last := httpapi.PageLinks(r, origin, startAt, maxResults, len(values), total)
	httpapi.JSON(w, http.StatusOK, api.PageBeanPriority{
		Self: self, NextPage: next, IsLast: last, StartAt: &startAt, MaxResults: &maxResults, Total: &total, Values: &values,
	})
	return nil
}

// move puts priorities in another order. One position for all schemes and JQL.
func (s service) move(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		IDs      []string `json:"ids"`
		After    *string  `json:"after"`
		Position *string  `json:"position"`
	}](w, r, u)
	if err != nil {
		return err
	}
	if len(in.IDs) == 0 || (in.After == nil) == (in.Position == nil) {
		return httpapi.Fail(http.StatusBadRequest, "Send ids, and either after or position.")
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		all, err := metadata.ReadPriorities(r.Context(), tx, u.AccountID)
		if err != nil {
			return err
		}
		order := make([]string, len(all))
		for n, p := range all {
			order[n] = strconv.Itoa(p.ID)
		}
		seen := map[string]bool{}
		for _, id := range in.IDs {
			if seen[id] || in.After != nil && id == *in.After {
				return httpapi.Invalid(map[string]string{"ids": "Send each ID once, and not the one in after."})
			}
			if !slices.Contains(order, id) {
				return field(http.StatusBadRequest, "ids", "A priority was not found.")
			}
			seen[id] = true
		}
		order = slices.DeleteFunc(order, func(id string) bool { return seen[id] })
		at := 0
		switch {
		case in.After != nil:
			at = slices.Index(order, *in.After) + 1
			if at == 0 {
				return field(http.StatusBadRequest, "after", "Name another priority.")
			}
		case *in.Position == "Last":
			at = len(order)
		case *in.Position != "First":
			return httpapi.Invalid(map[string]string{"position": "Use First or Last."})
		}
		_, err = tx.Exec(r.Context(), `UPDATE priorities p SET position = o.n
			FROM unnest($1::text[]) WITH ORDINALITY AS o(id, n) WHERE p.id::text = o.id`, slices.Insert(order, at, in.IDs...))
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// setDefault sets the default of the default scheme, or clears it with null.
func (s service) setDefault(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := decode[struct {
		ID json.RawMessage `json:"id"`
	}](w, r, u)
	if err != nil {
		return err
	}
	clear := strings.TrimSpace(string(in.ID)) == "null"
	var id string
	if !clear {
		if len(in.ID) == 0 || json.Unmarshal(in.ID, &id) != nil || id == "" {
			return field(http.StatusBadRequest, "id", "Send a priority ID, or null to clear the default.")
		}
	}
	err = s.change(r.Context(), u, func(tx pgx.Tx) error {
		if clear {
			_, err := tx.Exec(r.Context(), "UPDATE priority_schemes SET default_priority_id = NULL WHERE id = $1", usual)
			return err
		}
		all, err := metadata.ReadPriorities(r.Context(), tx, u.AccountID)
		if err != nil {
			return err
		}
		next, ok := metadata.FindPriority(all, id, "")
		if !ok {
			return field(http.StatusBadRequest, "id", "A priority was not found.")
		}
		var offered bool
		if err := tx.QueryRow(r.Context(), "SELECT EXISTS (SELECT 1 FROM priority_scheme_items WHERE scheme_id = $1 AND priority_id = $2)", usual, next.ID).Scan(&offered); err != nil {
			return err
		}
		if !offered {
			return field(http.StatusBadRequest, "id", "Choose a priority that the default scheme offers.")
		}
		_, err = tx.Exec(r.Context(), "UPDATE priority_schemes SET default_priority_id = $2 WHERE id = $1", usual, next.ID)
		return err
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// remove gives the issues with a priority another one, and then deletes it.
func (s service) remove(w http.ResponseWriter, r *http.Request, u auth.User) error {
	if !access.Administer.Allows(u.Administrator, nil) {
		return adminsOnly
	}
	ctx := r.Context()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// This changes issues in any project. The order is that of a workflow change.
		if err := workflows.LockChanges(ctx, tx); err != nil {
			return err
		}
		if err := administrator(ctx, tx, u); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT FROM projects WHERE id IN (SELECT visible_projects($1)) ORDER BY id FOR UPDATE", u.AccountID); err != nil {
			return err
		}
		if err := metadata.LockPriorities(ctx, tx, true); err != nil {
			return err
		}
		all, err := metadata.ReadPriorities(ctx, tx, u.AccountID)
		if err != nil {
			return err
		}
		old, ok := metadata.FindPriority(all, r.PathValue("id"), "")
		if !ok {
			return missing
		}
		var alone []string
		if err := tx.QueryRow(ctx, `SELECT ARRAY(SELECT name FROM priority_schemes s
			WHERE EXISTS (SELECT 1 FROM priority_scheme_items i WHERE i.scheme_id = s.id AND i.priority_id = $1)
			AND NOT EXISTS (SELECT 1 FROM priority_scheme_items i WHERE i.scheme_id = s.id AND i.priority_id <> $1)
			ORDER BY lower(name))`, old.ID).Scan(&alone); err != nil {
			return err
		}
		if len(alone) > 0 {
			list := strings.Join(alone, ", ")
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i JOIN projects p ON p.id = i.project_id
				WHERE i.priority_id = $2 AND p.priority_scheme_id IN (SELECT scheme_id FROM priority_scheme_items WHERE priority_id = $2)
				AND `+access.VisibleIssue("i", "$1"), u.AccountID, old.ID).Scan(&n); err != nil {
				return err
			}
			return &httpapi.Error{Status: http.StatusBadRequest, Message: "Without this priority, these schemes would be empty. First add another one: " + list + ".",
				Fields: map[string]string{"schemes": list, "issues": strconv.Itoa(n)}}
		}
		if err := access.InTrash(ctx, tx, "EXISTS (SELECT 1 FROM issues i WHERE i.project_id = p.id AND i.priority_id = $1)", old.ID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM issues i WHERE i.priority_id = $2 AND `+access.VisibleIssue("i", "$1"), u.AccountID, old.ID).Scan(&n); err != nil {
			return err
		}
		with := r.URL.Query().Get("replaceWith")
		var next metadata.Priority
		if n > 0 {
			if with == "" {
				return &httpapi.Error{Status: http.StatusBadRequest, Message: "The newPriority has to be provided.",
					Fields: map[string]string{"replaceWith": "The newPriority has to be provided.", "newPriority": "The newPriority has to be provided."}}
			}
			if next, ok = metadata.FindPriority(all, with, ""); !ok {
				return field(http.StatusBadRequest, "replaceWith", "Choose another priority for the issues that have this one.")
			}
			if next.ID == old.ID {
				return field(http.StatusBadRequest, "replaceWith", "The newPriority must differ from the priority to delete.")
			}
		} else if with != "" {
			if next, ok = metadata.FindPriority(all, with, ""); !ok {
				return field(http.StatusBadRequest, "replaceWith", "Choose another priority for the issues that have this one.")
			}
			if next.ID == old.ID {
				return field(http.StatusBadRequest, "replaceWith", "The newPriority must differ from the priority to delete.")
			}
		}
		if next.ID != 0 {
			if err := access.Upkeep(ctx, tx); err != nil { // some can be archived
				return err
			}
			rows, err := tx.Query(ctx, `SELECT p.key, count(*) FROM issues i JOIN projects p ON p.id = i.project_id
				WHERE i.priority_id = $2 AND `+access.VisibleIssue("i", "$1")+`
				AND NOT EXISTS (SELECT 1 FROM priority_scheme_items it WHERE it.scheme_id = p.priority_scheme_id AND it.priority_id = $3)
				GROUP BY p.key ORDER BY p.key`, u.AccountID, old.ID, next.ID)
			if err != nil {
				return err
			}
			var lacking []string
			total := 0
			var key string
			var count int
			_, err = pgx.ForEachRow(rows, []any{&key, &count}, func() error {
				lacking = append(lacking, key+" ("+strconv.Itoa(count)+")")
				total += count
				return nil
			})
			if err != nil {
				return err
			}
			if len(lacking) > 0 {
				list := strings.Join(lacking, ", ")
				return &httpapi.Error{Status: http.StatusBadRequest,
					Message: "These projects have issues with this priority but don't offer the new one: " + list + ".",
					Fields:  map[string]string{"replaceWith": list, "projects": list, "issues": strconv.Itoa(total)}}
			}
			rows, err = tx.Query(ctx, `UPDATE issues i SET priority_id = $3 WHERE i.priority_id = $2 AND `+access.VisibleIssue("i", "$1")+` RETURNING i.id`,
				u.AccountID, old.ID, next.ID)
			if err != nil {
				return err
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return err
			}
			if err := issues.Touch(ctx, tx, u, ids, issues.PriorityChange(old, next)); err != nil {
				return err
			}
		}
		if next.ID != 0 {
			if _, err := tx.Exec(ctx, `UPDATE priority_schemes s SET default_priority_id = $2 WHERE default_priority_id = $1
				AND EXISTS (SELECT 1 FROM priority_scheme_items i WHERE i.scheme_id = s.id AND i.priority_id = $2)`, old.ID, next.ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE priority_schemes SET default_priority_id = NULL WHERE default_priority_id = $1", old.ID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM priorities WHERE id = $1", old.ID)
		return err
	})
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	httpapi.JSON(w, http.StatusSeeOther, api.TaskProgressBeanObject{
		Id: r.PathValue("id"), Self: s.Origin(r) + r.URL.Path, Status: "COMPLETE",
		Submitted: now, LastUpdate: now, Finished: &now, Progress: 100,
	})
	return nil
}

// catalogue answers with everything that the priorities settings page shows, read
// at one moment.
func (s service) catalogue(w http.ResponseWriter, r *http.Request, u auth.User) error {
	ctx := r.Context()
	out := api.PriorityCatalogue{Priorities: []api.PriorityInUse{}, Schemes: []api.PrioritySchemeInUse{}}
	err := pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		all, err := metadata.ReadPriorities(ctx, tx, u.AccountID)
		if err != nil {
			return err
		}
		counts := map[int]int{}
		rows, err := tx.Query(ctx, `SELECT i.priority_id, count(*) FROM issues i WHERE `+access.VisibleIssue("i", "$1")+` GROUP BY i.priority_id`, u.AccountID)
		if err != nil {
			return err
		}
		var id, n int
		if _, err := pgx.ForEachRow(rows, []any{&id, &n}, func() error { counts[id] = n; return nil }); err != nil {
			return err
		}
		for _, p := range all {
			out.Priorities = append(out.Priorities, api.PriorityInUse{
				Id: strconv.Itoa(p.ID), Name: p.Name, Description: p.Description, StatusColor: p.Colour,
				AvatarId: p.Icon, Position: p.Position, Issues: counts[p.ID], InUse: counts[p.ID] > 0, IsDefault: ptr(p.Default),
			})
		}
		schemes, err := readSchemes(ctx, tx, u.AccountID)
		if err != nil {
			return err
		}
		for _, one := range schemes {
			entry := api.PrioritySchemeInUse{Id: one.id(), Name: one.Name, Description: one.Description, IsDefault: one.ID == usual,
				DefaultPriorityId: one.Default, PriorityIds: one.Priorities}
			entry.Projects = make([]struct {
				Id   string `json:"id"`
				Key  string `json:"key"`
				Name string `json:"name"`
			}, len(one.Projects))
			for n, p := range one.Projects {
				entry.Projects[n].Id, entry.Projects[n].Key, entry.Projects[n].Name = p.ID, p.Key, p.Name
			}
			out.Schemes = append(out.Schemes, entry)
		}
		return nil
	})
	if err != nil {
		return err
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
