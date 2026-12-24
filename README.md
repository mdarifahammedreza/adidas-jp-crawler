# adidas Japan men's wear crawler (Go)

Technical test for Venturas Ltd / Lazuli Inc.
It collects 200-300 men's clothing products from adidas Japan and writes them to one Excel file with several sheets (plus a JSON copy of the same data).

## Quick start

Requirements: **Go 1.24+** and **Google Chrome** (or Chromium) installed on the machine.

```bash
go mod download
go test ./...                      # unit tests, no network needed

# real crawl: short batches with breaks, the site blocks a session after ~20 product pages
systemd-inhibit --what=idle:sleep --why=crawl scripts/crawl_batches.sh
```

The output is `output/adidas_men.xlsx` (and `output/adidas_men.json`). With the pacing above a full crawl takes several hours; see [Bot protection](#bot-protection-what-happened-during-the-real-crawl) for why.

The crawler opens a **visible Chrome window** by default. adidas.jp blocks headless Chrome (403 "Access Denied"), so it needs a desktop session (on a server, use `xvfb-run`).

Useful flags:

| flag | default | meaning |
|---|---|---|
| `-limit` | 250 | products to collect |
| `-workers` | 2 | parallel browser tabs |
| `-rps` | 1 | max requests per second for the whole crawler |
| `-resume` | false | keep the products already in the `-json` file and only crawl the missing ones |
| `-product-delay` | 0 | pause after each product, per tab (e.g. `90s`), to stay under the site's limit |
| `-checkpoint` | 10 | save both files after every N new products (0 = only at the end) |
| `-refetch-size` | false | after a crawl: visit again only the saved products whose size chart is empty |
| `-batch` | 0 | crawl at most N new products, then save and stop; also stops at the first block (used by `scripts/crawl_batches.sh`) |
| `-retries` | 3 | retries for a failed API call (429, 5xx, network) |
| `-reviews` | 20 | newest reviews kept per product (0 = none) |
| `-no-size-chart` | false | skip the size guide (fast test run) |
| `-headless` | false | hide the Chrome window (the site currently blocks this) |
| `-out`, `-json` | output/... | output paths |

Ctrl+C stops the crawl early and still saves what was collected. To continue a stopped crawl:

```bash
go run ./cmd/crawler -limit 250 -resume
```

A quick smoke test: `go run ./cmd/crawler -limit 5 -workers 1`.

## How the site works (what I found)

`shop.adidas.jp` now redirects to `www.adidas.jp`. The pages are rendered with JavaScript, and the data comes from JSON APIs:

| data | source |
|---|---|
| product list (48 per page) | `GET /api/plp/content-engine?query=メンズ-ウェア・服&start=N` |
| product detail | `GET /api/products/{id}` |
| sizes in stock | `GET /api/products/{id}/availability` |
| rating summary, fit/length/comfort/quality | `GET /api/models/{model}/ratings?bazaarVoiceLocale=ja_JP` |
| reviews | `GET /api/models/{model}/reviews?bazaarVoiceLocale=ja_JP&includeLocales=ja*,en*&limit=N&offset=0&sort=newest` |
| size table | **no API**: HTML `<table>`s inside the "サイズガイド" `<dialog>` of the product page |

Notes:
- The ratings API returns zeros without `bazaarVoiceLocale`, and the reviews API fails without `includeLocales`. The page itself shows Japanese and English reviews, so the default is `ja*,en*`.
- The men's wear list also contains caps, bags and pet items. Only `category == "clothing"` is kept.
- Coordinated products are the "complete-the-look" links in the product detail.
- The size guide has two sections: `実寸サイズ` (measured product sizes) and `メンズ参考サイズ` (reference body sizes) with Tops / Bottoms tabs. Every tab's table is already in the DOM with its own `<caption>`, so each table is stored as `<section> / <caption>`, e.g. `メンズ参考サイズ / Bottoms`.
- Bot protection (Akamai): headless Chrome gets 403 whatever the user agent. A visible Chrome works, but only with its own user agent (a hardcoded one that does not match Chrome's client hints gets 403), and only after the home page's scripts have run for a few seconds. The crawler waits 5 s before the first API call and, at the start, retries with longer waits.
- During a crawl the site can block for about 10 minutes (seen with 3 tabs at 2 req/s, hence the slower defaults). A block is detected both as a 403 from an API and as the block page ("Reference Error ...") instead of the product page. Blocked products are **not skipped**: all workers pause together (2, 4, 8, 10, 10 minutes), reload the home page and retry the same product. If the site still blocks after the last pause, the crawl stops and saves what it has; `-resume` continues later.
- Some attributes change type between products (`productfit` is a list, not a string), so list attributes accept both.

## Bot protection: what happened during the real crawl

The task was written for the old `shop.adidas.jp`. The new site is behind Akamai bot protection, and most of the work of the real crawl was learning its limits. Everything below was measured from 22 to 24 December 2026 (times are local, UTC+6); `scripts/block_timeline.py` rebuilds these timelines from the crawler's log.

### First contact

| try | result |
|---|---|
| `curl` with a browser user agent | 403 |
| headless Chrome (any user agent) | 403 "Access Denied" page |
| visible Chrome with a hardcoded Windows / Chrome 131 user agent | 403: the user agent does not match the client hints Chrome sends |
| visible Chrome, its own user agent, API called right after the page loads | 403 |
| visible Chrome, its own user agent, API called **5 s** after the home page loaded | 200 |

So the crawler runs a visible Chrome with its own user agent, opens the home page, waits for the site's scripts to set their cookies, and only then calls the APIs with `fetch()` from inside the page.

### Full crawl runs

| start | settings | what happened |
|---|---|---|
| 12:10 | 3 tabs, 2 req/s | **6 products in 20 s, then blocked.** The first version skipped blocked products and lost 247 of 300 that way. The block lifted after about 10 minutes. |
| 12:24 | 2 tabs, 1 req/s, pause on block | blocked at the start, unblocked after 4.4 min; **21 products in 2.2 min, then blocked**; still blocked 13 min later, stopped |
| 12:49 | 1 tab, 0.3 req/s | blocked at the start, gave up after 4.5 min (0 products) |
| 14:24 | 1 tab, 0.3 req/s | still blocked at the start, about 2 hours after the block began, on the same IP address |
| 16:24 | 1 tab, 0.3 req/s, another network | unblocked after 1.5 min; **20 products in 6.2 min, then blocked**; unblocked after 14.9 min, **1 product**, blocked; unblocked after 14.8 min, **1 product**, blocked; stopped (22 products) |
| 17:18 | 1 tab, 0.3 req/s, 90 s pause per product | unblocked after 0.4 min; **18 products in 31.7 min, then blocked**; stopped (61 products in total) |
| next day 10:22 | 1 tab, 0.3 req/s, 3.5 min pause per product (the 18:08 start was delayed by a suspended laptop) | **18 products in 68.6 min, then blocked**; unblocked after ~15 min, **1 product**, blocked again; stopped (80 products in total) |
| 12:08 – 17:04 | batches of 15 products (a new browser session each), 30 min breaks, 30 s between products | **7 batches, 97 products, no block in the middle of a batch.** One batch was blocked at the start for 30 s and then ran normally. Two batches got nothing because the local network dropped (timeout, `ERR_NETWORK_CHANGED`); a few single products were skipped for the same reason and picked up by later batches. 177 products in total. |
| 23 Dec 22:03 – 23:36 | same, 30 min breaks, 30 s between products | **3 batches, 42 products, no block.** 219 products in total. |
| 23 Dec 23:57 – 00:25 | batches of 15, **15 min breaks, 10 s between products** | **2 batches, 28 products, no block**, about 6.5 min per batch. 247 products in total. |
| 24 Dec 18:41 – 19:49 | same | **4 batches, 53 products, no block.** **300 products in total.** |
| 24 Dec 20:06 – 20:16 | `-refetch-size`, 10 s between products | visited the 30 products without a size chart again in one session (more than the usual ~20 pages), no block. 4 filled; the other 26 pages have no size guide button. |

### Findings

- **The limit is about the number of product pages, not the request rate.** At 2 req/s with 3 tabs the block came after 21 products (2.2 min); at 0.3 req/s with one tab after 20 products (6.2 min); with a 90 s pause after every product, after 18 products (31.7 min). A 3.5 minute pause did not help either: blocked after 18 products in 68.6 minutes. **Each browser session gets about 20 product pages**, however slowly they are requested (an earlier guess of "20 per hour" did not survive this run).
- **A block lasts about 15 minutes** (10 the first time) and is not extended by the crawler's retries during the pause.
- **Batches of 15 stay under the limit:** seven batches in a row ran without a block, at about 14 products per 45 minutes (12 minutes of crawling, a 30 minute break). Nine more ran without a block after that, six of them with only a **15 minute break and 10 s between products** (about 15 products per 22 minutes), which finished the crawl.
- **After a block the same session gets one product at a time:** three times the site allowed exactly one product after the block lifted, then blocked again. A new browser session started about 15 minutes after a block got the full ~20 again.
- **The block is tied to the IP address.** The same address was still blocked two hours later; from another network the site answered again within seconds.
- **What the crawler does about it:** it never skips a blocked product. All tabs pause together (2, 4, 8, 10, 10 minutes), reload the home page and retry the same product. It recognises a block both as a 403 from an API and as the "Reference Error" page in place of a product page (the first version saved those as products with an empty size table). After five pauses in a row it stops, saves, and `-resume` continues later. For a full crawl it runs in **short batches** (`scripts/crawl_batches.sh`): each run collects 15 products, under the ~20 that trigger the block, and stops; the next run starts after a 30 minute break. A batch that is blocked anyway stops at once instead of waiting for one product per unblock. Each run is a new browser session; nothing about the crawler (IP address, browser, user agent) is hidden or changed between runs.
- **What it does not do:** no proxy rotation, no fingerprint spoofing, no fake mouse movement. Those would be getting around the site's protection rather than respecting it.

### Other things found on the live site

- `productfit` is a list on the live site (`["スリムフィット"]`), not a string; the first version failed to decode every such product.
- The size guide is a native `<dialog>`, not `[role="dialog"]`, and every tab's table is already in the DOM; the first version read no size table at all.
- Special functions are in `attribute_list.technologies` (in katakana, e.g. クライマクール, with English IDs in `technologies_ids`); `product_highlights`, which looked like the right field, does not exist in real responses.
- The grey category label above the product name (`メンズ パフォーマンス`) only comes from the list API's `subTitle`.

Each of these has a test built from a real response in `internal/adidas/testdata/`.

## Problems and solutions / 課題と解決策

### English

| # | problem | how it was solved |
|---|---|---|
| 1 | The task describes the old `shop.adidas.jp`. It now redirects to `www.adidas.jp`, the pages are built with JavaScript, and the HTML has almost no data. | Studied the site's network traffic and found the JSON APIs it uses (list, detail, availability, ratings, reviews). The crawler reads those instead of parsing HTML. |
| 2 | Bot protection (Akamai): `curl`, headless Chrome and a fake user agent all get 403 "Access Denied". | A real, visible Chrome driven by chromedp, with Chrome's own user agent. It opens the home page, waits 5 s for the site's scripts to set their cookies, then calls the APIs with `fetch()` from inside the page, like the site's own code. |
| 3 | Even then the site blocks a browser session after about 20 product pages, for about 15 minutes, and the block is tied to the IP address. Slowing down did not help: the limit is the number of pages, not the speed. | Measured it over several runs (see *Full crawl runs*), then crawled in **batches of 15 products**, each in a new browser session, with a break in between (`scripts/crawl_batches.sh`). Started with 30 min breaks and 30 s between products; once that was stable, 15 min breaks and 10 s worked too and roughly halved the time. No proxies or fingerprint tricks: the crawler stays a normal visitor. |
| 4 | The first version skipped blocked products (lost 247 of 300) and saved the block page ("Reference Error") as if it were a product. | A block is detected both as a 403 from an API and as the block page. All tabs then pause together (2, 4, 8, 10, 10 min) and retry the **same** product; nothing is skipped. In batch mode a block ends the run at once and the next batch continues. |
| 5 | The size table has no API. It is inside a `<dialog>` opened by the "サイズガイド" button, split over tabs (Tops / Bottoms). | The crawler clicks the button and reads every `<table>` of the dialog, using each table's `<caption>` to name it. Saved in long format (`SizeChart`) and laid out like the page (`SizeChartWide`). |
| 6 | Some size guides did not render in time, so some products had an empty size table. | Such products get a warning, and `-refetch-size` visits only those products again after the crawl. Products that really have no size guide keep the warning. Final result: 274 of 300 products have a size table; the other 26 pages have no size guide button at all. |
| 7 | API quirks: ratings are all zero without `bazaarVoiceLocale`, reviews fail without `includeLocales`, `productfit` is sometimes a list and sometimes a string, and special functions are in `technologies`, not in the field that looked right. | Found each one on the live site, fixed it, and added a test built from the real response (`internal/adidas/testdata/`). |
| 8 | The men's wear list also has caps, bags and pet items. | Only products with `category == "clothing"` are kept. |
| 9 | Things the old page had are gone on the new site: the size slider and the keyword tag links. | Sense of size comes from the reviewers' average fit rating; keyword tags are built from the page keywords and the product attributes. Both are explained in *Decisions and limitations*. |
| 10 | A full crawl takes hours: network drops, a sleeping laptop or Ctrl+C would lose work. | Files are saved every 10 products and on Ctrl+C, `-resume` continues from the saved JSON, and the batch script runs under `systemd-inhibit` so the machine does not sleep. |
| 11 | One listed product (GT8802) answers 404 on its detail API (taken off the site). | A 404 is not retried; the product is skipped with a log line. |

### 日本語

| # | 課題 | 解決方法 |
|---|---|---|
| 1 | 課題文は旧サイト `shop.adidas.jp` を前提にしていたが、現在は `www.adidas.jp` にリダイレクトされ、ページは JavaScript で描画されるため HTML にはほとんどデータがない。 | サイトの通信を調べ、サイト自身が使っている JSON API（商品一覧・詳細・在庫・評価・レビュー）を特定した。HTML を解析する代わりにこれらの API からデータを取得している。 |
| 2 | ボット対策（Akamai）により、`curl`、ヘッドレス Chrome、偽装したユーザーエージェントはすべて 403「Access Denied」になる。 | chromedp で通常表示の Chrome を操作し、Chrome 本来のユーザーエージェントを使用。トップページを開き、サイトのスクリプトが Cookie を設定するまで 5 秒待ってから、ページ内の `fetch()` で API を呼び出す（サイト自身のコードと同じ方法）。 |
| 3 | それでも 1 つのブラウザセッションで商品ページを約 20 件開くとブロックされ、約 15 分続く。ブロックは IP アドレス単位。速度を落としても効果はなく、制限は速度ではなくページ数だった。 | 複数回の実行で制限を計測し（*Full crawl runs* 参照）、**15 商品ずつのバッチ**に分けてクロールする方式にした。バッチごとに新しいブラウザセッションを使い、間に休憩を入れる（`scripts/crawl_batches.sh`）。最初は休憩 30 分・商品間 30 秒で安定を確認し、その後休憩 15 分・商品間 10 秒でも問題なく動いたため、所要時間をほぼ半分にできた。プロキシやフィンガープリント偽装は使わず、通常の訪問者として振る舞う。 |
| 4 | 初期版はブロックされた商品を読み飛ばし（300 件中 247 件を失った）、ブロックページ（「Reference Error」）を商品として保存していた。 | API の 403 とブロックページの両方でブロックを検知するようにした。検知するとすべてのタブが一斉に待機し（2・4・8・10・10 分）、**同じ商品**を再試行するため、商品が抜け落ちることはない。バッチモードではブロック時にその回を終了し、次のバッチで続きを取得する。 |
| 5 | サイズ表には API がない。「サイズガイド」ボタンで開く `<dialog>` の中にあり、タブ（Tops / Bottoms）に分かれている。 | ボタンをクリックし、ダイアログ内のすべての `<table>` を読み取り、各表の `<caption>` を表名として使う。縦持ち形式（`SizeChart`）と、ページと同じ横持ち形式（`SizeChartWide`）の両方で保存。 |
| 6 | サイズガイドの描画が間に合わず、サイズ表が空の商品があった。 | 該当商品には警告を記録し、クロール後に `-refetch-size` でその商品だけを再取得する。本当にサイズガイドがない商品は警告が残る。最終結果：300 件中 274 件にサイズ表があり、残り 26 件のページにはサイズガイドのボタン自体がない。 |
| 7 | API の癖：`bazaarVoiceLocale` がないと評価がすべて 0、`includeLocales` がないとレビュー取得が失敗、`productfit` はリストの場合と文字列の場合がある、特殊機能は想定したフィールドではなく `technologies` に入っている。 | 実サイトで 1 つずつ確認して修正し、実際のレスポンスを使ったテストを追加した（`internal/adidas/testdata/`）。 |
| 8 | メンズウェアの一覧に帽子・バッグ・ペット用品も含まれる。 | `category == "clothing"` の商品だけを残す。 |
| 9 | 旧サイトにあったサイズ感スライダーとキーワードタグのリンクが新サイトにはない。 | サイズ感はレビューの平均フィット評価から算出し、キーワードタグはページのキーワードと商品属性から作成した。詳細は *Decisions and limitations* に記載。 |
| 10 | 全件のクロールには数時間かかり、ネットワーク切断・PC のスリープ・Ctrl+C で作業が失われる恐れがある。 | 10 商品ごとと Ctrl+C 時にファイルを保存し、`-resume` で保存済みの JSON から再開できる。バッチスクリプトは `systemd-inhibit` の下で実行し、PC がスリープしないようにした。 |
| 11 | 一覧にある商品 1 件（GT8802）は詳細 API が 404 を返す（販売終了と思われる）。 | 404 は再試行せず、ログに記録して読み飛ばす。 |

## Design

```
cmd/crawler/        flags, Ctrl+C handling, -resume, checkpoints, saving the files
internal/crawler/   the job: product list, then a worker pool; cooldown.go pauses every tab on a block
internal/browser/   chromedp: one Chrome, one tab per worker, fetch() inside the page, size guide reader
internal/adidas/    URLs, API response structs, conversion to the model (pure functions, unit tested)
internal/model/     the clean Product type that the exporters use
internal/export/    Excel writer (excelize)
scripts/            crawl_batches.sh: full crawl in batches; block_timeline.py: block timeline from the log
```

The current state of the crawl and the next steps are in [`HANDOFF.md`](HANDOFF.md).

**Why a real browser (chromedp) and not `net/http`?**
1. The size table only exists in the page's DOM after clicking "サイズガイド".
2. The site has bot protection: plain HTTP (even `curl` with a browser user agent) gets 403. Calling the APIs with `fetch()` from inside a real page sends the same cookies and headers as the site's own JavaScript, so it behaves like a normal visitor.

**Politeness and reliability**
- One shared `rate.Limiter` (`-rps`, default 1 req/s) for every tab together.
- Limited concurrency: `-workers` tabs (default 2).
- Optional pause after every product (`-product-delay`), because the site limits the number of product pages, not only the request rate.
- Blocks are waited out, not skipped (see below), and every `-checkpoint` products both files are saved, so a long crawl that dies loses little.
- Retries with exponential backoff and jitter for network errors, 429 and 5xx. A 404 is not retried.
- Per-request timeouts. Only the product detail is required. If availability, ratings, reviews or the size chart fail, the product is kept and the problem is written to the `warnings` column.
- If a later list page fails, the crawl continues with the products already listed.
- Ctrl+C saves a partial file. A product that was cut off half way is left out instead of saved incomplete.
- Flags are checked at start (`-workers 0`, `-rps 0` etc. are rejected).

**Testability**: everything that parses data lives in `internal/adidas` and takes plain structs, so it is tested with saved API responses in `internal/adidas/testdata/`. The Excel writer is tested by writing a file and reading it back.

## Spreadsheet layout

All sheets are joined by `product_id`. Data with many rows per product (size table, reviews, images) is in long format, so it stays easy to filter and pivot.

| sheet | one row per | columns |
|---|---|---|
| Products | product | URL, breadcrumb, category (e.g. メンズ パフォーマンス), division (ウェア・服), name, prices, available sizes, sense of size, description title/text/items, special functions, care, keyword tags (comma-separated), rating summary, warnings |
| SizeChart | size-table cell | product_id, table, measurement, size, value (long format, for filtering and pivots) |
| SizeChartWide | measurement | product_id, table, measurement, then one column per size, smallest first (laid out like the page: J/ sizes, then international sizes) |
| Ratings | product | rating, review count, recommend %, fit, length, comfort, quality, 5★..1★ counts |
| Reviews | review | product_id, date, rating, title, text, reviewer ID, recommended, helpful votes, locale |
| Coordinates | coordinated product | product_id, coordinated product ID, name, price, image URL, page URL |
| Images | image or video | product_id, position, kind, URL |
| About | — | what each sheet and derived column means |

`output/sample_from_fixtures.xlsx` is a small sample built from one saved product (not crawl output), so you can see the layout without running the crawler.

## Decisions and limitations

- **Sense of size**: the new site has no size slider. It is taken from the reviewers' average "Fit" rating (1 = too tight, 5 = too loose): below 2.6 is 小さめ, above 3.4 is 大きめ, otherwise ちょうどいい. The raw number is kept too.
- **Keyword tags**: the old page had tag links at the bottom; the new page does not. Tags are built from the page keywords plus the product attributes (brand, category, colour, sport, product type, functions, technologies, features such as 通気性 / 速乾) and joined with commas.
- **Category**: the grey label above the product name. The list API sends it as `subTitle` (e.g. メンズ パフォーマンス); without it, it is built the same way (gender + brand line). The product group (ウェア・服) is in `division`.
- **Special functions**: the product's `technologies` attribute (e.g. `CLIMACOOL (クライマクール)`, `AEROREADY (エアロレディ)`), then bullet points that name a technology (UPF, テックフィット, recycled material, etc.). The new site has no separate text per technology, so the description is the longest bullet point or description sentence that mentions it. Lifestyle products (Originals) usually have none.
- **Reviews**: the newest `-reviews` reviews per product. Total counts are in the Ratings sheet.
- **Missing size charts**: a page without a サイズガイド button gets the warning `size chart: no size guide button on the page`. Some products really have none, but it also happens when the page was not fully rendered or was half blocked. `-refetch-size` visits only those products again after the crawl.
- The size guide is read from the page, so if adidas changes that panel's HTML, only `internal/browser/browser.go` (`sizeGuideJS`) needs updating.
