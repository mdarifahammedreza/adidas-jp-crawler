# Handoff

State of the work on 23 December 2026, 12:00 (UTC+6). Deadline for the submission: 27 December.

## Where things stand

- **Code: done.** All task fields are collected and tested (`go test ./...` passes, `go vet` is clean). The README explains the site, the design, the spreadsheet layout and the bot protection.
- **Crawl: in progress.** 80 of 300 products are saved in `output/adidas_men.json` / `output/adidas_men.xlsx`. The site blocks a browser session after about 20 product pages, whatever the pace, and after that the same session gets only one product per unblock (details in the README, section *Bot protection*).
- The crawl now runs in batches, started at 12:08 on 23 December:

  ```bash
  FIRST_WAIT=15m systemd-inhibit --what=idle:sleep --why=crawl scripts/crawl_batches.sh
  ```

  Each batch is a new run that collects 15 products and stops (or stops at once if blocked), then the script waits 30 minutes. About 20 products per hour, so the remaining 220 take about 11 hours. The script's progress lines are on its stdout, the crawler's log goes to `crawl.log`.

## How to continue

1. **Check progress:** count the products in the JSON file, and rebuild the block timeline from the log:

   ```bash
   python3 -c "import json; print(len(json.load(open('output/adidas_men.json'))))"
   python3 scripts/block_timeline.py crawl.log
   ```

2. **If the script stopped** (Ctrl+C, closed laptop), start it again; set `FIRST_WAIT=15m` if the last batch was blocked. `-resume` keeps everything already saved and only crawls the missing products. If it is blocked right at the start, it gives up after about 4.5 minutes; wait an hour or more and try again rather than retrying in a loop.

3. **If batches of 15 get blocked,** lower the batch (`BATCH=10`) or lengthen the break (`BREAK=45m`), and note the numbers in the README table. `python3 scripts/block_timeline.py crawl.log` shows when each block came.

4. **Keep the machine awake** for the whole run. On Linux:

   ```bash
   systemd-inhibit --what=idle:sleep --why="crawl" go run ./cmd/crawler ...
   ```

   A suspended laptop stops the crawl (and timers), and the Chrome window must stay open: headless Chrome is blocked.

## Before submitting

- [ ] At least 200 products in `output/adidas_men.xlsx` (the task asks for 200 to 300).
- [ ] Fill in missing size charts: 8 of the first 80 products have none (mostly `メンズ スポーツウェア`, one Liverpool FC jacket; unclear whether they have no size guide or the button had not appeared). After the crawl, run
      `go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 3m30s`
      (not while the crawl runs: both write the same files). Products that still have none keep the warning.
- [ ] Open the file and check: `warnings` column mostly empty, `SizeChart` / `SizeChartWide` filled, special functions present for performance wear.
- [ ] Add the final run to the README table under *Full crawl runs* (start time, settings, products, blocks).
- [ ] Commit `output/adidas_men.xlsx` (the JSON stays out of git, see `.gitignore`).
- [ ] Send the spreadsheet and the repository link to Venturas.

If the crawl cannot reach 200 products before the deadline, send what there is with the *Bot protection* section of the README as the explanation, and ask whether that is acceptable.

## Open points

- Not yet known: how long a break a new session needs. 15 minutes after a block was enough once; the batches use 30.
- `-workers` above 1 makes no sense with this limit; the parallel worker pool stays for sites (or times) without it.
