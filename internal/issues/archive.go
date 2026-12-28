package issues

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/occupysaas/gidora/internal/access"
	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/auth"
	"github.com/occupysaas/gidora/internal/httpapi"
	"github.com/occupysaas/gidora/internal/metadata"
)

// This file is the only place that archives issues and brings them back. Package
// access keeps them read-only in between.

const mostArchived = 1000

var (
	errOnlyWithParent  = httpapi.Fail(http.StatusConflict, "A sub-task is archived and comes back with its parent.")
	errArchivedProject = httpapi.Fail(http.StatusConflict, "The project is archived. Bring back the project first.")
)

// archive says since when an issue is archived, and by whom. If its project is
// too, that is what counts, because it has to come back first.
type archive struct {
	at             *time.Time
	by             string // empty if unknown
	issue, project bool
}

// archivedChange is the entry in the history.
func archivedChange(away bool) Change {
	if away {
		return Change{Field: "archived", ToText: "Archived"}
	}
	return Change{Field: "archived", FromText: "Archived"}
}

// archiveOne archives an issue with its sub-tasks, or brings them back. It returns
// how many of them u can see, and 0 if there was nothing to do.
func archiveOne(ctx context.Context, tx pgx.Tx, u auth.User, id int64, away bool) (int64, error) {
	name := strconv.FormatInt(id, 10)
	i, err := findNamed(ctx, tx, u, name)
	if err != nil {
		return 0, err
	}
	if _, err := access.RequireEvenArchived(ctx, tx, u.AccountID, i.projectID, i.id, access.AdministerProjects); err != nil {
		return 0, err
	}
	// Which statuses are to do decides about the backlog.
	if err := lockWorkflow(ctx, tx, u, i.projectID); err != nil {
		return 0, err
	}
	if i, err = findNamed(ctx, tx, u, name); err != nil {
		return 0, err
	}
	switch {
	case i.archived.project:
		return 0, errArchivedProject
	case i.archived.issue == away:
		return 0, nil
	case i.follows():
		return 0, errOnlyWithParent
	}
	// Hidden sub-tasks go along, as when an issue moves. Nobody is told that there are any.
	rows, err := tx.Query(ctx, `SELECT i.id, `+access.VisibleIssue("i", "$2")+` FROM issues i
		WHERE i.parent_id = $1 AND `+Follows("i")+` ORDER BY i.rank, i.id FOR UPDATE OF i`, i.id, u.AccountID)
	if err != nil {
		return 0, err
	}
	family, seen := []int64{i.id}, int64(1)
	var child int64
	var visible bool
	if _, err := pgx.ForEachRow(rows, []any{&child, &visible}, func() error {
		family = append(family, child)
		if visible {
			seen++
		}
		return nil
	}); err != nil {
		return 0, err
	}
	changes := []Change{archivedChange(away)}
	if away {
		_, err = tx.Exec(ctx, `UPDATE issues i SET archived_at = statement_timestamp(), archived_by = $2, sprint_id = NULL, updated_at = clock_timestamp()
			WHERE i.id = ANY($1) AND i.project_id IN (SELECT visible_projects($2))`, family, u.AccountID)
		if i.sprint != nil {
			changes = append(changes, sprintChange(&Sprint{ID: *i.sprint, Name: i.sprintName}, nil))
		}
	} else {
		if err := toTheEnd(ctx, tx, u, i.projectID, family); err != nil {
			return 0, err
		}
		before := i.location()
		i.inBacklog = i.status.Category == metadata.ToDo
		_, err = tx.Exec(ctx, `UPDATE issues i SET archived_at = NULL, archived_by = NULL, sprint_id = NULL, in_backlog = $3, updated_at = clock_timestamp()
			WHERE i.id = ANY($1) AND i.project_id IN (SELECT visible_projects($2))`, family, u.AccountID, i.inBacklog)
		if after := i.location(); !i.hasSprints && before != after {
			changes = append(changes, Change{Field: "location", FromText: before, ToText: after})
		}
	}
	if err != nil {
		return 0, err
	}
	for n, member := range family {
		if n == 1 { // only the parent says where they went, as elsewhere
			changes = changes[:1]
		}
		if _, err := Record(ctx, tx, member, u, changes...); err != nil {
			return 0, err
		}
	}
	return seen, nil
}

