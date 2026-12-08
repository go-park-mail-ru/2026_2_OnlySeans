#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
docker compose --env-file .env.db3 -p onlyseans-db3 -f docker-compose.yaml -f deploy/db3/compose.yaml \
	stats --no-stream api-gateway auth user persons catalog reviews db
echo 'CPU: percent; RAM: bytes with units; NET I/O: cumulative received/sent bytes.'
echo 'Repeat during load; network rate = delta bytes / elapsed seconds.'
echo 'HTTP RPS: sum(rate(HTTP_requests_total{job="backend"}[1m]))'
echo 'RPC/s: sum by(job,method)(rate(grpc_requests_total[1m]))'
