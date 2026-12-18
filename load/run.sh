#!/usr/bin/env bash
# Runs the load test and then proves that nothing was lost or stored twice.
set -euo pipefail
cd "$(dirname "$0")/.."
export RUN_ID="K6$(date +%s)"
SUMMARY="$(mktemp)"
status=0
SUMMARY="$SUMMARY" k6 run --quiet load/fleet.js || status=$?

sent=$(sed -E 's/.*"uniqueFixesAccepted":([0-9]+).*/\1/' "$SUMMARY")
count() {
  docker compose exec -T timescaledb psql -U fleet -tAc "SELECT count(*) FROM positions WHERE vehicle_id LIKE '$RUN_ID-%'"
}
for _ in $(seq 30); do # the pipeline is asynchronous
  stored=$(count)
  [ "$stored" -ge "$sent" ] && break
  sleep 1
done
sleep 2
stored=$(count)
echo "unique fixes accepted: $sent, rows stored: $stored"
[ "$stored" -eq "$sent" ] || { echo "FAIL: lost or duplicated data"; exit 1; }
echo "OK: no loss, no duplicates"
exit "$status"
