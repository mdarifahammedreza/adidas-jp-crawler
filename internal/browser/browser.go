// Package browser drives a real Chrome with chromedp.
//
// Why a browser and not plain net/http? adidas.jp is protected by bot
// detection, and the size table only exists in the product page after the
// "サイズガイド" button is clicked (there is no JSON API for it). So we open
// the product page in Chrome, and call the JSON APIs from inside that page
// with fetch(), exactly like the site's own JavaScript does.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"golang.org/x/time/rate"

	"adidas-crawler/internal/adidas"
)

// ErrNotFound means the API answered 404, so retrying will not help.
var ErrNotFound = errors.New("not found")

// ErrForbidden means the site's bot protection answered 403. Retrying right
// away does not help; the page's own scripts need time to set a valid cookie.
var ErrForbidden = errors.New("forbidden by bot protection")

// ErrNoSizeGuide means the page has no サイズガイド button. Some products
// really have none, but it also happens when the page was not fully rendered,
// so it is reported (as a warning) instead of silently giving an empty table.
var ErrNoSizeGuide = errors.New("no size guide button on the page")

type Options struct {
	Headless   bool
	MaxRetries int           // extra attempts after the first one
	Limiter    *rate.Limiter // shared by all tabs, keeps us polite
}

// Browser is one Chrome process. Each worker gets its own Tab.
type Browser struct {
	ctx    context.Context
	cancel func()
	opts   Options
}

// New starts Chrome. It keeps Chrome's own user agent on purpose: a hardcoded
// one (e.g. Windows / an older version) does not match the client hints Chrome
// sends, and adidas.jp answers 403 to that even in a visible window.
// Headless Chrome is blocked by the site no matter the user agent (tested
// December 2026), which is why the crawler runs with a window by default.
func New(parent context.Context, o Options) (*Browser, error) {
	flags := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", o.Headless),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		// chromedp turns this on by default; it sets navigator.webdriver = true,
		// which bot protection looks for.
		chromedp.Flag("enable-automation", false),
		chromedp.Flag("lang", "ja-JP"),
		chromedp.WindowSize(1440, 900),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parent, flags...)
	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	if err := chromedp.Run(ctx); err != nil { // starts Chrome
		cancelCtx()
		cancelAlloc()
		return nil, fmt.Errorf("start chrome (is Google Chrome installed?): %w", err)
	}
	return &Browser{ctx: ctx, cancel: func() { cancelCtx(); cancelAlloc() }, opts: o}, nil
}

func (b *Browser) Close() { b.cancel() }

// Tab is one browser tab. A tab is not safe for use by two goroutines at once.
type Tab struct {
	ctx    context.Context
	cancel func()
	opts   Options
}

func (b *Browser) NewTab() (*Tab, error) {
	ctx, cancel := chromedp.NewContext(b.ctx)
	if err := chromedp.Run(ctx); err != nil {
		cancel()
		return nil, err
	}
	return &Tab{ctx: ctx, cancel: cancel, opts: b.opts}, nil
}

func (t *Tab) Close() { t.cancel() }

// blockPageJS tells whether the page is the site's bot-protection page instead
// of the real one. Seen on the live site: a page titled "adidas" with
// "Reference Error: ..." and "UNFORTUNATELY WE ARE UNABLE TO GIVE YOU ACCESS",
// or (for headless Chrome) a page titled "Access Denied".
const blockPageJS = `(() => {
	const t = (document.body && document.body.innerText) || '';
	return document.title === 'Access Denied' ||
		(t.includes('Reference Error') && /unable to give you access/i.test(t));
})()`

// Open loads a page and returns the final URL after redirects. It returns
// ErrForbidden when the site shows its bot-protection page instead.
func (t *Tab) Open(ctx context.Context, url string) (string, error) {
	if err := t.opts.Limiter.Wait(ctx); err != nil {
		return "", err
	}
	ctx, cancel := t.runCtx(ctx, 45*time.Second)
	defer cancel()
	var final string
	var blocked bool
	err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.WaitReady("body"),
		chromedp.Location(&final),
		chromedp.Evaluate(blockPageJS, &blocked),
	)
	if err == nil && blocked {
		return final, fmt.Errorf("%s: block page: %w", url, ErrForbidden)
	}
	return final, err
}

type fetchResult struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

