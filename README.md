# Online Technical Test for the position of "Golang Engineer"

**adidas Japan メンズウェア クローラー（Go） / adidas Japan men's wear crawler (Go)**

Venturas Ltd / Lazuli Inc.

> 言語を選択してください / Choose a language: 見出しをクリックすると開閉します / click a heading to open or close it.

<details open>
<summary><h2>🇯🇵 日本語</h2></summary>

Venturas Ltd / Lazuli Inc. の技術課題です。
adidas Japan からメンズの衣料品 200〜300 件を収集し、複数シートを持つ 1 つの Excel ファイルに出力します（同じデータの JSON も出力します）。

## クイックスタート

必要なもの：**Go 1.24 以上** と **Google Chrome**（または Chromium）。

```bash
go mod download
go test ./...                      # ユニットテスト（ネットワーク不要）

# 本番のクロール：休憩を挟んだ短いバッチで実行（サイトは商品ページ約 20 件でセッションをブロックする）
BREAK=15m DELAY=10s systemd-inhibit --what=idle:sleep:handle-lid-switch --why=crawl scripts/crawl_batches.sh

# その後：サイズ表が空の商品だけを再取得
go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 10s
```

出力は `output/adidas_men.xlsx`（と `output/adidas_men.json`）です。上記のペースでは 300 件のクロールに約 7 時間かかります。理由は「ボット対策：実際のクロールで起きたこと」を参照してください。

クローラーはデフォルトで **Chrome のウィンドウを表示** して動きます。adidas.jp はヘッドレス Chrome をブロックする（403「Access Denied」）ため、デスクトップ環境が必要です（サーバーでは `xvfb-run` を使用）。

主なフラグ：

| フラグ | デフォルト | 意味 |
|---|---|---|
| `-limit` | 250 | 収集する商品数 |
| `-workers` | 2 | 並列で使うブラウザのタブ数 |
| `-rps` | 1 | クローラー全体での 1 秒あたりの最大リクエスト数 |
| `-resume` | false | `-json` ファイルにある商品はそのまま残し、足りない分だけをクロールする |
| `-product-delay` | 0 | タブごとに商品 1 件ごとに入れる待ち時間（例：`90s`）。サイトの制限内に収めるため |
| `-checkpoint` | 10 | 新しい商品 N 件ごとに両方のファイルを保存（0 = 最後にだけ保存） |
| `-refetch-size` | false | クロール後に、サイズ表が空の保存済み商品だけを再訪問する |
| `-batch` | 0 | 新しい商品を最大 N 件だけクロールして保存・終了する。最初のブロックでも終了する（`scripts/crawl_batches.sh` が使用） |
| `-retries` | 3 | 失敗した API 呼び出しの再試行回数（429、5xx、ネットワークエラー） |
| `-reviews` | 10 | 商品ごとに保存する新しいレビューの件数。最大 10（レビュー API は 1 回のリクエストで 10 件までしか返さない）。0 = 保存しない |
| `-count` | false | `-json` ファイルの商品数を表示して終了（`scripts/crawl_batches.sh` が使用） |
| `-no-size-chart` | false | サイズガイドを読み飛ばす（高速なテスト用） |
| `-headless` | false | Chrome のウィンドウを表示しない（現在サイトにブロックされる） |
| `-out`, `-json` | output/... | 出力先のパス |

Ctrl+C でクロールを途中で止めても、それまでに集めたデータは保存されます。止めたクロールを続けるには：

```bash
go run ./cmd/crawler -limit 250 -resume
```

簡単な動作確認：`go run ./cmd/crawler -limit 5 -workers 1`

## サイトの仕組み（調査結果）

`shop.adidas.jp` は現在 `www.adidas.jp` にリダイレクトされます。ページは JavaScript で描画され、データは JSON API から取得されています。

