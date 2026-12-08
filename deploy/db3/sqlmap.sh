#!/bin/bash
set -euo pipefail
test "$API_URL" = http://api-gateway:8080 || {
	echo 'Unexpected sqlmap target'
	exit 1
}
mkdir -p /evidence/sqlmap
rm -f /evidence/sqlmap/passed
for endpoint in films persons; do
	log="/evidence/sqlmap-$endpoint.txt"
	scan=(sqlmap -u "$API_URL/api/search/$endpoint?q=matrix&limit=5" -p q,limit
		--batch --level=1 --risk=1 --threads=1 --timeout=10 --retries=1
		--technique=BEU --flush-session --disable-coloring
		--output-dir="/evidence/sqlmap/$endpoint")
	printf '\n$ '
	printf '%q ' "${scan[@]}"
	printf '\n'
	"${scan[@]}" 2>&1 | tee "$log"
	if grep -Eiq 'is vulnerable|is injectable|identified the following injection|Type: (boolean|error|UNION)' "$log"; then
		echo 'FAIL: possible injection; investigate and rerun after fixing.'
		exit 1
	fi
	grep -Eiq 'all tested parameters do not appear to be injectable' "$log" || {
		echo 'INCONCLUSIVE: no completed negative result found'
		exit 1
	}
done
printf '%s\n' 'Both bounded sqlmap runs completed without reported injection.' >/evidence/sqlmap/passed
echo 'No injection reported in this bounded run. This does not prove all endpoints safe.'
