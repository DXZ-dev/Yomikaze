#!/bin/bash
set -eu
dir=/run/mangaku-engine-watchdog
mkdir -p "$dir"
state=$dir/consecutive-failures
healthy=no
if body=$(curl -fsS --max-time 5 http://127.0.0.1:4570/health) && printf '%s' "$body" |
 python3 -c 'import json,sys; h=json.load(sys.stdin); sys.exit(not (h["ok"] and h["sources"]>0 and h["availableSlots"]>0))'; then
 healthy=yes
fi
if [ "$healthy" = yes ]; then
 printf '0\n' > "$state"
 exit 0
fi
count=0
if [ -s "$state" ]; then read -r count < "$state"; fi
count=$((count + 1))
printf '%s\n' "$count" > "$state"
if [ "$count" -lt 3 ]; then exit 0; fi
printf 'Restarting Mangakun engine after three failed or saturated checks.\n'
systemctl restart mangaku-engine.service
printf '0\n' > "$state"