| データ | 取得元 |
|---|---|
| 商品一覧（1 ページ 48 件） | `GET /api/plp/content-engine?query=メンズ-ウェア・服&start=N` |
| 商品詳細 | `GET /api/products/{id}` |
| 在庫のあるサイズ | `GET /api/products/{id}/availability` |
| 評価の概要、フィット・丈・快適さ・品質 | `GET /api/models/{model}/ratings?bazaarVoiceLocale=ja_JP` |
| レビュー | `GET /api/models/{model}/reviews?bazaarVoiceLocale=ja_JP&includeLocales=ja*,en*&limit=N&offset=0&sort=newest` |
| サイズ表 | **API なし**：商品ページの「サイズガイド」`<dialog>` 内の HTML `<table>` |

補足：
- 評価 API は `bazaarVoiceLocale` がないとすべて 0 を返し、レビュー API は `includeLocales` がないと失敗します。ページ自体は日本語と英語のレビューを表示しているため、デフォルトは `ja*,en*` です。
- メンズウェアの一覧には帽子・バッグ・ペット用品も含まれます。`category == "clothing"` の商品だけを残します。
- コーディネート商品は、商品詳細の「complete-the-look」のリンクです。
- サイズガイドには `実寸サイズ`（商品の実寸）と `メンズ参考サイズ`（参考の体のサイズ）の 2 つのセクションがあり、Tops / Bottoms のタブがあります。各タブの表は最初から DOM にあり、それぞれ `<caption>` を持つため、表は `<セクション> / <caption>` の形で保存します（例：`メンズ参考サイズ / Bottoms`）。
- ボット対策（Akamai）：ヘッドレス Chrome はユーザーエージェントに関係なく 403 になります。表示ありの Chrome なら動きますが、Chrome 本来のユーザーエージェントの場合に限ります（Chrome が送るクライアントヒントと一致しない固定のユーザーエージェントは 403）。さらに、トップページのスクリプトが数秒動いた後でないと通りません。クローラーは最初の API 呼び出しの前に 5 秒待ち、開始時には待ち時間を延ばしながら再試行します。
- クロール中、サイトは約 10 分間ブロックすることがあります（3 タブ・2 req/s のときに発生したため、デフォルトを遅くしています）。ブロックは API の 403 と、商品ページの代わりに表示されるブロックページ（「Reference Error ...」）の両方で検知します。ブロックされた商品は**読み飛ばしません**。すべてのワーカーが一斉に待機し（2・4・8・10・10 分）、トップページを再読み込みして同じ商品を再試行します。最後の待機の後もブロックが続く場合はクロールを止めてそこまでを保存し、後で `-resume` で続けます。
- 商品によって型が変わる属性があります（`productfit` が文字列ではなくリスト）。そのため、リスト型の属性はどちらの型も受け付けます。

## ボット対策：実際のクロールで起きたこと

課題は旧サイト `shop.adidas.jp` を前提に書かれていました。新しいサイトは Akamai のボット対策の内側にあり、実際のクロール作業の大半はその制限を調べることでした。以下はすべて 2026 年 12 月 22〜24 日に計測したものです（時刻は現地時間、UTC+6）。

### 最初のアクセス

| 試したこと | 結果 |
|---|---|
| ブラウザのユーザーエージェントを付けた `curl` | 403 |
| ヘッドレス Chrome（ユーザーエージェントは問わず） | 403「Access Denied」ページ |
| 表示ありの Chrome、Windows / Chrome 131 の固定ユーザーエージェント | 403：ユーザーエージェントが Chrome の送るクライアントヒントと一致しない |
| 表示ありの Chrome、本来のユーザーエージェント、ページ読み込み直後に API を呼び出し | 403 |
| 表示ありの Chrome、本来のユーザーエージェント、トップページ読み込みの **5 秒後** に API を呼び出し | 200 |

そのため、クローラーは本来のユーザーエージェントのまま表示ありの Chrome を起動し、トップページを開き、サイトのスクリプトが Cookie を設定するのを待ってから、ページ内の `fetch()` で API を呼び出します。

