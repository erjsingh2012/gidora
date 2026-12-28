#!/usr/bin/env bash
# Usage: scripts/smoke-upgrade.sh [release]
# Starts a published release with its own compose.yaml, fills it, upgrades it to
# this copy of the repository, and checks that the API still gives everyone the
# same answers. New fields in an answer are fine. Needs Docker, curl and jq. It
# has its own project name and port, and deletes all of it at the end. TIMINGS=1
# also shows how long some requests take, to compare on the same computer.
set -euo pipefail
cd "$(dirname "$0")/.."

from=${1:-0.1.0}
export COMPOSE_PROJECT_NAME=gidora-upgrade GIDORA_PORT=${GIDORA_PORT:-18491}
site=http://127.0.0.1:$GIDORA_PORT
bulk=${BULK_ISSUES:-20000}
work=$(mktemp -d)
mkdir "$work/old"
compose=(docker compose -f "$work/old/compose.yaml")
export GIDORA_VERSION=$from
finish() {
	status=$?
	[ "$status" = 0 ] || "${compose[@]}" logs --tail 50 gidora db || true
	"${compose[@]}" down --volumes || status=1
	docker image rm ghcr.io/occupysaas/gidora:upgrade >/dev/null 2>&1 || true
	rm -rf "$work"
	exit "$status"
}
trap finish EXIT

healthy() { curl -sS --fail --retry 150 --retry-delay 1 --retry-all-errors "$site/healthz" >/dev/null 2>&1; }
sql() { "${compose[@]}" exec -T db psql -U gidora -qAt -v ON_ERROR_STOP=1 "$@"; }
# api <person> <method> <path> [body] sends a request as someone who signed in.
api() {
	printf '%s' "${4-}" | curl -sS --fail-with-body --max-time 60 -b "$work/$1.cookies" -c "$work/$1.cookies" \
		-X "$2" -H 'Content-Type: application/json' --data-binary @- "$site$3"
}
# sign_in <person> <password>
sign_in() {
	api "$1" POST /rest/gidora/1/session \
		"$(jq -n --arg email "$1@example.com" --arg password "$2" '{$email, $password}')" >/dev/null
}
# large <person> <what> <path> checks that a request about many issues works.
# With TIMINGS=1 it also says how long the third of three takes.
large() {
	local took times=1
	[ "${TIMINGS:-}" != 1 ] || times=3
	while [ $((times--)) -gt 0 ]; do
		took=$(curl -sS --fail --max-time 60 -o /dev/null -w '%{time_total}' -b "$work/$1.cookies" "$site$3")
	done
	[ "${TIMINGS:-}" != 1 ] || echo "  $2: $took s"
}
large_requests() {
	large ada 'search as an administrator' "$bulk_search"
	large caio 'search as a member' "$bulk_search"
	large caio 'search with an order' "$bulk_search%20ORDER%20BY%20priority"
	large caio 'board as a member' "/rest/software/1.0/board/$bulk_board/issue?maxResults=1000"
}

people=(ada mei noam greta elodie caio you)
# snapshot <folder> keeps what each person gets for the same requests.
snapshot() {
	local who key id path n
	for who in "${people[@]}"; do
		mkdir -p "$1/$who"
		{
			printf '%s\n' /rest/api/3/myself '/rest/api/3/project/search?maxResults=100&orderBy=key' \
				/rest/api/3/filter/my /rest/gidora/1/tokens '/rest/api/3/users/search?maxResults=100' \
				'/rest/gidora/1/people?maxResults=100' /rest/api/3/status /rest/api/3/role \
				/rest/api/3/issuetype /rest/api/3/priority/search /rest/api/3/label /rest/api/3/project/VELO
			for key in "${keys[@]}"; do
				id=$(jq -r --arg key "$key" '.[$key]' "$work/boards")
				printf '%s\n' "/rest/api/3/project/$key" "/rest/api/3/project/$key/statuses" \
					"/rest/gidora/1/project/$key/member" "/rest/api/3/project/$key/role" \
					"/rest/api/3/project/$key/role/"{1,2,3} "/rest/agile/1.0/board?projectKeyOrId=$key" \
					"/rest/agile/1.0/board/$id/configuration" "/rest/software/1.0/board/$id/issue" \
					"/rest/software/1.0/board/$id/backlog" \
					"/rest/api/3/search/jql?maxResults=100&fields=*all&jql=project=$key%20ORDER%20BY%20key"
			done
			while read -r key; do
				printf '%s\n' "/rest/api/3/issue/$key" "/rest/api/3/issue/$key/"{comment,changelog,transitions}
			done <"$work/issues"
		} >"$1/$who/paths"
		n=0
		while read -r path; do
			n=$((n + 1))
			printf 'url = "%s"\noutput = "%s"\n' "$site$path" "$1/$who/$n.json"
		done <"$1/$who/paths" >"$work/requests"
		curl -sS --globoff -b "$work/$who.cookies" -K "$work/requests"
	done
}
# compare <before> <after> prints everything that is gone or different. Two lists may
# grow: the issue types by those for epics and sub-tasks, which 0.1.0 didn't have, and
# the fields on an issue's screen. What they had before must be the same, in its order.
compare() {
	local who path n
	for who in "${people[@]}"; do
		n=0
		while read -r path; do
			n=$((n + 1))
			jq -nr --arg where "$who $path" --slurpfile before "$1/$who/$n.json" --slurpfile after "$2/$who/$n.json" '
				def changes($b): . as $a |
					if type == "object" and ($b | type) == "object" then
						keys[] as $k | ".\($k)" + if $b | has($k) then $a[$k] | changes($b[$k]) else " is gone" end
					elif type == "array" and ($b | type) == "array" and length == ($b | length) then
						range(length) as $i | "[\($i)]" + ($a[$i] | changes($b[$i]))
					elif $a == $b then empty
					else ": \($a | tojson | .[:300]) became \($b | tojson | .[:300])" end;
				def kept($b; id): ($b | map(id)) as $had | map(select(id | IN($had[])));
				def old($b):
					if $where | endswith(" /rest/api/3/issuetype") then
						kept($b; .id) + (map(select(.hierarchyLevel == 0)) - $b | map(select(.id | IN($b[].id) | not)))
					elif $where | test(" /rest/api/3/issue/[^/]+$") then
						if (.properties.screen? | type) == "array" and ($b.properties.screen? | type) == "array"
						then .properties.screen |= kept($b.properties.screen; .key) else . end
					else . end;
				$before[0] | changes($after[0] | old($before[0])) | "\($where) \(.)"'
		done <"$1/$who/paths"
	done
}

