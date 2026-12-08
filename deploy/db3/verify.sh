#!/bin/bash
set -euo pipefail
mkdir -p /evidence
exec > >(tee /evidence/database-checks.txt) 2>&1
admin() { PGUSER="$ADMIN_USER" PGPASSWORD="$ADMIN_PASSWORD" psql -X -v ON_ERROR_STOP=1 "$@"; }
app() { psql -X -v ON_ERROR_STOP=1 -v VERBOSITY=verbose "$@"; }
expect_error() {
	local state="$1" sql="$2" result
	if result=$(app -c "$sql" 2>&1); then
		echo "FAIL: expected SQLSTATE $state"
		return 1
	fi
	printf '%s\n' "$result"
	grep -q "$state" <<<"$result" || {
		echo "FAIL: unexpected SQLSTATE"
		return 1
	}
}
echo "=== Runtime identity and settings ==="
app -c "SELECT current_user, current_database(), version(); SHOW statement_timeout; SHOW lock_timeout;"
test "$(app -Atc 'SHOW statement_timeout')" = "2s"
test "$(app -Atc 'SHOW lock_timeout')" = "500ms"
admin -c "SHOW max_connections; SHOW listen_addresses; SHOW config_file; SHOW hba_file; SHOW shared_preload_libraries;"
admin -c "SELECT name,setting,sourcefile,pending_restart FROM pg_settings WHERE name IN ('max_connections','logging_collector','log_destination','log_min_duration_statement','auto_explain.log_min_duration','pg_stat_statements.track');"
admin -c "SELECT rule_number,type,database,user_name,address,auth_method,error FROM pg_hba_file_rules;"
admin -c "SELECT rolname,rolsuper,rolcreaterole,rolcreatedb,rolreplication,rolbypassrls FROM pg_roles WHERE rolname='onlyseans_app';"
admin -c "SELECT table_name,string_agg(privilege_type, ', ' ORDER BY privilege_type) AS privileges FROM information_schema.role_table_grants WHERE grantee='onlyseans_app' AND table_schema='public' GROUP BY table_name ORDER BY table_name;"
test "$(admin -Atc "SELECT count(*) FROM pg_auth_members WHERE member=(SELECT oid FROM pg_roles WHERE rolname='onlyseans_app')")" = 0
echo "=== Allowed SELECT; forbidden DDL and TRUNCATE ==="
app -c 'SELECT id,title FROM film ORDER BY id LIMIT 3;'
expect_error 42501 'CREATE TABLE public.db3_forbidden(id integer);'
expect_error 42501 'TRUNCATE film;'
expect_error 42501 'DELETE FROM folder WHERE false;'
expect_error 42501 'UPDATE analytic_event SET occurred_at=occurred_at WHERE false;'
echo "=== PostgreSQL statement timeout ==="
expect_error 57014 'SELECT pg_sleep(3);'
echo "=== PostgreSQL lock timeout: dedicated probe only ==="
PGAPPNAME=db3-lock-holder PGUSER="$ADMIN_USER" PGPASSWORD="$ADMIN_PASSWORD" \
	psql -X -v ON_ERROR_STOP=1 -c 'BEGIN; UPDATE db3_probe.lock_row SET value=value+1 WHERE id=1; SELECT pg_sleep(3); ROLLBACK;' >/evidence/lock-holder.txt 2>&1 &
holder=$!
trap 'wait "$holder" || true' EXIT
ready=false
for attempt in $(seq 1 30); do
	if test "$(admin -Atc "SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE application_name='db3-lock-holder' AND wait_event='PgSleep')")" = t; then
		ready=true
		break
	fi
	sleep 0.1
done
test "$ready" = true || {
	echo 'Lock holder did not become ready'
	exit 1
}
expect_error 55P03 'UPDATE db3_probe.lock_row SET value=value+1 WHERE id=1;'
wait "$holder"
trap - EXIT
echo "=== Successful slow query for logs and auto_explain ==="
app -c 'SELECT pg_sleep(0.25);'
echo "=== Actual application operation under runtime role ==="
curl --fail-with-body --silent --show-error "$API_URL/api/films?limit=2" >/evidence/films.json
jq -e 'type == "object" or type == "array"' /evidence/films.json >/dev/null
echo "=== Real registration and authenticated profile through auth/user ==="
credentials=$(mktemp)
cookies=$(mktemp)
registration=$(mktemp)
trap 'rm -f "$credentials" "$cookies" "$registration"' EXIT
suffix=$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
password=$(od -An -N12 -tx1 /dev/urandom | tr -d ' \n')
jq -nc --arg email "db3_$suffix@example.invalid" --arg username "db3_$suffix" \
	--arg password "Db3!$password" '{email:$email,username:$username,password:$password}' >"$credentials"
code=$(curl --silent --show-error -c "$cookies" -H 'Content-Type: application/json' \
	--data-binary "@$credentials" -o "$registration" -w '%{http_code}' "$API_URL/api/register")
test "$code" = 201 || {
	echo "Registration failed: HTTP $code"
	jq -r '.error // .message // "No error message"' "$registration"
	exit 1
}
jq -e '.user.id > 0 and (.login_required | not)' "$registration" >/dev/null
grep -q session_id "$cookies"
curl --fail --silent --show-error -b "$cookies" "$API_URL/api/me/profile" >/dev/null
for saved in true true false; do
	curl --fail --silent --show-error -b "$cookies" -X PUT -H 'Content-Type: application/json' \
		--data "{\"saved\":$saved}" "$API_URL/api/me/library/lists/favorite/1" >/evidence/library-response.json
	jq -e --argjson saved "$saved" '(.favorite | index(1) != null) == $saved' /evidence/library-response.json >/dev/null
done
echo 'Library INSERT, repeated UPSERT and item DELETE succeeded with restricted privileges.'
curl --fail --silent --show-error "$API_URL/api/persons?limit=2" >/dev/null
curl --fail --silent --show-error "$API_URL/api/films/1/reviews?limit=2" >/dev/null
echo 'Registration, session, profile, persons and reviews requests succeeded.'
echo "=== Quoted and SQL-like input via HTTP ==="
for query in Matrix "O'Reilly" "' OR 1=1 --"; do
	code=$(curl --silent --show-error -G "$API_URL/api/search/films" --data-urlencode "q=$query" -o /evidence/search-response.json -w '%{http_code}')
	printf 'Search input %q -> HTTP %s\n' "$query" "$code"
	test "$code" = 200 || test "$code" = 400
done
echo "=== Concurrent runtime sessions and application load ==="
pids=()
for attempt in $(seq 1 20); do
	curl --fail --silent "$API_URL/api/films?limit=2" >/dev/null &
	pids+=("$!")
done
admin -c "SELECT usename,application_name,state,count(*) FROM pg_stat_activity GROUP BY 1,2,3 ORDER BY 1,2,3;"
for pid in "${pids[@]}"; do wait "$pid"; done
echo "=== Statement statistics: runtime queries must be present ==="
admin -c "SELECT calls,rows,mean_exec_time,query FROM pg_stat_statements WHERE userid=(SELECT oid FROM pg_roles WHERE rolname='onlyseans_app') ORDER BY calls DESC LIMIT 15;"
test "$(admin -Atc "SELECT count(*)>0 FROM pg_stat_statements WHERE userid=(SELECT oid FROM pg_roles WHERE rolname='onlyseans_app')")" = t
echo "=== Rotate CSV log before pgBadger ==="
admin -c 'SELECT pg_rotate_logfile();'
echo 'Database/API checks passed. Run report.sh and inspect logs before publication.'