### クロールの実行記録

| 開始 | 設定 | 結果 |
|---|---|---|
| 12:10 | 3 タブ、2 req/s | **20 秒で 6 件、その後ブロック。** 初期版はブロックされた商品を読み飛ばしていたため、300 件中 247 件を失った。約 10 分後にブロック解除。 |
| 12:24 | 2 タブ、1 req/s、ブロック時に待機 | 開始時にブロック、4.4 分後に解除。**2.2 分で 21 件、その後ブロック。** 13 分後もブロックが続いたため停止 |
| 12:49 | 1 タブ、0.3 req/s | 開始時にブロック、4.5 分後にあきらめた（0 件） |
| 14:24 | 1 タブ、0.3 req/s | 同じ IP アドレスで、ブロック開始から約 2 時間後も開始時にブロックされたまま |
| 16:24 | 1 タブ、0.3 req/s、別のネットワーク | 1.5 分後に解除。**6.2 分で 20 件、その後ブロック。** 14.9 分後に解除されて **1 件**、またブロック。14.8 分後に解除されて **1 件**、またブロック。停止（22 件） |
| 17:18 | 1 タブ、0.3 req/s、商品ごとに 90 秒待機 | 0.4 分後に解除。**31.7 分で 18 件、その後ブロック。** 停止（合計 61 件） |
| 翌日 10:22 | 1 タブ、0.3 req/s、商品ごとに 3.5 分待機（18:08 開始の予定がノート PC のスリープで遅れた） | **68.6 分で 18 件、その後ブロック。** 約 15 分後に解除されて **1 件**、再びブロック。停止（合計 80 件） |
| 12:08 – 17:04 | 15 件ずつのバッチ（毎回新しいブラウザセッション）、休憩 30 分、商品間 30 秒 | **7 バッチ・97 件、バッチの途中でのブロックなし。** 1 つのバッチは開始時に 30 秒ブロックされたが、その後は通常どおり動いた。2 つのバッチはローカルネットワークの切断（タイムアウト、`ERR_NETWORK_CHANGED`）で 0 件。同じ理由で数件が読み飛ばされたが、後のバッチで取得された。合計 177 件。 |
| 12/23 22:03 – 23:36 | 同じ、休憩 30 分、商品間 30 秒 | **3 バッチ・42 件、ブロックなし。** 合計 219 件。 |
| 12/23 23:57 – 00:25 | 15 件ずつのバッチ、**休憩 15 分、商品間 10 秒** | **2 バッチ・28 件、ブロックなし。** 1 バッチ約 6.5 分。合計 247 件。 |
| 12/24 18:41 – 19:49 | 同じ | **4 バッチ・53 件、ブロックなし。** **合計 300 件。** |
| 12/24 20:06 – 20:16 | `-refetch-size`、商品間 10 秒 | サイズ表のない 30 件を 1 つのセッションで再訪問（通常の約 20 ページより多い）、ブロックなし。4 件取得。残り 26 件のページにはサイズガイドのボタンがない。 |

### わかったこと

