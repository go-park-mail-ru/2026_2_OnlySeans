#!/bin/sh
set -eu
psql --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
	--set=ON_ERROR_STOP=1 --set=app_password="$DB3_APP_PASSWORD" \
	--file=/opt/db3/roles.sql
