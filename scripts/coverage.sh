set -euo pipefail

cd "$(dirname "$0")/.."
export GOWORK="$PWD/tests/go.work"

out_dir=coverage
profile="$out_dir/coverage.out"
report="$out_dir/coverage.html"

mkdir -p "$out_dir"

source_packages=(./api-gateway/... ./services/... ./shared/...)
test_packages=(./tests/...)
for module in ./tests/*/go.mod; do
    test_packages+=("${module%/go.mod}/...")
done
cover_packages=$(go list "${source_packages[@]}" | awk '
    $0 !~ /\/tests(\/|$)/ &&
    $0 !~ /\/shared\/proto(\/|$)/ &&
    $0 !~ /\/openapi(\/|$)/ {
        printf "%s%s", separator, $0
        separator = ","
    }
')

go test "${source_packages[@]}" "${test_packages[@]}" -coverpkg="$cover_packages" -coverprofile="$profile"

go tool cover -html="$profile" -o "$report"

total=$(go tool cover -func="$profile" | awk '/^total:/ { sub("%", "", $NF); print $NF }')

echo
echo "Общее покрытие: ${total}%"
echo "HTML-отчёт: $report"

if [[ -n "${COVERAGE_MIN:-}" ]]; then
    if awk -v total="$total" -v min="$COVERAGE_MIN" 'BEGIN { exit !(total < min) }'; then
        echo "Покрытие ниже порога ${COVERAGE_MIN}%" >&2
        exit 1
    fi
fi