- **制限はリクエストの速さではなく、商品ページの数に対してかかる。** 3 タブ・2 req/s では 21 件（2.2 分）、1 タブ・0.3 req/s では 20 件（6.2 分）、商品ごとに 90 秒待っても 18 件（31.7 分）でブロックされた。3.5 分待っても効果はなく、68.6 分で 18 件の後にブロックされた。**どれだけゆっくりアクセスしても、1 つのブラウザセッションで開ける商品ページは約 20 件。**（以前の「1 時間に 20 件」という推測は、この実行で否定された。）
- **ブロックは約 15 分続く**（初回は 10 分）。待機中のクローラーの再試行でブロックが延長されることはない。
- **15 件のバッチなら制限内に収まる。** 7 バッチ連続でブロックなし、45 分あたり約 14 件（クロール 12 分、休憩 30 分）。その後さらに 9 バッチがブロックなしで動き、そのうち 6 バッチは **休憩 15 分・商品間 10 秒** だけで動いた（22 分あたり約 15 件）。これでクロールを完了した。
- **ブロック後の同じセッションでは 1 件ずつしか取れない。** ブロック解除後にちょうど 1 件だけ許可され、またブロックされることが 3 回あった。ブロックから約 15 分後に新しいブラウザセッションを開始すると、再び約 20 件取得できた。
- **ブロックは IP アドレスに紐づいている。** 同じアドレスは 2 時間後もブロックされたままだったが、別のネットワークからは数秒で応答が戻った。
- **クローラーの対応：** ブロックされた商品は決して読み飛ばさない。すべてのタブが一斉に待機し（2・4・8・10・10 分）、トップページを再読み込みして同じ商品を再試行する。ブロックは API の 403 と、商品ページの代わりに表示される「Reference Error」ページの両方で検知する（初期版はこのページをサイズ表が空の商品として保存していた）。5 回続けて待機したら停止して保存し、後で `-resume` で続ける。全件のクロールは**短いバッチ**（`scripts/crawl_batches.sh`）で行う。1 回の実行でブロックのきっかけになる約 20 件より少ない 15 件を集めて終了し、休憩（最初は 30 分、安全とわかってからは 15 分）の後に次の実行を始める。それでもブロックされたバッチは、解除ごとに 1 件ずつ待つのではなく、すぐに終了する。実行ごとに新しいブラウザセッションを使うが、クローラーの IP アドレス・ブラウザ・ユーザーエージェントを隠したり変えたりはしない。
- **やらないこと：** プロキシのローテーション、フィンガープリントの偽装、偽のマウス操作はしない。それはサイトの保護を尊重するのではなく、回避することになるため。

### 実サイトで見つかったその他の点

- `productfit` は実サイトでは文字列ではなくリスト（`["スリムフィット"]`）。初期版はこうした商品をすべてデコードできなかった。
- サイズガイドは `[role="dialog"]` ではなくネイティブの `<dialog>` で、各タブの表は最初から DOM にある。初期版はサイズ表を 1 つも読めていなかった。
- 特殊機能は `attribute_list.technologies` にある（カタカナ、例：クライマクール。英語の ID は `technologies_ids`）。正しそうに見えた `product_highlights` は実際のレスポンスには存在しない。
- 商品名の上にあるグレーのカテゴリーラベル（`メンズ パフォーマンス`）は、一覧 API の `subTitle` からしか取得できない。

これらにはすべて、`internal/adidas/testdata/` の実際のレスポンスを使ったテストがあります。

## 課題と解決策

