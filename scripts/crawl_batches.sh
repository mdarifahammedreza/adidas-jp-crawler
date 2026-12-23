#!/usr/bin/env bash
# Crawl in short batches with a break between them, until LIMIT products are
# saved. Each batch is a new run (a new browser session) that collects BATCH
# products and stops, well before the ~20 product pages after which the site
# blocks a session. A batch that is blocked anyway stops at once and saves;
# the next one starts after the break. Progress is kept by -resume.
#
#   scripts/crawl_batches.sh                  # defaults below
#   LIMIT=300 BATCH=15 BREAK=30m scripts/crawl_batches.sh
#
# Keep the machine awake, e.g.:
#   systemd-inhibit --what=idle:sleep --why=crawl scripts/crawl_batches.sh
set -u

LIMIT=${LIMIT:-300}        # products wanted in total (task: 200-300)
BATCH=${BATCH:-15}         # new products per run
BREAK=${BREAK:-30m}        # pause between runs
DELAY=${DELAY:-30s}        # pause between products inside a run
FIRST_WAIT=${FIRST_WAIT:-0} # wait before the first run (e.g. right after a block)
JSON=${JSON:-output/adidas_men.json}
LOG=${LOG:-crawl.log}

cd "$(dirname "$0")/.."
go build -o crawler ./cmd/crawler || exit 1

count() {
  python3 -c "import json,sys; print(len(json.load(open(sys.argv[1]))))" "$JSON" 2>/dev/null || echo 0
}

sleep "$FIRST_WAIT"
n=0
while :; do
  have=$(count)
  if [ "$have" -ge "$LIMIT" ]; then
    echo "$(date '+%F %T') done: $have products"
    break
  fi
  n=$((n + 1))
  echo "$(date '+%F %T') batch $n: have $have of $LIMIT"
  ./crawler -limit "$LIMIT" -batch "$BATCH" -resume -workers 1 -rps 0.3 -product-delay "$DELAY" 2>>"$LOG"
  status=$?
  echo "$(date '+%F %T') batch $n ended (exit $status), now $(count) products"
  [ "$(count)" -ge "$LIMIT" ] && continue
  sleep "$BREAK"
done
