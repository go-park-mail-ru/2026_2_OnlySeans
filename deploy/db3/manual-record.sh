#!/bin/bash
set -euo pipefail
export SHELL=/bin/bash
test "$API_URL" = http://api-gateway:8080
test -t 0 || {
	echo 'Start this script in an interactive terminal, without -T.'
	exit 1
}
recording="/evidence/sqlmap-manual-$(date -u +%Y%m%dT%H%M%SZ).cast"
test ! -e "$recording"
export HISTFILE=/dev/null
export PS1='db3$ '
rm -f /evidence/sqlmap/passed
printf '\nRecording: %s\nType these commands, one at a time:\n\n' "$recording"
printf '  sqlmap --version\n  bash /work/sqlmap.sh\n  exit\n\n'
asciinema rec --title 'OnlySeans DB3: manual SQL injection checks' \
	--command '/bin/bash --noprofile --norc -i' "$recording"
test -s "$recording"
test -s /evidence/sqlmap/passed || {
	echo 'Recording saved, but the scan did not finish successfully. Send it for review.'
	exit 1
}
printf '\nSaved: %s\nNo upload was performed.\n' "$recording"