| # | 課題 | 解決方法 |
|---|---|---|
| 1 | 課題文は旧サイト `shop.adidas.jp` を前提にしていたが、現在は `www.adidas.jp` にリダイレクトされ、ページは JavaScript で描画されるため HTML にはほとんどデータがない。 | サイトの通信を調べ、サイト自身が使っている JSON API（商品一覧・詳細・在庫・評価・レビュー）を特定した。HTML を解析する代わりにこれらの API からデータを取得している。 |
| 2 | ボット対策（Akamai）により、`curl`、ヘッドレス Chrome、偽装したユーザーエージェントはすべて 403「Access Denied」になる。 | chromedp で表示ありの Chrome を操作し、Chrome 本来のユーザーエージェントを使用。トップページを開き、サイトのスクリプトが Cookie を設定するまで 5 秒待ってから、ページ内の `fetch()` で API を呼び出す（サイト自身のコードと同じ方法）。 |
| 3 | それでも 1 つのブラウザセッションで商品ページを約 20 件開くとブロックされ、約 15 分続く。ブロックは IP アドレス単位。速度を落としても効果はなく、制限は速度ではなくページ数だった。 | 複数回の実行で制限を計測し（「クロールの実行記録」参照）、**15 件ずつのバッチ**に分けてクロールする方式にした。バッチごとに新しいブラウザセッションを使い、間に休憩を入れる（`scripts/crawl_batches.sh`）。最初は休憩 30 分・商品間 30 秒で安定を確認し、その後休憩 15 分・商品間 10 秒でも問題なく動いたため、所要時間をほぼ半分にできた。プロキシやフィンガープリント偽装は使わず、通常の訪問者として振る舞う。 |
| 4 | 初期版はブロックされた商品を読み飛ばし（300 件中 247 件を失った）、ブロックページ（「Reference Error」）を商品として保存していた。 | API の 403 とブロックページの両方でブロックを検知するようにした。検知するとすべてのタブが一斉に待機し（2・4・8・10・10 分）、**同じ商品**を再試行するため、商品が抜け落ちることはない。バッチモードではブロック時にその回を終了し、次のバッチで続きを取得する。 |
| 5 | サイズ表には API がない。「サイズガイド」ボタンで開く `<dialog>` の中にあり、タブ（Tops / Bottoms）に分かれている。 | ボタンをクリックし、ダイアログ内のすべての `<table>` を読み取り、各表の `<caption>` を表名として使う。縦持ち形式（`SizeChart`）と、ページと同じ横持ち形式（`SizeChartWide`）の両方で保存。 |
| 6 | サイズガイドの描画が間に合わず、サイズ表が空の商品があった。 | 該当商品には警告を記録し、クロール後に `-refetch-size` でその商品だけを再取得する。本当にサイズガイドがない商品は警告が残る。最終結果：300 件中 274 件にサイズ表があり、残り 26 件のページにはサイズガイドのボタン自体がない。 |
| 7 | API の癖：`bazaarVoiceLocale` がないと評価がすべて 0、`includeLocales` がないとレビュー取得が失敗、`productfit` はリストの場合と文字列の場合がある、特殊機能は想定したフィールドではなく `technologies` に入っている。 | 実サイトで 1 つずつ確認して修正し、実際のレスポンスを使ったテストを追加した（`internal/adidas/testdata/`）。 |
| 8 | メンズウェアの一覧に帽子・バッグ・ペット用品も含まれる。 | `category == "clothing"` の商品だけを残す。 |
| 9 | 旧サイトにあったサイズ感スライダーとキーワードタグのリンクが新サイトにはない。 | サイズ感はレビューの平均フィット評価から算出し、キーワードタグはページのキーワードと商品属性から作成した。詳細は「判断と制限事項」に記載。 |
| 10 | 全件のクロールには数時間かかり、ネットワーク切断・PC のスリープ・Ctrl+C で作業が失われる恐れがある。 | 10 件ごとと Ctrl+C 時にファイルを保存し、`-resume` で保存済みの JSON から再開できる。バッチスクリプトは `systemd-inhibit` の下で実行し、PC がスリープしないようにした。 |
| 11 | 一覧にある商品 1 件（GT8802）は詳細 API が 404 を返す（販売終了と思われる）。 | 404 は再試行せず、ログに記録して読み飛ばす。 |

## 設計

```
cmd/crawler/        フラグ、Ctrl+C の処理、-resume、チェックポイント、ファイルの保存
internal/crawler/   処理本体：商品一覧の取得、その後ワーカープール。cooldown.go がブロック時に全タブを待機させる
internal/browser/   chromedp：Chrome 1 つ、ワーカーごとに 1 タブ、ページ内の fetch()、サイズガイドの読み取り
internal/adidas/    URL、API レスポンスの構造体、モデルへの変換（純粋関数、ユニットテスト済み）
internal/model/     エクスポーターが使う整理済みの Product 型
internal/export/    Excel の書き出し（excelize）
scripts/            crawl_batches.sh：休憩を挟んだバッチでの全件クロール
```

