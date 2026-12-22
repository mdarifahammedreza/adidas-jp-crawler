package crawler

import (
	"sync"
	"time"
)

// cooldown makes every worker pause together when the site's bot protection
// blocks us. Skipping blocked products is the wrong answer: on the live site
// a block lasts several minutes, so every product in that time would be lost
// (one run lost 247 of 300 that way). Instead all workers stop, wait, and
// retry the same product.
//
// The pause doubles each time the site is still blocking right after a pause
// (2, 4, 8 ... minutes, at most max). After maxStrikes pauses in a row without
// a success, the crawl gives up and saves what it has.
type cooldown struct {
	base, max  time.Duration
	maxStrikes int

	mu      sync.Mutex
	until   time.Time
	strikes int
}

func newCooldown(base, max time.Duration, maxStrikes int) *cooldown {
	return &cooldown{base: base, max: max, maxStrikes: maxStrikes}
}

// blocked is called when a request was blocked. It starts a pause unless one
// is already running (the workers usually get blocked at the same moment, and
// that counts once). It returns how long to wait, or false when the crawl
// should give up.
func (c *cooldown) blocked(now time.Time) (time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Before(c.until) {
		return c.until.Sub(now), true
	}
	if c.strikes >= c.maxStrikes {
		return 0, false
	}
	d := c.base << c.strikes
	if d > c.max || d <= 0 {
		d = c.max
	}
	c.strikes++
	c.until = now.Add(d)
	return d, true
}

// wait returns how long a worker must still wait before its next product.
func (c *cooldown) wait(now time.Time) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Before(c.until) {
		return c.until.Sub(now)
	}
	return 0
}

// ok is called after a product succeeded: the block is over.
func (c *cooldown) ok() {
	c.mu.Lock()
	c.strikes = 0
	c.mu.Unlock()
}
