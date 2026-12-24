#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname -- "${BASH_SOURCE[0]}")/.."
[[ -f .env ]] || { echo "Test .env missing" >&2; exit 1; }
getvar() { sed -n "s/^$1=//p" .env; }
export PERF_CONFIRM=isolated-onlyseans PGHOST=127.0.0.1
export PGUSER="$(getvar DB_USER)" PGDATABASE="$(getvar DB_NAME)" PGPORT="$(getvar DB_PORT)" PGPASSWORD="$(getvar DB_PASSWORD)"
export API_BASE_URL="http://127.0.0.1:$(getvar API_PORT)"
[[ "$PGDATABASE" == onlyseans_perf && "$PGUSER" == perf_user && "$PGPORT" == 25432 && "$API_BASE_URL" == http://127.0.0.1:28080 && -n "$PGPASSWORD" ]] || { echo "Unexpected DB/API config; stop" >&2; exit 1; }
export PATH="$HOME/.local/bin:$PATH"
creds="$HOME/.config/onlyseans-perf/admin.env"
load_credentials() {
  [[ -f "$creds" ]] || { echo "Run prepare first" >&2; exit 1; }
  export PERF_ADMIN_EMAIL="$(sed -n 's/^PERF_ADMIN_EMAIL=//p' "$creds")"
  export PERF_ADMIN_PASSWORD="$(sed -n 's/^PERF_ADMIN_PASSWORD=//p' "$creds")"
  [[ "$PERF_ADMIN_EMAIL" == perf-admin@example.test && -n "$PERF_ADMIN_PASSWORD" ]]
}
case "${1:-}" in
  prepare)
    if ! command -v k6 >/dev/null; then
      [[ "$(uname -m)" == x86_64 ]] || { echo "k6 installer expects amd64" >&2; exit 1; }
      mkdir -p "$HOME/.local/bin"
      temp="$(mktemp -d)"
      trap 'rm -f -- "$temp/k6.tar.gz"; rmdir -- "$temp" 2>/dev/null || true' EXIT
      curl -fsSL --retry 3 https://github.com/grafana/k6/releases/download/v1.0.0/k6-v1.0.0-linux-amd64.tar.gz -o "$temp/k6.tar.gz"
      printf '%s  %s\n' 5eb2236bc76a3c5cced12aaf0fd76c4b1ceac5ea040c70388a3d272b46595b59 "$temp/k6.tar.gz" | sha256sum -c
      tar -xzf "$temp/k6.tar.gz" -C "$HOME/.local/bin" --strip-components=1 k6-v1.0.0-linux-amd64/k6
    fi
    k6 version
    if [[ ! -f "$creds" ]]; then
      mkdir -p "$(dirname "$creds")"
      python3 -c 'from pathlib import Path; import secrets,sys; p=Path(sys.argv[1]); f=p.open("x"); f.write("PERF_ADMIN_EMAIL=perf-admin@example.test\nPERF_ADMIN_PASSWORD=Perf1"+secrets.token_hex(10)+"\n"); f.close()' "$creds"
    fi
    load_credentials
    if [[ ! -e perf_test/init.sql && ! -e perf_test/baseline ]]; then
      python3 perf_test/baseline.py snapshot
    fi
    role="$(psql -X -w -v ON_ERROR_STOP=1 -At -c "SELECT r.code FROM public.account a JOIN public.role r ON r.id=a.role_id WHERE a.email='perf-admin@example.test'")"
    if [[ "$role" == "" ]]; then
      python3 perf_test/run.py bootstrap-admin
    elif [[ "$role" != admin ]]; then
      echo "Unexpected existing role; stop" >&2; exit 1
    fi
    echo "PREPARE OK. No indexes removed yet."
    ;;
  drop)
    python3 perf_test/baseline.py drop
    ;;
  smoke)
    load_credentials
    [[ -f perf_test/baseline/indexes-after-drop.json ]] || { echo "Run drop before tests" >&2; exit 1; }
    python3 perf_test/smoke.py
    ;;
  full)
    load_credentials
    [[ -f perf_test/baseline/indexes-after-drop.json && ! -f perf_test/baseline/indexes-after-restore.json ]] || { echo "Baseline not active" >&2; exit 1; }
    [[ "$(psql -X -w -At -c 'SELECT count(*) FROM public.film')" == 0 ]] || { echo "Expected empty film table" >&2; exit 1; }
    export RUN_ID=films-baseline-01 FILM_COUNT=100000 CREATE_VUS=20 CREATE_MAX_DURATION=2h READ_LIMIT=20 READ_VUS=20 READ_DURATION=60s
    python3 perf_test/run.py create
    psql -X -w -v ON_ERROR_STOP=1 -c 'ANALYZE public.film; ANALYZE public.film_file; ANALYZE public.film_genre;'
    python3 perf_test/run.py read --phase baseline --offset 0
    python3 perf_test/run.py read --phase baseline --offset 90000
    python3 perf_test/run.py diagnose --phase baseline --offset 0
    python3 perf_test/run.py diagnose --phase baseline --offset 90000
    python3 perf_test/report.py perf_test/results/films-baseline-01 | tee perf_test/results/films-baseline-01/metrics.md
    echo "BASELINE COMPLETE"
    ;;
  restore)
    python3 perf_test/baseline.py restore
    ;;
  *)
    echo "Usage: bash perf_test/server.sh prepare|drop|smoke|full|restore" >&2; exit 1;;
esac