**なぜ `net/http` ではなく実際のブラウザ（chromedp）なのか？**
1. サイズ表は「サイズガイド」をクリックした後のページの DOM にしか存在しない。
2. サイトにはボット対策があり、普通の HTTP（ブラウザのユーザーエージェントを付けた `curl` でも）は 403 になる。実際のページの中から `fetch()` で API を呼び出せば、サイト自身の JavaScript と同じ Cookie とヘッダーが送られるため、通常の訪問者と同じように振る舞える。

**サイトへの配慮と信頼性**
- すべてのタブで共有する `rate.Limiter` を 1 つ使用（`-rps`、デフォルト 1 req/s）。
- 同時実行数を制限：`-workers` タブ（デフォルト 2）。
- 商品ごとの待機（`-product-delay`）を任意で設定可能。サイトはリクエストの速さだけでなく商品ページの数も制限しているため。
- ブロックは読み飛ばさず待って対応する。また `-checkpoint` 件ごとに両方のファイルを保存するため、長いクロールが途中で止まっても失うものは少ない。
- ネットワークエラー、429、5xx は指数バックオフとジッターで再試行。404 は再試行しない。
- リクエストごとのタイムアウト。必須なのは商品詳細だけ。在庫・評価・レビュー・サイズ表の取得に失敗しても商品は残し、問題は `warnings` 列に記録する。
- 2 ページ目以降の一覧の取得に失敗しても、取得済みの商品でクロールを続ける。
- Ctrl+C で途中までのファイルを保存する。途中で中断された商品は、不完全なまま保存せずに除外する。
- フラグは起動時に検証する（`-workers 0`、`-rps 0` などは拒否）。

**テストのしやすさ**：データを解析する処理はすべて `internal/adidas` にあり、単純な構造体を受け取るため、`internal/adidas/testdata/` に保存した API レスポンスでテストしている。Excel の書き出しは、ファイルを書いて読み戻すことでテストしている。

## スプレッドシートの構成

すべてのシートは `product_id` で結合できます。商品ごとに複数行になるデータ（サイズ表、レビュー、画像）は縦持ち形式にしているため、フィルターやピボットが簡単です。

| シート | 1 行の単位 | 列 |
|---|---|---|
| Products | 商品 | URL、パンくずリスト、カテゴリー（例：メンズ パフォーマンス）、区分（ウェア・服）、商品名、価格、在庫のあるサイズ、サイズ感、説明のタイトル・本文・箇条書き、特殊機能、お手入れ方法、キーワードタグ（カンマ区切り）、評価の概要、警告 |
| SizeChart | サイズ表のセル | product_id、表、測定項目、サイズ、値（縦持ち形式、フィルター・ピボット用） |
| SizeChartWide | 測定項目 | product_id、表、測定項目、その後にサイズごとに 1 列、小さい順（ページと同じ並び：J/ サイズ、その後に海外サイズ） |
| Ratings | 商品 | 評価、レビュー数、おすすめ率、フィット、丈、快適さ、品質、★5〜★1 の件数 |
| Reviews | レビュー | product_id、日付、評価、タイトル、本文、レビュアー ID、おすすめ、参考になった数、言語 |
| Coordinates | コーディネート商品 | product_id、コーディネート商品の ID、商品名、価格、画像 URL、ページ URL |
| Images | 画像または動画 | product_id、順番、種類、URL |
| About | — | 各シートと算出した列の意味 |

## 判断と制限事項

