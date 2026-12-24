# Handoff

State of the work on 24 December 2026, 20:20 (UTC+6). Deadline for the submission: 27 December.

## Where things stand

- **Code: done.** All task fields are collected and tested (`go test ./...` passes). The README explains the site, the design, the spreadsheet layout, the bot protection, and the problems met and how they were solved (in English and Japanese).
- **Crawl: done, 300 of 300 products**, saved in `output/adidas_men.json` and `output/adidas_men.xlsx`.
- **Size charts refetched.** The 30 products without a size chart were visited again: 4 filled, the other 26 pages have no size guide button.
- No block in the last 16 batches. The last 10 used 15 minute breaks and 10 s between products, about 15 products per 22 minutes.

| field | products (of 300) |
|---|---|
| size chart | 274 (26 pages have no size guide) |
| special functions | 84 (performance wear only) |
| reviews | 185 |
| coordinated products | 149 |
| warnings | 26 (all "no size guide") |

## Left to do

1. **Check the spreadsheet:** open `output/adidas_men.xlsx`; `SizeChart` / `SizeChartWide` filled, special functions present for performance wear.
2. **Send** the spreadsheet and the repository link to Venturas.

## Crawl again (on any machine)

Needs **Go 1.24+**, **Google Chrome**, and a desktop session (the Chrome window must be visible; headless Chrome is blocked).

```bash
git clone git@github.com:mdarifahammedreza/adidas-jp-crawler.git
cd adidas-jp-crawler
go test ./...

# crawl in batches until LIMIT; keeps the machine awake, also with the lid closed
BREAK=15m DELAY=10s systemd-inhibit --what=idle:sleep:handle-lid-switch --why=crawl scripts/crawl_batches.sh

# afterwards: visit again the products without a size chart
go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 10s
```

- The script prints one line per batch (`batch N: have X of 300`, `batch N ended`); the crawler's own log goes to `crawl.log`.
- Ctrl+C at any time is safe: everything collected so far is saved, and running the script again continues from there.
- Settings: `LIMIT=300 BATCH=15 BREAK=30m DELAY=30s` are the script's defaults. If batches ever get blocked with the faster settings, go back to `BREAK=30m`, or use `BATCH=10`.
- The block is tied to the IP address; after a block, wait at least 15 minutes (`FIRST_WAIT=15m`).

## Open points

- `-workers` above 1 makes no sense with this site's limit; the parallel worker pool stays for sites (or times) without it.
- **GT8802** (detail API 404) was on the list until 23 December and cost one slot per batch; on 24 December it was no longer listed.
