#!/bin/sh
set -eu
app_password=$PGPASSWORD
export PGUSER="$ADMIN_USER" PGPASSWORD="$ADMIN_PASSWORD"
exec psql -X -v ON_ERROR_STOP=1 --set=app_password="$app_password" --file=/work/roles.sql
