package server

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

const categoryPath = "/rest/api/3/projectCategory"

// keysOf joins the keys of a list of projects.
func keysOf(r reply, list ...any) string {
	var keys []string
	for i := range r.at(list...).([]any) {
		keys = append(keys, r.at(append(list, i, "key")...).(string))
	}
	return strings.Join(keys, " ")
}

func TestProjectCategories(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)

	// Only server administrators change categories; everyone signed in reads them.
	mei.want(403, "POST", categoryPath, `{"name":"Shop"}`)
	s.anonymous().want(401, "GET", categoryPath, "")
	ada.want(400, "POST", categoryPath, `{"name":" "}`)
	ada.want(400, "POST", categoryPath, `{"description":"No name"}`)
	ada.want(400, "POST", categoryPath, `{"name":"`+strings.Repeat("a", 256)+`"}`)
	created := ada.want(201, "POST", categoryPath, `{"name":" Shop ","description":"Things we sell"}`)
	shop := created.at("id").(string)
	equal(t, "name", created.at("name"), "Shop")
	equal(t, "self", created.at("self"), s.url+categoryPath+"/"+shop)
	equal(t, "logged", s.count("SELECT count(*) FROM audit_entries WHERE object_type = 'project_categories' AND object_id = '"+shop+"'"), 1)
	ada.want(409, "POST", categoryPath, `{"name":"SHOP"}`)
	tools := ada.want(201, "POST", categoryPath, `{"name":"Tools"}`).at("id").(string)
	equal(t, "no description", ada.want(200, "GET", categoryPath+"/"+tools, "").at("description"), "")

	list := mei.want(200, "GET", categoryPath, "")
	equal(t, "categories", len(list.at().([]any)), 2)
	equal(t, "first", list.at(0, "name"), "Shop")
	equal(t, "second", list.at(1, "name"), "Tools")
	equal(t, "one", mei.want(200, "GET", categoryPath+"/"+shop, "").at("description"), "Things we sell")
	mei.want(404, "GET", categoryPath+"/99999", "")
	mei.want(404, "GET", categoryPath+"/shop", "")

	// Changing.
	mei.want(403, "PUT", categoryPath+"/"+shop, `{"description":"All we sell"}`)
	changed := ada.want(200, "PUT", categoryPath+"/"+shop, `{"description":"All we sell"}`)
	equal(t, "name kept", changed.at("name"), "Shop")
	equal(t, "description changed", changed.at("description"), "All we sell")
	ada.want(409, "PUT", categoryPath+"/"+tools, `{"name":"shop"}`)
	ada.want(400, "PUT", categoryPath+"/"+tools, `{"name":""}`)
	ada.want(404, "PUT", categoryPath+"/99999", `{"name":"Other"}`)
	equal(t, "renamed", ada.want(200, "PUT", categoryPath+"/"+tools, `{"name":"Tooling"}`).at("name"), "Tooling")

	// A project in a category.
	equal(t, "no category", ada.want(200, "GET", demoProject, "").at("projectCategory"), nil)
	bad := ada.want(400, "PUT", demoProject, `{"categoryId":99999}`)
	equal(t, "unknown category", bad.at("errors", "categoryId"), "Choose an existing category.")
	ada.want(400, "PUT", demoProject, `{"categoryId":"shop"}`)
	equal(t, "chosen", ada.want(200, "PUT", demoProject, `{"categoryId":`+shop+`}`).at("projectCategory", "name"), "Shop")
	got := mei.want(200, "GET", demoProject, "")
	equal(t, "seen by members", got.at("projectCategory", "id"), shop)
	equal(t, "its link", got.at("projectCategory", "self"), s.url+categoryPath+"/"+shop)
	equal(t, "kept", ada.want(200, "PUT", demoProject, `{"name":"Demo"}`).at("projectCategory", "id"), shop)

	search := func(query string) string {
		return keysOf(ada.want(200, "GET", "/rest/api/3/project/search?"+query, ""), "values")
	}
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"TOOL","name":"Tools","categoryId":`+tools+`}`)
	equal(t, "created in one", ada.want(200, "GET", "/rest/api/3/project/TOOL", "").at("projectCategory", "name"), "Tooling")
	ada.want(400, "POST", "/rest/api/3/project", `{"key":"NONE","name":"None","categoryId":99999}`)
	ada.want(404, "GET", "/rest/api/3/project/NONE", "")
	equal(t, "everything", search(""), "DEMO TOOL")
	equal(t, "by category", search("categoryId="+shop), "DEMO")
	equal(t, "by the other", search("categoryId="+tools), "TOOL")
	equal(t, "unknown category", search("categoryId=99999"), "")
	ada.want(400, "GET", "/rest/api/3/project/search?categoryId=shop", "")

	// null takes it away.
	equal(t, "taken away", ada.want(200, "PUT", demoProject, `{"categoryId":null}`).at("projectCategory"), nil)
	ada.want(200, "PUT", demoProject, `{"categoryId":`+shop+`}`)

	// Removing a category leaves its projects without one.
	mei.want(403, "DELETE", categoryPath+"/"+shop, "")
	ada.want(204, "DELETE", categoryPath+"/"+shop, "")
	ada.want(404, "DELETE", categoryPath+"/"+shop, "")
	equal(t, "left without", mei.want(200, "GET", demoProject, "").at("projectCategory"), nil)
	equal(t, "other kept", s.count("SELECT count(*) FROM projects WHERE category_id = "+tools), 1)
	// Added, changed and removed.
	equal(t, "removal logged", s.count("SELECT count(*) FROM audit_entries WHERE object_type = 'project_categories' AND object_id = '"+shop+"'") >= 3, true)
}

func TestProjectAvatarField(t *testing.T) {
	t.Parallel()
	s, ada, mei, _, _ := newIssueSite(t)
	got := mei.want(200, "GET", demoProject, "")
	equal(t, "first drawing", got.at("avatarUrls", "48x48"), s.url+viewAvatar+"project/avatar/1?size=large")
	equal(t, "small", got.at("avatarUrls", "16x16"), s.url+viewAvatar+"project/avatar/1?size=xsmall")
	equal(t, "chosen", ada.want(200, "PUT", demoProject, `{"avatarId":3}`).at("avatarUrls", "24x24"), s.url+viewAvatar+"project/avatar/3?size=small")
	bad := ada.want(400, "PUT", demoProject, `{"avatarId":14}`)
	equal(t, "no such drawing", bad.at("errors", "avatarId") != nil, true)
	ada.want(400, "PUT", demoProject, `{"avatarId":10000}`)

	// Its own upload, but not another project's.
	own := ada.want(201, "POST", demoProject+"/avatar2", pngFile(t, 64, 64)).at("id").(string)
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"MORE","name":"More","avatarId":5}`)
	equal(t, "created with one", s.count("SELECT avatar_id FROM projects WHERE key = 'MORE'"), 5)
	ada.want(400, "PUT", "/rest/api/3/project/MORE", `{"avatarId":`+own+`}`)
	ada.want(400, "POST", "/rest/api/3/project", `{"key":"LESS","name":"Less","avatarId":`+own+`}`)
	equal(t, "own", ada.want(200, "PUT", demoProject, `{"avatarId":`+own+`}`).at("avatarUrls", "32x32"), s.url+viewAvatar+"project/avatar/"+own+"?size=medium")
	equal(t, "in the list", keysOf(mei.want(200, "GET", "/rest/api/3/project/search", ""), "values"), "DEMO")
	equal(t, "list link", mei.want(200, "GET", "/rest/api/3/project/search", "").at("values", 0, "avatarUrls", "32x32"),
		s.url+viewAvatar+"project/avatar/"+own+"?size=medium")
}