echo "Start Gidora $from"
# CI has only the newest commit.
git rev-parse -q --verify "v$from^{commit}" >/dev/null || git fetch -q --depth 1 origin tag "v$from"
git show "v$from:compose.yaml" >"$work/old/compose.yaml"
"${compose[@]}" up -d --quiet-pull --no-build
healthy
password=$("${compose[@]}" run --rm -T gidora demo | sed -n 's/^The password for all of them.*: //p')
[ -n "$password" ]
mine=$(openssl rand -hex 16)
"${compose[@]}" run --rm -T gidora add-user -email you@example.com -name "Your name" -admin <<<"$mine"
for who in ada mei noam greta elodie caio; do sign_in "$who" "$password"; done
sign_in you "$mine"

echo "Add what the demo doesn't have"
id() { api "$1" GET /rest/api/3/myself | jq -r .accountId; }
invited=$(api you POST /rest/gidora/1/people '{"email":"invited@example.com","name":"Invited","administrator":false}' | jq -r .token)
api you POST /rest/gidora/1/people '{"email":"gone@example.com","name":"Gone","administrator":false}' >/dev/null
gone=$(api you GET '/rest/gidora/1/people?query=gone@' | jq -r '.[0].user.accountId')
api you PUT "/rest/gidora/1/project/BIKE/member/$gone?role=Administrator"
api you PUT "/rest/api/3/issue/BIKE-1/assignee" "$(jq -n --arg id "$gone" '{accountId: $id}')"
api you PUT "/rest/gidora/1/people/$gone" '{"active":false}'
api you PUT "/rest/gidora/1/project/BIKE/member/$(id noam)?role=Viewer"
api you PUT "/rest/gidora/1/project/BIKE/member/$(id greta)?role=Administrator"
token=$(api mei POST /rest/gidora/1/tokens '{"name":"Script"}' | jq -r .token)
filter=$(api mei POST /rest/api/3/filter '{"name":"Mine","jql":"assignee = currentUser() ORDER BY updated"}' | jq -r .id)
api mei PUT "/rest/api/3/filter/$filter/favourite" >/dev/null
api mei DELETE /rest/api/3/issue/BIKE-2
api mei PUT /rest/api/3/issue/BIKE-3 '{"fields":{"summary":"A new summary","duedate":"2027-03-01","labels":["one","two"]}}'
api mei PUT /rest/agile/1.0/issue/rank '{"issues":["BIKE-4"],"rankBeforeIssue":"BIKE-3"}'
# A key that changed twice, and a project with issues in the trash.
api you PUT /rest/api/3/project/BIKE '{"key":"VELO"}' >/dev/null
api you PUT /rest/api/3/project/BIKE '{"key":"RAD"}' >/dev/null
api you POST /rest/api/3/project '{"key":"TRASH","name":"Thrown away"}' >/dev/null
api you POST /rest/api/3/issue '{"fields":{"project":{"key":"TRASH"},"issuetype":{"name":"Task"},"summary":"In the trash"}}' >/dev/null
api you DELETE /rest/api/3/project/TRASH

