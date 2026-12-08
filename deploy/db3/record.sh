#!/bin/bash
set -euo pipefail
export SHELL=/bin/bash
rm -f /evidence/sqlmap/passed
asciinema rec --overwrite --title 'OnlySeans DB3: SQL injection checks' \
	--command '/bin/bash /work/sqlmap.sh' /evidence/sqlmap.cast
test -s /evidence/sqlmap.cast
test -s /evidence/sqlmap/passed || {
	echo 'SQLmap checks did not complete successfully'
	exit 1
}
echo 'Review sqlmap.cast and scan logs. Do not upload until the user approves.'