- **サイズ感**：新しいサイトにはサイズ感のスライダーがない。レビューの平均「フィット」評価（1 = きつすぎる、5 = ゆるすぎる）から算出し、2.6 未満は 小さめ、3.4 を超えると 大きめ、それ以外は ちょうどいい とする。元の数値も保存している。
- **キーワードタグ**：旧ページには下部にタグのリンクがあったが、新ページにはない。ページのキーワードと商品の属性（ブランド、カテゴリー、色、スポーツ、商品タイプ、機能、テクノロジー、通気性・速乾などの特徴）からタグを作り、カンマでつなげている。
- **カテゴリー**：商品名の上にあるグレーのラベル。一覧 API が `subTitle` として返す（例：メンズ パフォーマンス）。ない場合は同じ方法（性別 + ブランドライン）で作る。商品グループ（ウェア・服）は `division` に入れている。
- **特殊機能**：商品の `technologies` 属性（例：`CLIMACOOL (クライマクール)`、`AEROREADY (エアロレディ)`）と、テクノロジー名を含む箇条書き（UPF、テックフィット、リサイクル素材など）。新サイトにはテクノロジーごとの説明文がないため、それに触れている最も長い箇条書きか説明文を説明として使う。ライフスタイル商品（Originals）には通常ない。
- **レビュー**：商品ごとに新しい順に最大 10 件（`-reviews`）。レビュー API は 1 回のリクエストで 10 件までしか返さない。課題文では件数の指定がないため 10 件とした。Ratings シートのレビュー件数はすべての言語のレビューを数えたものだが、Reviews シートには日本語と英語のレビューだけを保存している（`-review-locales`、サイトのページと同じ表示）。そのため、件数より少ない商品もある（例：IB6955 は 30 件中 2 件。19 件の商品は日本語・英語のレビューが 1 件もない）。
- **セール価格**：割引中の商品は詳細 API の `pricing_information.sale_price` に値が入り、`sale_price_jpy` 列に出力される（2026 年 12 月 24 日に割引中の JD1160 で確認。テストあり）。クロールした 300 件の時点では割引中の商品がなかったため、この列は空になっている。
- **サイズ表がない場合**：サイズガイドのボタンがないページには `size chart: no size guide button on the page` という警告を付ける。本当にサイズガイドがない商品もあるが、ページの描画が終わっていなかった場合や、一部ブロックされていた場合にも起こる。`-refetch-size` でクロール後にその商品だけを再訪問する。
- サイズガイドはページから読み取っているため、adidas がそのパネルの HTML を変えた場合は `internal/browser/browser.go`（`sizeGuideJS`）だけを修正すればよい。

</details>

<details>
<summary><h2>🇬🇧 English</h2></summary>

Technical test for Venturas Ltd / Lazuli Inc.
It collects 200-300 men's clothing products from adidas Japan and writes them to one Excel file with several sheets (plus a JSON copy of the same data).

## Quick start

Requirements: **Go 1.24+** and **Google Chrome** (or Chromium) installed on the machine.

```bash
go mod download
go test ./...                      # unit tests, no network needed

# real crawl: short batches with breaks, the site blocks a session after ~20 product pages
BREAK=15m DELAY=10s systemd-inhibit --what=idle:sleep:handle-lid-switch --why=crawl scripts/crawl_batches.sh

# afterwards: visit again the products whose size chart is empty
go run ./cmd/crawler -refetch-size -workers 1 -rps 0.3 -product-delay 10s
```

