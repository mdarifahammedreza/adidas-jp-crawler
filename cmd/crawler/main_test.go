package main

import (
	"path/filepath"
	"testing"

	"adidas-crawler/internal/model"
)

func TestCheckFlags(t *testing.T) {
	if err := checkFlags(250, 3, 2, 3, 20); err != nil {
		t.Errorf("defaults rejected: %v", err)
	}
	bad := []struct {
		name                             string
		limit, workers, retries, reviews int
		rps                              float64
	}{
		{"limit", 0, 3, 3, 20, 2},
		{"workers", 250, 0, 3, 20, 2},
		{"rps", 250, 3, 3, 20, 0},
		{"retries", 250, 3, -1, 20, 2},
		{"reviews", 250, 3, 3, -1, 2},
	}
	for _, c := range bad {
		if err := checkFlags(c.limit, c.workers, c.rps, c.retries, c.reviews); err == nil {
			t.Errorf("%s: bad value accepted", c.name)
		}
	}
}

// -resume reads back the JSON file that save wrote.
func TestSaveAndLoadJSON(t *testing.T) {
	dir := t.TempDir()
	if ps, err := loadJSON(filepath.Join(dir, "missing.json")); err != nil || ps != nil {
		t.Fatalf("missing file: %v %v", ps, err)
	}
	in := []model.Product{
		{ID: "KE3527", Rating: &model.RatingSummary{ReviewCount: 3, Distribution: map[int]int{5: 2, 4: 1}}},
		{ID: "LD0656"},
	}
	xlsx, js := filepath.Join(dir, "a.xlsx"), filepath.Join(dir, "a.json")
	if err := save(xlsx, js, in); err != nil {
		t.Fatal(err)
	}
	out, err := loadJSON(js)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "KE3527" || out[0].Rating.Distribution[5] != 2 {
		t.Errorf("round trip: %+v", out)
	}
}