func TestRecentProjects(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const recent = "/rest/api/3/project/recent"
	ada.want(201, "POST", "/rest/api/3/project", `{"key":"BB","name":"Bees"}`)
	ada.want(204, "PUT", "/rest/gidora/1/project/BB/member/"+s.mei, "")
	s.anonymous().want(401, "GET", recent, "")
	equal(t, "nothing yet", keysOf(mei.want(200, "GET", recent, "")), "")

	// Reading doesn't wait for someone who is changing the project.
	changing, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := changing.Exec(t.Context(), "SELECT 1 FROM projects WHERE key = 'DEMO' FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	mei.want(200, "GET", demoProject, "")
	if err := changing.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	equal(t, "not while it changes", keysOf(mei.want(200, "GET", recent, "")), "")

	mei.want(200, "GET", demoProject, "")
	mei.want(200, "GET", "/rest/api/3/project/BB", "")
	equal(t, "newest first", keysOf(mei.want(200, "GET", recent, "")), "BB DEMO")
	// Again within a few minutes changes nothing.
	mei.want(200, "GET", demoProject, "")
	equal(t, "not again", keysOf(mei.want(200, "GET", recent, "")), "BB DEMO")
	s.exec("UPDATE recent_projects SET seen_at = seen_at - interval '1 hour'")
	mei.want(200, "GET", demoProject, "")
	equal(t, "later", keysOf(mei.want(200, "GET", recent, "")), "DEMO BB")
	equal(t, "with links", mei.want(200, "GET", recent, "").at(0, "avatarUrls", "16x16"), s.url+viewAvatar+"project/avatar/1?size=xsmall")

	// Scripts and searches don't open projects.
	s.exec("UPDATE recent_projects SET seen_at = seen_at - interval '1 hour'")
	token := mei.want(201, "POST", "/rest/gidora/1/tokens", `{"name":"Script"}`).at("token").(string)
	s.withToken("mei@example.com", token).want(200, "GET", "/rest/api/3/project/BB", "")
	mei.want(200, "GET", "/rest/api/3/project/search", "")
	equal(t, "not by a script", keysOf(mei.want(200, "GET", recent, "")), "DEMO BB")

	// Only projects that are still seen, and not those in the trash.
	noam.want(404, "GET", demoProject, "")
	equal(t, "nothing for noam", keysOf(noam.want(200, "GET", recent, "")), "")
	equal(t, "not kept for noam", s.count("SELECT count(*) FROM recent_projects WHERE account_id <> '"+s.mei+"'"), 0)
	ada.want(204, "DELETE", "/rest/gidora/1/project/BB/member/"+s.mei, "")
	equal(t, "no longer a member", keysOf(mei.want(200, "GET", recent, "")), "DEMO")
	ada.want(204, "DELETE", demoProject, "")
	equal(t, "in the trash", keysOf(mei.want(200, "GET", recent, "")), "")

	// The newest 20 are kept.
	var want []string
	for n := 1; n <= 21; n++ {
		key := fmt.Sprintf("P%02d", n)
		ada.want(201, "POST", "/rest/api/3/project", `{"key":"`+key+`","name":"Project `+key+`"}`)
		ada.want(200, "GET", "/rest/api/3/project/"+key, "")
		if n > 1 {
			want = append([]string{key}, want...)
		}
	}
	equal(t, "twenty", keysOf(ada.want(200, "GET", recent, "")), strings.Join(want, " "))
	equal(t, "kept", s.count("SELECT count(*) FROM recent_projects WHERE account_id = '"+s.ada+"'"), 20)
}

func TestProjectTypes(t *testing.T) {
	t.Parallel()
	s, _, mei, _, _ := newIssueSite(t)
	anyone := s.anonymous()
	all := anyone.want(200, "GET", "/rest/api/3/project/type", "")
	equal(t, "types", len(all.at().([]any)), 1)
	equal(t, "key", all.at(0, "key"), "software")
	icon, err := base64.StdEncoding.DecodeString(all.at(0, "icon").(string))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "icon", strings.HasPrefix(string(icon), "<svg "), true)
	equal(t, "by key", anyone.want(200, "GET", "/rest/api/3/project/type/software", "").at("formattedKey"), "Software")
	anyone.want(404, "GET", "/rest/api/3/project/type/business", "")
	anyone.want(401, "GET", "/rest/api/3/project/type/accessible", "")
	anyone.want(401, "GET", "/rest/api/3/project/type/software/accessible", "")
	equal(t, "accessible", mei.want(200, "GET", "/rest/api/3/project/type/accessible", "").at(0, "key"), "software")
	equal(t, "accessible by key", mei.want(200, "GET", "/rest/api/3/project/type/software/accessible", "").at("key"), "software")
	mei.want(404, "GET", "/rest/api/3/project/type/business/accessible", "")
	// The paths that take these stay empty for everything else.
	mei.want(404, "GET", demoProject+"/nothing", "")
	mei.want(404, "GET", demoProject+"/nothing/accessible", "")
	mei.want(404, "GET", "/rest/api/3/project/type/software/other", "")
}

