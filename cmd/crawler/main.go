// Command crawler collects men's wear products from adidas Japan and writes
// them to an Excel file (and a JSON file with the same data).
//
//	go run ./cmd/crawler -limit 250 -out output/adidas_men.xlsx
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"golang.org/x/time/rate"

	"adidas-crawler/internal/browser"
	"adidas-crawler/internal/crawler"
	"adidas-crawler/internal/export"
	"adidas-crawler/internal/model"
)

func main() {
	var (
		limit    = flag.Int("limit", 250, "number of products to collect (task asks for 200-300)")
		workers  = flag.Int("workers", 2, "parallel browser tabs (3 tabs at 2 req/s got the crawler blocked)")
		rps      = flag.Float64("rps", 1, "max requests per second for the whole crawler")
		resume   = flag.Bool("resume", false, "keep the products in the -json file and only crawl the missing ones")
		delay    = flag.Duration("product-delay", 0, "pause after each product per tab, e.g. 90s (the site blocks after ~20 products in a row)")
		every    = flag.Int("checkpoint", 10, "save the files after every N new products (0 = only at the end)")
		refetch  = flag.Bool("refetch-size", false, "only visit again the products in the -json file whose size chart is empty")
		batch    = flag.Int("batch", 0, "crawl at most N new products in this run, then save and stop (0 = up to -limit); stops at the first block")
		retries  = flag.Int("retries", 3, "retries for a failed API call")
		reviews  = flag.Int("reviews", 10, "newest reviews to keep per product, at most 10: the reviews API returns no more per request (0 = none)")
		locales  = flag.String("review-locales", "ja*,en*", "review languages, same as the product page shows")
		query    = flag.String("query", "メンズ-ウェア・服", "list API query (category)")
		noSize   = flag.Bool("no-size-chart", false, "skip the size guide (faster, for testing)")
		headless = flag.Bool("headless", false, "run Chrome without a window (adidas.jp currently blocks headless Chrome with 403)")
		out      = flag.String("out", "output/adidas_men.xlsx", "Excel output path")
		jsonOut  = flag.String("json", "output/adidas_men.json", "JSON output path (empty = skip)")
		count    = flag.Bool("count", false, "print the number of products in the -json file and exit (used by scripts/crawl_batches.sh)")
	)
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if *count {
		products, err := loadJSON(*jsonOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(len(products))
		return
	}

	if err := checkFlags(*limit, *workers, *rps, *retries, *reviews); err != nil {
		fmt.Fprintln(os.Stderr, "invalid flag:", err)
		flag.Usage()
		os.Exit(2)
	}
	if (*resume || *refetch) && *jsonOut == "" {
		fmt.Fprintln(os.Stderr, "invalid flag: -resume and -refetch-size need the -json file of the earlier run")
		os.Exit(2)
	}
	if *delay < 0 || *every < 0 || *batch < 0 {
		fmt.Fprintln(os.Stderr, "invalid flag: -product-delay, -checkpoint and -batch must not be negative")
		os.Exit(2)
	}
	if *refetch {
		if err := refetchSizes(log, *query, *rps, *retries, *headless, *delay, *out, *jsonOut); err != nil {
			log.Error("refetch failed", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(log, *limit, *workers, *rps, *retries, *reviews, *locales, *query, *noSize, *headless, *resume,
		*delay, *every, *batch, *out, *jsonOut); err != nil {
		log.Error("crawler failed", "err", err)
		os.Exit(1)
	}
}

func checkFlags(limit, workers int, rps float64, retries, reviews int) error {
	switch {
	case limit < 1:
		return errors.New("-limit must be at least 1")
	case workers < 1:
		return errors.New("-workers must be at least 1")
	case rps <= 0:
		return errors.New("-rps must be greater than 0")
	case retries < 0:
		return errors.New("-retries must not be negative")
	case reviews < 0:
		return errors.New("-reviews must not be negative")
	}
	return nil
}

func run(log *slog.Logger, limit, workers int, rps float64, retries, reviews int,
	locales, query string, noSize, headless, resume bool, delay time.Duration, every, batch int, out, jsonOut string) error {
	// Ctrl+C stops the crawl, and we still save what we collected.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// -resume: keep what an earlier run saved and only crawl the rest.
	var existing []model.Product
	skip := map[string]bool{}
	if resume {
		var err error
		if existing, err = loadJSON(jsonOut); err != nil {
			return fmt.Errorf("resume: %w", err)
		}
		for _, p := range existing {
			skip[p.ID] = true
		}
		log.Info("resuming", "already_have", len(existing), "target", limit)
		if len(existing) >= limit {
			return save(out, jsonOut, existing)
		}
	}

	b, err := browser.New(context.Background(), browser.Options{
		Headless:   headless,
		MaxRetries: retries,
		Limiter:    rate.NewLimiter(rate.Limit(rps), 1),
	})
	if err != nil {
		return err
	}
	defer b.Close()

	start := time.Now()
	want := limit - len(existing)
	if batch > 0 && batch < want {
		want = batch // batch mode: a short run that stops well before the site's limit
		log.Info("batch mode", "new_products", want, "total_after", len(existing)+want, "target", limit)
	}
	c := crawler.New(crawler.Config{
		Query:         query,
		Limit:         want,
		StopOnBlock:   batch > 0,
		Workers:       workers,
		ReviewLimit:   reviews,
		ReviewLocales: locales,
		SkipSizeChart: noSize,
		Skip:          skip,
		ProductDelay:  delay,
		// Save everything so far (earlier runs + this one) every few products,
		// so a crash or a closed laptop loses at most `every` products.
		CheckpointEvery: every,
		Checkpoint: func(crawled []model.Product) {
			all := append(append([]model.Product{}, existing...), crawled...)
			if err := save(out, jsonOut, all); err != nil {
				log.Warn("checkpoint save failed", "err", err)
				return
			}
			log.Info("checkpoint saved", "products", len(all))
		},
	}, b, log)

	crawled, crawlErr := c.Run(ctx)
	products := append(existing, crawled...)
	if len(products) == 0 {
		if crawlErr != nil {
			return crawlErr
		}
		return errors.New("no products collected")
	}
	if crawlErr != nil {
		log.Warn("crawl stopped early, saving partial result; run again with -resume to continue",
			"err", crawlErr, "products", len(products), "target", limit)
	}

	if err := save(out, jsonOut, products); err != nil {
		return err
	}
	log.Info("finished", "products", len(products), "new", len(crawled), "xlsx", out, "json", jsonOut,
		"took", time.Since(start).Round(time.Second))
	// The partial file is saved, but the run did not finish: exit with an error
	// so a script (or a person) does not take it for a complete crawl.
	return crawlErr
}

// refetchSizes visits again only the saved products without a size chart and
// saves both files with whatever it filled in. Run it after the crawl, not
// next to it: both write the same files.
func refetchSizes(log *slog.Logger, query string, rps float64, retries int, headless bool,
	delay time.Duration, out, jsonOut string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	products, err := loadJSON(jsonOut)
	if err != nil {
		return err
	}
	missing := 0
	for _, p := range products {
		if len(p.SizeChart) == 0 {
			missing++
		}
	}
	log.Info("refetching size charts", "products", len(products), "without_size_chart", missing)
	if missing == 0 {
		return nil
	}

	b, err := browser.New(context.Background(), browser.Options{
		Headless:   headless,
		MaxRetries: retries,
		Limiter:    rate.NewLimiter(rate.Limit(rps), 1),
	})
	if err != nil {
		return err
	}
	defer b.Close()

	c := crawler.New(crawler.Config{Query: query, Workers: 1, ProductDelay: delay}, b, log)
	filled, refetchErr := c.RefetchSizeCharts(ctx, products)
	// Save even after Ctrl+C or a block: what was filled in is kept.
	if err := save(out, jsonOut, products); err != nil {
		return err
	}
	log.Info("refetch done", "filled", filled, "still_missing", missing-filled)
	return refetchErr
}

func loadJSON(path string) ([]model.Product, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // nothing to resume: a normal first run
	}
	if err != nil {
		return nil, err
	}
	var ps []model.Product
	if err := json.Unmarshal(data, &ps); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return ps, nil
}

func save(xlsxPath, jsonPath string, products []model.Product) error {
	if err := os.MkdirAll(filepath.Dir(xlsxPath), 0o755); err != nil {
		return err
	}
	if err := export.WriteXLSX(xlsxPath, products); err != nil {
		return err
	}
	if jsonPath == "" {
		return nil
	}
	data, err := json.MarshalIndent(products, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(jsonPath, data, 0o644)
}
