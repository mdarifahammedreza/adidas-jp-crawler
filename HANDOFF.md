# Handoff

State of the work on 22 December 2026, 18:00 (UTC+6). Deadline for the submission: 27 December.

## Where things stand

- **Code: done.** All task fields are collected and tested (`go test ./...` passes, `go vet` is clean). The README explains the site, the design and the spreadsheet layout.
- **Crawl: in progress.** 61 of 300 products are saved in `output/adidas_men.json` / `output/adidas_men.xlsx`. The site's bot protection allows about 20 product pages per hour, then blocks the IP address for about 15 minutes (details in the README, section *Bot protection*). A 90 s pause per product was not enough (blocked after 18 products in 32 minutes).
- A paced run starts at about 18:08 with a 3.5 minute pause after each product (about 17 products per hour), to stay under that limit:

  ```bash
  go run ./cmd/crawler -limit 300 -resume -workers 1 -rps 0.3 -product-delay 3m30s -checkpoint 10 2> crawl.log
  ```

  At about 3.7 minutes per product the remaining 239 take about 15 hours (overnight and the next morning). Both files are saved every 10 products.

## How to continue

1. **Check progress:** count the products in the JSON file, and rebuild the block timeline from the log:

   ```bash
   python3 -c "import json; print(len(json.load(open('output/adidas_men.json'))))"
   python3 scripts/block_timeline.py crawl.log
   ```

2. **If the run stopped** (five pauses in a row, Ctrl+C, closed laptop), run the same command again. `-resume` keeps everything already saved and only crawls the missing products. If it is blocked right at the start, it gives up after about 4.5 minutes; wait an hour or more and try again rather than retrying in a loop.

3. **If it still gets blocked with the 3.5 minute pause,** the limit is lower than 20 products per hour. Raise the pause (`-product-delay 5m`) and note the new numbers in the README table.

4. **Keep the machine awake** for the whole run. On Linux:

   ```bash
   systemd-inhibit --what=idle:sleep --why="crawl" go run ./cmd/crawler ...
   ```

   A suspended laptop stops the crawl (and timers), and the Chrome window must stay open: headless Chrome is blocked.

## Before submitting

- [ ] At least 200 products in `output/adidas_men.xlsx` (the task asks for 200 to 300).
- [ ] Fill in missing size charts: 6 of the first 61 products have none (all `メンズ スポーツウェア`; unclear whether they have no size guide or the button had not appeared). After the crawl, run
      `go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 3m30s`
      (not while the crawl runs: both write the same files). Products that still have none keep the warning.
- [ ] Open the file and check: `warnings` column mostly empty, `SizeChart` / `SizeChartWide` filled, special functions present for performance wear.
- [ ] Add the final run to the README table under *Full crawl runs* (start time, settings, products, blocks).
- [ ] Commit `output/adidas_men.xlsx` (the JSON stays out of git, see `.gitignore`).
- [ ] Send the spreadsheet and the repository link to Venturas.

If the crawl cannot reach 200 products before the deadline, send what there is with the *Bot protection* section of the README as the explanation, and ask whether that is acceptable.

## Open points

- The exact limit is not known yet. Three runs point to about 20 product pages per hour per IP address; the 3.5 minute pacing run will confirm whether 17 per hour stays under it.
- `-workers` above 1 makes no sense with this limit; the parallel worker pool stays for sites (or times) without it.