// toTheEnd ranks these issues after all others of the project.
func toTheEnd(ctx context.Context, tx pgx.Tx, u auth.User, project int64, ids []int64) error {
	var last *int64
	if err := tx.QueryRow(ctx, `SELECT max(rank) FROM issues WHERE project_id = $1 AND project_id IN (SELECT visible_projects($2)) AND id <> ALL($3)`,
		project, u.AccountID, ids).Scan(&last); err != nil || last == nil {
		return err
	}
	return insert(ctx, tx, u, issue{projectID: project, rank: *last}, true, ids)
}

// archiveIssues is for archiving and for bringing back. What can't be done is
// listed by the reason, and the rest is done.
func (s *Service) archiveIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	in, err := httpapi.Read[api.IssueArchivalSyncRequest](w, r)
	if err != nil {
		return err
	}
	names := valuesOf(in.IssueIdsOrKeys)
	if len(names) > mostArchived {
		return httpapi.Fail(http.StatusPreconditionFailed, "Send at most 1000 issues.")
	}
	if !validNames(names, mostArchived) {
		return httpapi.Fail(http.StatusBadRequest, "Send the IDs or keys of issues.")
	}
	away, ctx := r.URL.Path == "/rest/api/3/issue/archive", r.Context()
	ids, err := s.bulkIDs(r, u, names)
	if err != nil {
		return err
	}
	var done int64
	var out api.Errors
	var outcomes map[string]int
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		done, out, outcomes = 0, api.Errors{}, map[string]int{}
		called := map[int64]string{} // the name that the request has for an issue
		for n, id := range ids {
			if id == 0 {
				refuse(&out.IssuesNotFound, names[n], errNotFound.Message)
				outcomes["missing"]++
			} else if called[id] == "" {
				called[id] = names[n]
			}
		}
		order, err := lockToArchive(ctx, tx, u, ids)
		if err != nil {
			return err
		}
		for _, id := range order {
			n, err := archiveOne(ctx, tx, u, id, away)
			var known *httpapi.Error
			switch {
			case err == nil:
				done += n
				outcomes["done"]++
			case errors.Is(err, errOnlyWithParent):
				refuse(&out.IssueIsSubtask, called[id], errOnlyWithParent.Message)
				outcomes["subtask"]++
			case errors.Is(err, errArchivedProject):
				refuse(&out.IssuesInArchivedProjects, called[id], errArchivedProject.Message)
				outcomes["project"]++
			case errors.Is(err, access.Forbidden):
				refuse(&out.UserDoesNotHavePermission, called[id], access.Forbidden.Message)
				outcomes["permission"]++
			case errors.As(err, &known) && known.Status == http.StatusNotFound:
				refuse(&out.IssuesNotFound, called[id], errNotFound.Message)
				outcomes["missing"]++
			default:
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if outcomes["done"] == 0 {
		if outcomes["permission"] > 0 && len(outcomes) == 1 {
			return access.Forbidden
		}
		return httpapi.Fail(http.StatusBadRequest, "None of these issues can be used. They don't exist, are sub-tasks or are in archived projects.")
	}
	httpapi.JSON(w, http.StatusOK, api.IssueArchivalSyncResponse{Errors: &out, NumberOfIssuesUpdated: &done})
	return nil
}

func refuse(e **api.Error, name, message string) {
	if *e == nil {
		*e = &api.Error{Count: new(int64(0)), IssueIdsOrKeys: &[]string{}, Message: &message}
	}
	*(*e).IssueIdsOrKeys = append(*(*e).IssueIdsOrKeys, name)
	*(*e).Count++
}

// lockToArchive locks the projects of these issues, in the order that everyone
// uses, and returns the issues without repetitions. Sub-tasks are last: those
// whose parent is among the others have nothing left to do then.
func lockToArchive(ctx context.Context, tx pgx.Tx, u auth.User, ids []int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT i.id, i.project_id FROM issues i WHERE i.id = ANY($1) AND `+access.VisibleIssue("i", "$2")+`
		ORDER BY `+Follows("i")+`, i.id`, ids, u.AccountID)
	if err != nil {
		return nil, err
	}
	var order, projects []int64
	var id, project int64
	if _, err := pgx.ForEachRow(rows, []any{&id, &project}, func() error {
		order = append(order, id)
		if !slices.Contains(projects, project) {
			projects = append(projects, project)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return order, lockProjects(ctx, tx, u, projects...)
}

// archiveInfo is what the page of an archived issue says about that.
func (s *Service) archiveInfo(r *http.Request, u auth.User, i issue) (map[string]any, error) {
	may, err := s.mayArchive(r.Context(), u, i.projectID)
	if err != nil {
		return nil, err
	}
	people, err := s.Auth.Users(r.Context(), []string{i.archived.by})
	if err != nil {
		return nil, err
	}
	withParent := !i.archived.project && i.follows()
	out := map[string]any{"at": i.archived.at.UTC(), "project": i.archived.project, "withParent": withParent, "canRestore": may && !withParent}
	if person, ok := people[i.archived.by]; ok {
		out["by"] = person.API(s.Auth.Origin(r), u)
	}
	return out, nil
}

func (s *Service) mayArchive(ctx context.Context, u auth.User, project int64) (bool, error) {
	var keys []string
	err := s.DB.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM project_permissions
		WHERE project_id = $1 AND account_id = $2 AND project_id IN (SELECT visible_projects($2)))`, project, u.AccountID).Scan(&keys)
	return access.AdministerProjects.Allows(u.Administrator, keys), err
}