The output is `output/adidas_men.xlsx` (and `output/adidas_men.json`). With the pacing above a full crawl of 300 products takes about 7 hours; see [Bot protection](#bot-protection-what-happened-during-the-real-crawl) for why.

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
| `-reviews` | 10 | newest reviews kept per product, at most 10: the reviews API returns no more per request (0 = none) |
| `-count` | false | print the number of products in the `-json` file and exit (used by `scripts/crawl_batches.sh`) |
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

The task was written for the old `shop.adidas.jp`. The new site is behind Akamai bot protection, and most of the work of the real crawl was learning its limits. Everything below was measured from 22 to 24 December 2026 (times are local, UTC+6).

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
- **What the crawler does about it:** it never skips a blocked product. All tabs pause together (2, 4, 8, 10, 10 minutes), reload the home page and retry the same product. It recognises a block both as a 403 from an API and as the "Reference Error" page in place of a product page (the first version saved those as products with an empty size table). After five pauses in a row it stops, saves, and `-resume` continues later. For a full crawl it runs in **short batches** (`scripts/crawl_batches.sh`): each run collects 15 products, under the ~20 that trigger the block, and stops; the next run starts after a break (30 minutes at first, 15 minutes once that proved safe). A batch that is blocked anyway stops at once instead of waiting for one product per unblock. Each run is a new browser session; nothing about the crawler (IP address, browser, user agent) is hidden or changed between runs.
- **What it does not do:** no proxy rotation, no fingerprint spoofing, no fake mouse movement. Those would be getting around the site's protection rather than respecting it.

### Other things found on the live site

- `productfit` is a list on the live site (`["スリムフィット"]`), not a string; the first version failed to decode every such product.
- The size guide is a native `<dialog>`, not `[role="dialog"]`, and every tab's table is already in the DOM; the first version read no size table at all.
- Special functions are in `attribute_list.technologies` (in katakana, e.g. クライマクール, with English IDs in `technologies_ids`); `product_highlights`, which looked like the right field, does not exist in real responses.
- The grey category label above the product name (`メンズ パフォーマンス`) only comes from the list API's `subTitle`.

Each of these has a test built from a real response in `internal/adidas/testdata/`.

## Problems and solutions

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

## Design

```
cmd/crawler/        flags, Ctrl+C handling, -resume, checkpoints, saving the files
internal/crawler/   the job: product list, then a worker pool; cooldown.go pauses every tab on a block
internal/browser/   chromedp: one Chrome, one tab per worker, fetch() inside the page, size guide reader
internal/adidas/    URLs, API response structs, conversion to the model (pure functions, unit tested)
internal/model/     the clean Product type that the exporters use
internal/export/    Excel writer (excelize)
scripts/            crawl_batches.sh: full crawl in batches with breaks
```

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

## Decisions and limitations

- **Sense of size**: the new site has no size slider. It is taken from the reviewers' average "Fit" rating (1 = too tight, 5 = too loose): below 2.6 is 小さめ, above 3.4 is 大きめ, otherwise ちょうどいい. The raw number is kept too.
- **Keyword tags**: the old page had tag links at the bottom; the new page does not. Tags are built from the page keywords plus the product attributes (brand, category, colour, sport, product type, functions, technologies, features such as 通気性 / 速乾) and joined with commas.
- **Category**: the grey label above the product name. The list API sends it as `subTitle` (e.g. メンズ パフォーマンス); without it, it is built the same way (gender + brand line). The product group (ウェア・服) is in `division`.
- **Special functions**: the product's `technologies` attribute (e.g. `CLIMACOOL (クライマクール)`, `AEROREADY (エアロレディ)`), then bullet points that name a technology (UPF, テックフィット, recycled material, etc.). The new site has no separate text per technology, so the description is the longest bullet point or description sentence that mentions it. Lifestyle products (Originals) usually have none.
- **Reviews**: the newest 10 reviews per product (`-reviews`). The reviews API returns at most 10 per request, and the task names no number, so 10 are kept. The review count in the Ratings sheet counts reviews in every language, but the Reviews sheet keeps only Japanese and English reviews (`-review-locales`, the same as the product page shows). So some products have fewer than the count says: IB6955 has 2 of its 30, and 19 products have no Japanese or English review at all.
- **Sale price**: a discounted product has `pricing_information.sale_price` in the detail API, which goes to the `sale_price_jpy` column (checked on 24 December 2026 with JD1160, which was 20% off; there is a test for it). None of the 300 crawled products was on sale at the time, so that column is empty.
- **Missing size charts**: a page without a サイズガイド button gets the warning `size chart: no size guide button on the page`. Some products really have none, but it also happens when the page was not fully rendered or was half blocked. `-refetch-size` visits only those products again after the crawl.
- The size guide is read from the page, so if adidas changes that panel's HTML, only `internal/browser/browser.go` (`sizeGuideJS`) needs updating.

</details>
