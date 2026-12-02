#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

out_dir=coverage
profile="$out_dir/coverage.out"
report="$out_dir/coverage.html"
coverage_min="${COVERAGE_MIN:-60}"

mkdir -p "$out_dir"

source_packages=(./api-gateway/... ./services/... ./shared/...)
cover_packages=$(go list "${source_packages[@]}" | awk '
    $0 !~ /\/tests(\/|$)/ && $0 !~ /\/shared\/proto(\/|$)/ {
        printf "%s%s", separator, $0
        separator = ","
    }
')

go test "${source_packages[@]}" -coverpkg="$cover_packages" -coverprofile="$profile"

go tool cover -html="$profile" -o "$report"

total=$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $NF); print $NF }')

echo
echo "Общее покрытие: ${total}%"
echo "HTML-отчёт: $report"

if awk -v total="$total" -v min="$coverage_min" 'BEGIN { exit !(total < min) }'; then
	echo "Покрытие ниже порога ${coverage_min}%" >&2
	exit 1
fi
