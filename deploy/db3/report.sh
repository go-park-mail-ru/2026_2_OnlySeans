#!/bin/bash
set -euo pipefail
mapfile -t logs < <(find /pgdata -type f -path '*/log/*.csv' | sort)
test "${#logs[@]}" -gt 0 || {
	echo "No PostgreSQL CSV logs found"
	exit 1
}
pgbadger -f csv -o /evidence/pgbadger.html "${logs[@]}"
python3 /work/extract_logs.py "${logs[@]}"
test -s /evidence/pgbadger.html
test -s /evidence/slow-queries.txt
test -s /evidence/auto-explain.txt
test -s /evidence/sql-errors.txt
echo 'pgBadger report, slow query, error and auto_explain evidence created.'