echo "Add a project with $bulk issues"
api you POST /rest/api/3/project "$(jq -n --arg lead "$(id mei)" '{key: "BULK", name: "Many issues", leadAccountId: $lead}')" >/dev/null
api you PUT "/rest/gidora/1/project/BULK/member/$(id caio)"
sql -v bulk="$bulk" <<'SQL'
WITH added AS (
	INSERT INTO issues (project_id, number, type_id, status_id, priority_id, summary, description,
		reporter_account_id, assignee_account_id, labels, rank)
	SELECT p.id, n, s.type_id, 1 + n % 3, s.priority_id, s.summary || ' ' || n, s.description, p.lead_account_id,
		CASE WHEN n % 2 = 0 THEN (SELECT account_id FROM users WHERE email = 'caio@example.com') END, s.labels, n * 1000000000::bigint
	FROM generate_series(1, :bulk) n
	JOIN projects p ON p.key = 'BULK'
	JOIN (SELECT i.*, row_number() OVER (ORDER BY i.id) - 1 AS nth, count(*) OVER () AS total FROM issues i) s ON s.nth = n % s.total
	RETURNING id, reporter_account_id, description
), said AS (
	INSERT INTO comments (issue_id, author_account_id, body, created_at)
	SELECT id, reporter_account_id, coalesce(description, '{"type":"doc","version":1,"content":[]}'), now() FROM added
)
INSERT INTO issue_changes (issue_id, author_account_id, created_at, items)
SELECT a.id, a.reporter_account_id, now(), c.items FROM added a CROSS JOIN (SELECT items FROM issue_changes LIMIT 1) c;
UPDATE projects SET last_issue_number = :bulk WHERE key = 'BULK';
ANALYZE;
SQL
bulk_search='/rest/api/3/search/jql?maxResults=100&fields=*all&jql=project=BULK'
bulk_board=$(api you GET '/rest/agile/1.0/board?projectKeyOrId=BULK' | jq .values[0].id)
large_requests

keys=(RAD GARTEN FETE CAFE SIFRIA)
for key in "${keys[@]}"; do
	api you GET "/rest/agile/1.0/board?projectKeyOrId=$key" | jq --arg key "$key" '{($key): .values[0].id}'
done | jq -s add >"$work/boards"
sql -c "SELECT p.key || '-' || i.number FROM issues i JOIN projects p ON p.id = i.project_id
	WHERE p.deleted_at IS NULL AND p.key <> 'BULK' ORDER BY i.id" >"$work/issues"
snapshot "$work/before"
echo "Kept $(cat "$work"/before/*/paths | wc -l) answers"

echo "Upgrade to this version"
export GIDORA_VERSION=upgrade
docker compose build --quiet gidora
"${compose[@]}" exec -T db pg_dump -U gidora -Fc gidora >"$work/gidora.dump"
"${compose[@]}" stop gidora
compose=(docker compose)
"${compose[@]}" up -d --no-build
healthy

snapshot "$work/after"
compare "$work/before" "$work/after" >"$work/all-changes"
# 0.1.0 offered viewers moves that it then refused. noam is a viewer of RAD.
grep -vE '^noam /rest/api/3/issue/RAD-[0-9]+/transitions \.transitions: .* became \[\]$' "$work/all-changes" >"$work/changes" || true
if [ -s "$work/changes" ]; then
	echo "$(wc -l <"$work/changes") answers differ, of which some are:"
	head -100 "$work/changes"
	exit 1
fi
echo "Everyone gets the same answers, with the sessions from before"

echo "The copy from before the upgrade can be restored"
sql -c 'CREATE DATABASE copy'
"${compose[@]}" exec -T db pg_restore -U gidora --exit-on-error -d copy <"$work/gidora.dump"
[ "$(sql -d copy -c 'SELECT count(*) FROM issues')" = "$(sql -c 'SELECT count(*) FROM issues')" ]

echo "Tokens, links and new changes work"
curl -sS --fail -u "mei@example.com:$token" "$site/rest/api/3/myself" | jq -e '.displayName == "Mei Tanaka"' >/dev/null
api you POST /rest/gidora/1/password "$(jq -n --arg token "$invited" --arg password "$mine" '{$token, $password}')"
sign_in invited "$mine"
made=$(api mei POST /rest/api/3/issue '{"fields":{"project":{"key":"RAD"},"issuetype":{"name":"Task"},"summary":"After the upgrade"}}' | jq -r .key)
api mei POST "/rest/api/3/issue/$made/transitions" '{"transition":{"id":"2"}}'
api mei GET "/rest/api/3/issue/$made" | jq -e '.fields.status.name == "In Progress"' >/dev/null
GIDORA_URL=$site COMPAT_EMAIL=you@example.com COMPAT_PASSWORD=$mine ./compat/jira-cli.sh

echo "Requests with $bulk issues"
large_requests
sql <<'SQL'
WITH scheme AS (INSERT INTO security_schemes (name) VALUES ('Upgrade') RETURNING id),
level AS (INSERT INTO security_levels (scheme_id, name) SELECT id, 'Members' FROM scheme RETURNING id, scheme_id),
member AS (INSERT INTO security_members (level_id, holder, role_id) SELECT id, 'projectRole', 1 FROM level),
used AS (UPDATE projects SET security_scheme_id = (SELECT id FROM scheme) WHERE key = 'BULK' RETURNING id)
UPDATE issues SET level_id = (SELECT id FROM level) WHERE project_id = (SELECT id FROM used) AND number % 10 = 0;
ANALYZE;
SQL
echo "Requests when a tenth of them has a security level"
large_requests
echo "All good"
