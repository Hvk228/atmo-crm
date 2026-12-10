#!/usr/bin/env bash
set -euo pipefail
cd /workspaces/atmo-crm

if ! curl --fail --silent http://127.0.0.1:3000/health >/dev/null; then
  if [[ ! -x dist/freefsm ]]; then
    make compile
  fi
  nohup ./dist/freefsm > /tmp/atmo-preview.log 2>&1 < /dev/null &
fi

for attempt in $(seq 1 60); do
  if curl --fail --silent http://127.0.0.1:3000/health >/dev/null; then
    echo 'ATMO CRM is ready at http://localhost:3000'
    exit 0
  fi
  sleep 2
done

echo 'ATMO CRM did not become ready. Recent application log:' >&2
tail -80 /tmp/atmo-preview.log >&2 || true
exit 1