// archivedIssues lists the archived issues of a project, the last archived first.
// In an archived project these are only those that were archived before it.
func (s *Service) archivedIssues(w http.ResponseWriter, r *http.Request, u auth.User) error {
	q, ctx := r.URL.Query(), r.Context()
	start, size, err := httpapi.Page(q, 50, 100)
	if err != nil {
		return err
	}
	p, err := s.Projects.Find(ctx, u, r.PathValue("projectIdOrKey"))
	if err != nil {
		return err
	}
	out := api.ArchivedIssues{StartAt: start, MaxResults: size, Values: []api.ArchivedIssue{}}
	if out.CanRestore, err = s.mayArchive(ctx, u, p.ID); err != nil {
		return err
	}
	out.CanRestore = out.CanRestore && p.Archived == nil
	const text = ` AND i.project_id = $2 AND i.archived_at IS NOT NULL AND strpos(lower(p.key || '-' || i.number || ' ' || i.summary), lower($3)) > 0`
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM issues i JOIN projects p ON p.id = i.project_id WHERE "+access.VisibleIssue("i", "$1")+text,
		u.AccountID, p.ID, q.Get("query")).Scan(&out.Total); err != nil {
		return err
	}
	rows, err := s.DB.Query(ctx, `SELECT i.id, p.key || '-' || i.number, i.summary, t.id, t.name, t.description, t.avatar_id, t.level, i.archived_at, i.archived_by, `+Follows("i")+`
		FROM issues i JOIN projects p ON p.id = i.project_id JOIN issue_types t ON t.id = i.type_id
		WHERE `+access.VisibleIssue("i", "$1")+text+` ORDER BY i.archived_at DESC, i.id DESC LIMIT $4 OFFSET $5`, u.AccountID, p.ID, q.Get("query"), size, start)
	if err != nil {
		return err
	}
	origin := s.Auth.Origin(r)
	var by []string
	out.Values, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (v api.ArchivedIssue, err error) {
		var id int64
		var t metadata.Type
		var person string
		err = row.Scan(&id, &v.Key, &v.Summary, &t.ID, &t.Name, &t.Description, &t.Icon, &t.Level, &v.At, &person, &v.WithParent)
		v.Id, v.IssueType, v.At = strconv.FormatInt(id, 10), t.API(origin), v.At.UTC()
		by = append(by, person)
		return v, err
	})
	if err != nil {
		return err
	}
	people, err := s.Auth.Users(ctx, by)
	if err != nil {
		return err
	}
	for n, id := range by {
		if person, ok := people[id]; ok {
			out.Values[n].By = new(person.API(origin, u))
		}
	}
	httpapi.JSON(w, http.StatusOK, out)
	return nil
}
