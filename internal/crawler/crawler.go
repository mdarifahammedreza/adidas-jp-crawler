// Package crawler runs the whole job: read the product list, then visit each
// product with a small pool of workers (one browser tab per worker).
package crawler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"adidas-crawler/internal/adidas"
	"adidas-crawler/internal/browser"
	"adidas-crawler/internal/model"
)

type Config struct {
	Query         string // list API query, e.g. メンズ-ウェア・服
	Limit         int    // how many products to collect (task: 200-300)
	Workers       int    // parallel tabs
	ReviewLimit   int    // reviews per product (0 = skip reviews)
	ReviewLocales string // e.g. "ja*,en*" (the product page shows these)
	SkipSizeChart bool
	Skip          map[string]bool // product IDs we already have (-resume)

	// ProductDelay is a pause after each product, per worker. The site allows
	// only about 20 product pages in a row before it blocks, whatever the
	// request rate, so a long crawl stays under that limit by pausing.
	ProductDelay time.Duration

	// Checkpoint, when set, is called with all products so far after every
	// CheckpointEvery products, so a long crawl that dies loses little.
	Checkpoint      func([]model.Product)
	CheckpointEvery int
}

type Crawler struct {
	cfg      Config
	browser  *browser.Browser
	log      *slog.Logger
	cooldown *cooldown
}

func New(cfg Config, b *browser.Browser, log *slog.Logger) *Crawler {
	return &Crawler{cfg: cfg, browser: b, log: log,
		// 2, 4, 8, 10, 10 minutes: a block on the live site lasted about 10 minutes.
		cooldown: newCooldown(2*time.Minute, 10*time.Minute, 5)}
}

// ErrBlocked means the site kept blocking us after every pause. What was
// collected is still returned, and -resume continues from there later.
var ErrBlocked = errors.New("the site kept blocking the crawler; wait a while, then run again with -resume")

