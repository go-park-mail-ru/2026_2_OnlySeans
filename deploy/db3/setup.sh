#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
umask 077
test ! -e .env.db3 && test ! -e .redis-password || {
	echo "Local secrets already exist; preserve them." >&2
	exit 1
}
secret() { od -An -N32 -tx1 /dev/urandom | tr -d ' \n'; }
{
	echo DB_USER=db3_owner
	echo "DB_PASSWORD=$(secret)"
	echo DB_NAME=onlyseans_db3
	echo "DB3_APP_PASSWORD=$(secret)"
	echo RUSTFS_ACCESS_KEY=db3-storage
	echo "RUSTFS_SECRET_KEY=$(secret)"
	echo "REVIEWS_GRPC_TOKEN=$(secret)"
	echo S3_PUBLIC_ENDPOINT=http://localhost:28050
} >.env.db3
secret >.redis-password
mkdir -p deploy/db3/evidence
echo "Created ignored local secrets."
