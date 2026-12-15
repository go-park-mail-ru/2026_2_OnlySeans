#!/bin/sh
set -eu

root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
sources=$(mktemp)
trap 'rm -f "$sources"' EXIT

{
    printf '%s\n' 'SET standard_conforming_strings = on;' \
        'CREATE TEMP TABLE calendar_migration_sources (path text PRIMARY KEY, source text NOT NULL);' \
        'INSERT INTO pg_temp.calendar_migration_sources VALUES'

    separator=''
    for migration in \
        "$root"/db/migrations/*.up.sql \
        "$root"/services/catalog/db/migrations/*.up.sql \
        "$root"/services/catalog/db/migrations/*.compat.sql \
        "$root"/services/user/db/migrations/*.up.sql
    do
        printf "%s('" "$separator"
        printf '%s' "${migration#"$root"/}" | sed "s/'/''/g"
        printf "', '"
        sed "s/'/''/g" "$migration"
        printf "')"
        separator=','
    done
    printf ';\n'
} > "$sources"

psql --no-psqlrc --set ON_ERROR_STOP=1 "$@" \
    --file "$sources" --file "$root/db/upgrade_calendar.sql"