// Run returns the products it managed to collect. On Ctrl+C, or when the site
// keeps blocking us, it stops early and still returns what it has, so the
// caller can save a partial file.
func (c *Crawler) Run(parent context.Context) ([]model.Product, error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	items, err := c.listProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	c.log.Info("product list ready", "count", len(items))

	// Open every tab before starting a worker, so a failure here leaves no
	// goroutine waiting on a jobs channel that is never closed.
	var tabs []*browser.Tab
	for w := 0; w < c.cfg.Workers; w++ {
		tab, err := c.browser.NewTab()
		if err != nil {
			for _, t := range tabs {
				t.Close()
			}
			return nil, fmt.Errorf("open tab: %w", err)
		}
		tabs = append(tabs, tab)
	}

	jobs := make(chan adidas.ListItem)
	results := make(chan model.Product)
	var wg sync.WaitGroup

	for i, tab := range tabs {
		wg.Add(1)
		go func(id int, tab *browser.Tab) {
			defer wg.Done()
			defer tab.Close()
			first := true
			for it := range jobs {
				if !first && c.cfg.ProductDelay > 0 {
					if sleep(ctx, c.cfg.ProductDelay) != nil {
						return
					}
				}
				first = false
				p, err := c.crawlWithCooldown(ctx, tab, id, it)
				if errors.Is(err, ErrBlocked) {
					cancel(ErrBlocked)
					return
				}
				if err != nil {
					if ctx.Err() == nil { // on Ctrl+C every skip is expected, no need to log it
						c.log.Warn("product skipped", "worker", id, "id", it.ProductID, "err", err)
					}
					continue
				}
				results <- p
			}
		}(i+1, tab)
	}

	go func() {
		defer close(jobs)
		for _, it := range items {
			select {
			case jobs <- it:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wg.Wait(); close(results) }()

	var out []model.Product
	for p := range results {
		out = append(out, p)
		c.log.Info("product done", "n", len(out), "of", len(items), "id", p.ID,
			"sizeChartCells", len(p.SizeChart), "reviews", len(p.Reviews), "warnings", len(p.Warnings))
		if c.cfg.Checkpoint != nil && c.cfg.CheckpointEvery > 0 && len(out)%c.cfg.CheckpointEvery == 0 {
			c.cfg.Checkpoint(out)
		}
	}
	if ctx.Err() != nil {
		return out, context.Cause(ctx)
	}
	return out, nil
}

// crawlWithCooldown crawls one product. When the site blocks us, every worker
// pauses (see cooldown), this tab reloads the home page so the site's script
// can renew its cookie, and the same product is tried again.
func (c *Crawler) crawlWithCooldown(ctx context.Context, tab *browser.Tab, worker int, it adidas.ListItem) (model.Product, error) {
	rewarm := false
	for {
		if d := c.cooldown.wait(time.Now()); d > 0 {
			if err := sleep(ctx, d); err != nil {
				return model.Product{}, err
			}
			rewarm = true
		}
		if rewarm {
			if _, err := tab.Open(ctx, adidas.BaseURL+"/"); err == nil {
				if err := sleep(ctx, 5*time.Second); err != nil {
					return model.Product{}, err
				}
			} else if ctx.Err() != nil {
				return model.Product{}, ctx.Err()
			}
			rewarm = false
		}

		p, err := c.crawlProduct(ctx, tab, it)
		if !errors.Is(err, browser.ErrForbidden) {
			if err == nil {
				c.cooldown.ok()
			}
			return p, err
		}
		d, ok := c.cooldown.blocked(time.Now())
		if !ok {
			return model.Product{}, ErrBlocked
		}
		c.log.Warn("blocked by bot protection, all workers pause", "worker", worker, "id", it.ProductID,
			"resume_in", d.Round(time.Second))
	}
}

// listProducts pages through the list API until it has Limit clothing items.
// If a later page fails (after retries), it keeps the items it already has.
func (c *Crawler) listProducts(ctx context.Context) ([]adidas.ListItem, error) {
	tab, err := c.browser.NewTab()
	if err != nil {
		return nil, err
	}
	defer tab.Close()

	first, err := c.warmUp(ctx, tab)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	for id := range c.cfg.Skip {
		seen[id] = true // already collected in an earlier run
	}
	var items []adidas.ListItem
	for start := 0; len(items) < c.cfg.Limit; {
		page := first
		if start > 0 {
			page = adidas.ListResponse{}
			if err := tab.GetJSON(ctx, adidas.ListURL(c.cfg.Query, start), &page); err != nil {
				if ctx.Err() != nil {
					return nil, err
				}
				c.log.Warn("list page failed, continuing with the items found so far", "start", start, "kept", len(items), "err", err)
				break
			}
		}
		list := page.Raw.ItemList
		if len(list.Items) == 0 {
			break // end of the category
		}
		items = append(items, adidas.FilterClothing(list.Items, seen)...)
		start += len(list.Items)
		c.log.Info("list page", "start", list.StartIndex, "total", list.Count, "kept", len(items))
		if start >= list.Count {
			break
		}
	}
	if len(items) > c.cfg.Limit {
		items = items[:c.cfg.Limit]
	}
	return items, nil
}

// warmUp opens the shop's home page so fetch() runs on the right site, waits
// for the page's own scripts, and returns the first list page.
//
// The site's bot protection (Akamai) answers 403 until its script on the page
// has set a valid session cookie. That usually takes a few seconds but not
// always, and after a block it can take minutes, so on a 403 it waits longer
// each time and reloads the page.
func (c *Crawler) warmUp(ctx context.Context, tab *browser.Tab) (adidas.ListResponse, error) {
	// Pause before the 2nd, 3rd and 4th try.
	pauses := []time.Duration{15 * time.Second, time.Minute, 3 * time.Minute}
	var err error
	for attempt := 0; ; attempt++ {
		_, err = tab.Open(ctx, adidas.BaseURL+"/")
		if err == nil {
			if err = sleep(ctx, 5*time.Second); err != nil {
				return adidas.ListResponse{}, err
			}
			var first adidas.ListResponse
			if err = tab.GetJSON(ctx, adidas.ListURL(c.cfg.Query, 0), &first); err == nil {
				return first, nil
			}
		}
		if !errors.Is(err, browser.ErrForbidden) {
			return adidas.ListResponse{}, err
		}
		if attempt == len(pauses) {
			return adidas.ListResponse{}, fmt.Errorf("blocked at the start (%w); wait a while and try again", err)
		}
		c.log.Warn("blocked by bot protection, waiting before reloading the home page",
			"attempt", attempt+1, "wait", pauses[attempt])
		if err := sleep(ctx, pauses[attempt]); err != nil {
			return adidas.ListResponse{}, err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// crawlProduct visits one product. Only the detail API is required; if the
// other parts fail we keep the product and note a warning.
func (c *Crawler) crawlProduct(ctx context.Context, tab *browser.Tab, it adidas.ListItem) (model.Product, error) {
	var parts adidas.Parts
	var warnings []string
	warn := func(what string, err error) {
		if err != nil && !errors.Is(err, browser.ErrNotFound) {
			warnings = append(warnings, fmt.Sprintf("%s: %v", what, err))
		}
	}

	pageURL, err := tab.Open(ctx, adidas.PageURL(it.Link, it.ProductID))
	if err != nil {
		return model.Product{}, fmt.Errorf("open page: %w", err)
	}
	parts.PageURL = pageURL
	parts.ListSubTitle = it.SubTitle

	if err := tab.GetJSON(ctx, adidas.ProductURL(it.ProductID), &parts.Product); err != nil {
		return model.Product{}, fmt.Errorf("product api: %w", err)
	}
	// From here on a blocked request means the whole product must be tried
	// again after the pause; it is not a missing part to note as a warning.
	blocked := func(err error) bool { return errors.Is(err, browser.ErrForbidden) }
	modelID := parts.Product.ModelNumber
	if modelID == "" {
		modelID = it.ModelID
	}

	var avail adidas.AvailabilityResponse
	if err := tab.GetJSON(ctx, adidas.AvailabilityURL(it.ProductID), &avail); err == nil {
		parts.Availability = &avail
	} else if blocked(err) {
		return model.Product{}, fmt.Errorf("availability: %w", err)
	} else {
		warn("availability", err)
	}

	var ratings adidas.RatingsResponse
	if err := tab.GetJSON(ctx, adidas.RatingsURL(modelID), &ratings); err == nil {
		parts.Ratings = &ratings
	} else if blocked(err) {
		return model.Product{}, fmt.Errorf("ratings: %w", err)
	} else {
		warn("ratings", err)
	}

	if c.cfg.ReviewLimit > 0 && parts.Ratings != nil && parts.Ratings.ReviewCount > 0 {
		var rv adidas.ReviewsResponse
		if err := tab.GetJSON(ctx, adidas.ReviewsURL(modelID, c.cfg.ReviewLocales, c.cfg.ReviewLimit, 0), &rv); err == nil {
			parts.Reviews = &rv
		} else if blocked(err) {
			return model.Product{}, fmt.Errorf("reviews: %w", err)
		} else {
			warn("reviews", err)
		}
	}

	if !c.cfg.SkipSizeChart {
		tables, err := tab.SizeTables(ctx)
		warn("size chart", err)
		parts.SizeTables = tables
	}

	// Ctrl+C during this product: some parts failed only because we stopped,
	// so the row would be incomplete. Leave it out instead of saving it.
	if len(warnings) > 0 && ctx.Err() != nil {
		return model.Product{}, fmt.Errorf("stopped before finishing: %w", ctx.Err())
	}

	p := adidas.BuildProduct(parts)
	p.CrawledAt = time.Now()
	p.Warnings = warnings
	return p, nil
}
