#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname -- "${BASH_SOURCE[0]}")/.."
[[ "$(pwd -P)" == /home/deploy/onlyseans-perf && "$(id -un)" == deploy ]] || { echo "Wrong isolated repo/user"; exit 1; }
[[ -f .env ]] || { echo "Test .env missing"; exit 1; }
getvar() { sed -n "s/^$1=//p" .env; }
export PERF_CONFIRM=isolated-onlyseans PGHOST=127.0.0.1
export PGUSER="$(getvar DB_USER)" PGDATABASE="$(getvar DB_NAME)" PGPORT="$(getvar DB_PORT)" PGPASSWORD="$(getvar DB_PASSWORD)"
export API_BASE_URL="http://127.0.0.1:$(getvar API_PORT)"
[[ "$PGDATABASE" == onlyseans_perf && "$PGUSER" == perf_user && "$PGPORT" == 25432 && "$API_BASE_URL" == http://127.0.0.1:28080 && -n "$PGPASSWORD" ]] || { echo "Unexpected DB/API config"; exit 1; }
unset PGHOSTADDR PGSERVICE
export PATH="$HOME/.local/bin:$PATH" PYTHONDONTWRITEBYTECODE=1 GIT_OPTIONAL_LOCKS=0
export RUN_ID=films-baseline-01 FILM_COUNT=100000 READ_LIMIT=20 READ_VUS=20 READ_DURATION=60s
OUT="perf_test/results/$RUN_ID"
[[ -d "$OUT" ]] || { echo "Missing baseline results"; exit 1; }
mkdir "$OUT/optimization-started" || { echo "Already started; do not retry before review"; exit 1; }
[[ -z "$(find "$OUT" -maxdepth 1 -name 'indexes-restored-offset-*' -o -name 'optimized-offset-*')" ]] || { echo "Existing optimization metrics; stop"; exit 1; }
command -v k6 >/dev/null
compose=(sudo docker compose -p onlyseans-perf)
"${compose[@]}" ps
catalog_id="$("${compose[@]}" ps -q catalog)"
[[ -n "$catalog_id" ]] || { echo "Catalog service is missing"; exit 1; }
[[ "$(sudo docker inspect --format '{{ index .Config.Labels "com.docker.compose.project" }}' "$catalog_id")" == onlyseans-perf ]] || { echo "Wrong catalog container"; exit 1; }
old_image="$(sudo docker inspect --format '{{.Image}}' "$catalog_id")"
df -h /
[[ "$(df -Pk / | awk 'NR==2 {print $4}')" -ge 4194304 ]] || { echo "Less than 4 GiB free; stop"; exit 1; }
python3 perf_test/optimization.py preflight

echo "PHASE 1: original SQL, restored indexes"
bash perf_test/server.sh restore
python3 perf_test/optimization.py verify-indexes
for offset in 0 90000; do
  python3 perf_test/run.py read --phase indexes-restored --offset "$offset"
done
for offset in 0 90000; do
  python3 perf_test/run.py diagnose --phase indexes-restored --offset "$offset"
done
python3 perf_test/report.py "$OUT" > "$OUT/metrics-indexes-restored.md"

echo "Candidate SQL plan (before Go build)"
psql -X -w -v ON_ERROR_STOP=1 -v page_offset=90000 -v page_limit=20 -f perf_test/diagnose-optimized.sql > "$OUT/candidate-deep-plan.txt" 2>&1
echo "PHASE 2: optimized SQL, same restored indexes"
python3 perf_test/optimization.py patch
"${compose[@]}" build catalog
"${compose[@]}" up -d --no-deps --no-build --force-recreate catalog
"${compose[@]}" ps catalog
new_id="$("${compose[@]}" ps -q catalog)"
[[ -n "$new_id" && "$new_id" != "$catalog_id" ]] || { echo "Catalog recreation failed"; exit 1; }
new_image="$(sudo docker inspect --format '{{.Image}}' "$new_id")"
[[ "$new_image" != "$old_image" ]] || { echo "Catalog image unchanged; stop"; exit 1; }
printf 'original=%s\noptimized=%s\n' "$old_image" "$new_image" > "$OUT/catalog-images.txt"
python3 perf_test/optimization.py verify-optimized
for offset in 0 90000; do
  python3 perf_test/run.py read --phase optimized --offset "$offset"
done
for offset in 0 90000; do
  psql -X -w -v ON_ERROR_STOP=1 -v page_offset="$offset" -v page_limit=20 -f perf_test/diagnose-optimized.sql > "$OUT/optimized-offset-$offset-plan.txt" 2>&1
done
python3 perf_test/report.py "$OUT" | tee "$OUT/metrics-final.md"
echo "OPTIMIZATION COMPLETE"
