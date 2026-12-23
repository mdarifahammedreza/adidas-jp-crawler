package crawler

import (
	"testing"
	"time"
)

func TestCooldown(t *testing.T) {
	c := newCooldown(2*time.Minute, 5*time.Minute, 3)
	now := time.Unix(0, 0)

	// First block: 2 minute pause.
	if d, ok := c.blocked(now); !ok || d != 2*time.Minute {
		t.Fatalf("first block: %v %v", d, ok)
	}
	// Another worker blocked during the pause: same pause, no new strike.
	if d, ok := c.blocked(now.Add(30 * time.Second)); !ok || d != 90*time.Second {
		t.Fatalf("second worker: %v %v", d, ok)
	}
	if w := c.wait(now.Add(time.Minute)); w != time.Minute {
		t.Errorf("wait: %v", w)
	}

	// Still blocked after the pause: 4 minutes, then capped at 5.
	now = now.Add(2 * time.Minute)
	if d, _ := c.blocked(now); d != 4*time.Minute {
		t.Errorf("second strike: %v", d)
	}
	now = now.Add(4 * time.Minute)
	if d, _ := c.blocked(now); d != 5*time.Minute {
		t.Errorf("third strike (capped): %v", d)
	}
	// Three strikes in a row: give up.
	now = now.Add(5 * time.Minute)
	if _, ok := c.blocked(now); ok {
		t.Errorf("should give up after 3 strikes")
	}

	// A success resets the count.
	c.ok()
	if d, ok := c.blocked(now); !ok || d != 2*time.Minute {
		t.Errorf("after ok: %v %v", d, ok)
	}
}

func TestWithoutSizeWarnings(t *testing.T) {
	in := []string{"ratings: http 500", "size chart: no size guide button on the page", "size chart: size guide: empty"}
	got := withoutSizeWarnings(in)
	if len(got) != 1 || got[0] != "ratings: http 500" {
		t.Errorf("got %q", got)
	}
}
