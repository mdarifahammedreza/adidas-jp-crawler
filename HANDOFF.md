# Handoff

State of the work on 23 December 2026, 17:10 (UTC+6). Deadline for the submission: 27 December.

## Where things stand

- **Code: done.** All task fields are collected and tested (`go test ./...` passes, `go vet` is clean). The README explains the site, the design, the spreadsheet layout and the bot protection.
- **Crawl: 177 of 300 products**, saved in `output/adidas_men.json` and `output/adidas_men.xlsx` (both in git, so `-resume` can continue from any machine).
- **Batches work.** The site blocks a browser session after about 20 product pages. Crawling in batches of 15 with 30 minute breaks ran seven batches in a row without a block (README, *Bot protection*). About 20 products per hour, so the remaining 123 take about 6 hours.
- The crawl was stopped cleanly between two batches (nothing in progress was lost).

| field | products (of 177) |
|---|---|
| size chart | 154 (23 empty, see below) |
| special functions | 41 (performance wear only) |
| reviews | 99 |
| coordinated products | 85 |
| warnings | 15 (mostly "no size guide button") |

## Continue the crawl (on any machine)

Needs **Go 1.24+**, **Google Chrome**, and a desktop session (the Chrome window must be visible; headless Chrome is blocked).

```bash
git clone git@github.com:mdarifahammedreza/adidas-jp-crawler.git   # or: git pull
cd adidas-jp-crawler
go test ./...

# crawl in batches until 300; keeps the machine awake while it runs
systemd-inhibit --what=idle:sleep --why=crawl scripts/crawl_batches.sh
```

- The script prints one line per batch (`batch N: have X of 300`, `batch N ended`); the crawler's own log goes to `crawl.log`.
- If the first batch is blocked at the start, the crawler waits and retries by itself (15 s, 1 min, 3 min). If it gives up, the script tries again after the 30 minute break. To start later, set `FIRST_WAIT=15m`.
- Ctrl+C at any time is safe: everything collected so far is saved, and running the script again continues from there.
- Keep the laptop **plugged in with the lid open**; a suspended machine stops the crawl. A stable connection helps: today two batches were lost to network drops.
- Settings can be changed with environment variables: `LIMIT=300 BATCH=15 BREAK=30m DELAY=30s`. If batches of 15 ever get blocked, use `BATCH=10` or `BREAK=45m`.

Check progress:

```bash
python3 -c "import json; print(len(json.load(open('output/adidas_men.json'))))"
python3 scripts/block_timeline.py crawl.log
```

## After the crawl

1. **Fill in missing size charts.** 23 products have none. Some really have no size guide (e.g. club merchandise with international sizes), some had not rendered the button in time. This visits only those products:

   ```bash
   go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 30s
   ```

   Run it after the crawl, not next to it (both write the same files). It is about 23 page views, so it fits in one batch-sized session. Products that still have none keep the warning.

2. **Check the spreadsheet:** open `output/adidas_men.xlsx`; `warnings` column mostly empty, `SizeChart` / `SizeChartWide` filled, special functions present for performance wear.

3. **Update the README** table under *Full crawl runs* with the last batches (start, end, products, blocks).

4. **Commit and push** `output/adidas_men.xlsx`, `output/adidas_men.json`, `README.md`.

5. **Send** the spreadsheet and the repository link to Venturas.

If 300 is not reached in time, anything from 200 up meets the task (200 to 300).

## Open points

- **GT8802** is in the product list but its detail API answers 404 (probably taken off the site). Every batch picks it up again and loses one slot to it. Harmless, but a permanent skip list for 404s would save that slot.
- `-workers` above 1 makes no sense with this site's limit; the parallel worker pool stays for sites (or times) without it.