// GetJSON calls an API from inside the current page and decodes the JSON into v.
// It retries on network errors, 429 and 5xx with exponential backoff.
func (t *Tab) GetJSON(ctx context.Context, url string, v any) error {
	var lastErr error
	for attempt := 0; attempt <= t.opts.MaxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<attempt)*time.Second + time.Duration(rand.Intn(500))*time.Millisecond
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if err := t.opts.Limiter.Wait(ctx); err != nil {
			return err
		}
		res, err := t.fetch(ctx, url)
		switch {
		case err != nil:
			lastErr = err
		case res.Status == 404:
			return fmt.Errorf("%s: %w", url, ErrNotFound)
		case res.Status == 403:
			return fmt.Errorf("%s: http 403: %w", url, ErrForbidden)
		case res.Status == 429 || res.Status >= 500:
			lastErr = fmt.Errorf("%s: http %d", url, res.Status)
		case res.Status != 200:
			return fmt.Errorf("%s: http %d", url, res.Status)
		default:
			if err := json.Unmarshal([]byte(res.Body), v); err != nil {
				return fmt.Errorf("%s: decode: %w", url, err)
			}
			return nil
		}
	}
	return fmt.Errorf("after %d attempts: %w", t.opts.MaxRetries+1, lastErr)
}

func (t *Tab) fetch(ctx context.Context, url string) (fetchResult, error) {
	ctx, cancel := t.runCtx(ctx, 30*time.Second)
	defer cancel()
	quoted, _ := json.Marshal(url) // safe JavaScript string literal
	js := fmt.Sprintf(`(async () => {
		const r = await fetch(%s, {credentials: "include", headers: {"accept": "application/json"}});
		return {status: r.status, body: await r.text()};
	})()`, quoted)
	var res fetchResult
	err := chromedp.Run(ctx, chromedp.Evaluate(js, &res, awaitPromise))
	return res, err
}

// sizeGuideJS clicks the サイズガイド button, waits for the panel and reads every
// <table> in it.
//
// What the panel looks like (checked on the live site, December 2026): a native
// <dialog> with one <section> per heading, e.g. "実寸サイズ" (measured product
// sizes) and "メンズ参考サイズ" (reference body sizes). The second one has tabs
// (Tops / Bottoms), but every tab's table is already in the DOM, just hidden,
// and each <table> has its own <caption>. So no tab is clicked: each table is
// named "<section heading> / <caption>", or just one of them when they match.
//
// The button is rendered by the page's JavaScript, so it is waited for too.
const sizeGuideJS = `(async () => {
	const sleep = ms => new Promise(r => setTimeout(r, ms));
	const text = el => ((el && el.textContent) || '').trim();
	let btn;
	for (let i = 0; i < 20 && !btn; i++) {
		btn = Array.from(document.querySelectorAll('button')).find(b => text(b) === 'サイズガイド');
		if (!btn) await sleep(500);
	}
	if (!btn) return {status: 'no-button', tables: []};
	btn.click();
	const panel = () => Array.from(document.querySelectorAll('dialog, [role="dialog"]'))
		.find(d => text(d).includes('サイズガイド') && d.querySelector('table'));
	let d;
	for (let i = 0; i < 20 && !d; i++) { await sleep(500); d = panel(); }
	if (!d) return {status: 'no-panel', tables: []};
	const cells = tr => Array.from(tr.querySelectorAll('th,td')).map(text);
	const tables = Array.from(d.querySelectorAll('table')).map(t => {
		const sec = t.closest('section');
		const heading = text(sec && sec.querySelector('h1,h2,h3,h4'));
		const cap = text(t.querySelector('caption')) || (t.getAttribute('aria-label') || '').trim();
		const name = heading && cap && heading !== cap ? heading + ' / ' + cap : (cap || heading);
		const trs = Array.from(t.querySelectorAll('tr'));
		return {caption: name, header: trs.length ? cells(trs[0]) : [], rows: trs.slice(1).map(cells)};
	}).filter(t => t.header.length > 1 && t.rows.length > 0);
	return {status: tables.length ? 'ok' : 'empty', tables};
})()`

// SizeTables reads the size guide of the page that is open in this tab.
// A page without a size guide button gives ErrNoSizeGuide, and a button that
// opens no readable table gives another error; both end up in the warnings.
func (t *Tab) SizeTables(ctx context.Context) ([]adidas.SizeTable, error) {
	ctx, cancel := t.runCtx(ctx, 40*time.Second)
	defer cancel()
	var res struct {
		Status string             `json:"status"`
		Tables []adidas.SizeTable `json:"tables"`
	}
	if err := chromedp.Run(ctx, chromedp.Evaluate(sizeGuideJS, &res, awaitPromise)); err != nil {
		return nil, err
	}
	switch res.Status {
	case "ok":
		return res.Tables, nil
	case "no-button":
		return nil, ErrNoSizeGuide
	default:
		return nil, fmt.Errorf("size guide: %s", res.Status)
	}
}

// runCtx gives one browser action a timeout while staying attached to this tab.
// If the caller cancels ctx (Ctrl+C), the action stops too.
func (t *Tab) runCtx(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	c, cancel := context.WithTimeout(t.ctx, d)
	stop := context.AfterFunc(ctx, cancel)
	return c, func() { stop(); cancel() }
}

func awaitPromise(p *runtime.EvaluateParams) *runtime.EvaluateParams {
	return p.WithAwaitPromise(true)
}