func TestProjectKeyChecks(t *testing.T) {
	t.Parallel()
	s, ada, mei, noam, _ := newIssueSite(t)
	const validate = "/rest/api/3/projectvalidate/"
	s.anonymous().want(401, "GET", validate+"key?key=NEW", "")
	equal(t, "taken", mei.want(200, "GET", validate+"key?key=DEMO", "").at("errors", "projectKey"), "Another project uses this key.")
	equal(t, "free", len(mei.want(200, "GET", validate+"key?key=NEW", "").at("errors").(map[string]any)), 0)
	equal(t, "not a key", mei.want(200, "GET", validate+"key?key=demo", "").at("errors", "projectKey"),
		"Use 2 to 10 capital letters or digits, starting with a letter.")
	// A key that a project gave up still leads to it, so it is taken too.
	ada.want(200, "PUT", demoProject, `{"key":"SHOW"}`)
	equal(t, "former key", mei.want(200, "GET", validate+"key?key=DEMO", "").at("errors", "projectKey"), "Another project uses this key.")

	ada.want(201, "POST", "/rest/api/3/project", `{"key":"LONGERKEYS","name":"Longer"}`)
	for key, want := range map[string]string{
		"NEW": "NEW", "DEMO": "DEMO2", "demo": "DEMO2", "": "ABC", "9+lives!": "LIVES", "a": "AX",
		"ABCDEFGHIJKL": "ABCDEFGHIJ", "LONGERKEYS": "LONGERKEY2",
	} {
		equal(t, "key from "+key, mei.want(200, "GET", validate+"validProjectKey?key="+key, "").at(), want)
	}

	for name, want := range map[string]string{"Demo": "Demo 2", "demo": "demo 2", "Fresh": "Fresh", "+Fresh+": "Fresh"} {
		equal(t, "name from "+name, mei.want(200, "GET", validate+"validProjectName?name="+name, "").at(), want)
	}
	// Who doesn't see the project may use its name.
	equal(t, "name for noam", noam.want(200, "GET", validate+"validProjectName?name=Demo", "").at(), "Demo")
	mei.want(404, "GET", validate+"validProjectName?name=+", "")
	mei.want(404, "GET", validate+"validProjectName", "")
}
