package adidas

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func fixtureParts(t *testing.T) Parts {
	var p Parts
	p.Availability = &AvailabilityResponse{}
	p.Ratings = &RatingsResponse{}
	p.Reviews = &ReviewsResponse{}
	load(t, "product_LD2425.json", &p.Product)
	load(t, "availability_LD2425.json", p.Availability)
	load(t, "ratings_VD591.json", p.Ratings)
	load(t, "reviews_VD591.json", p.Reviews)
	load(t, "sizetables_LD2425.json", &p.SizeTables)
	return p
}

func TestBuildProduct(t *testing.T) {
	p := BuildProduct(fixtureParts(t))

	if p.ID != "LD2425" || p.ModelID != "VD591" {
		t.Fatalf("ids: %q %q", p.ID, p.ModelID)
	}
	if !strings.HasPrefix(p.PageURL, "https://www.adidas.jp/") {
		t.Errorf("page url from canonical: %q", p.PageURL)
	}
	if got := strings.Join(p.Breadcrumb, " > "); got != "メンズ > ウェア・服" {
		t.Errorf("breadcrumb: %q", got)
	}
	if p.Price.Current != 13200 || p.Price.Standard != 13200 {
		t.Errorf("price: %+v", p.Price)
	}
	if len(p.Images) != 4 || !strings.HasSuffix(p.Images[1].URL, ".mp4") {
		t.Errorf("images: %+v", p.Images)
	}
	if len(p.AllSizes) != 4 || len(p.AvailableSizes) != 3 || p.AvailableSizes[0] != "J/XS" {
		t.Errorf("sizes: all=%v available=%v", p.AllSizes, p.AvailableSizes)
	}
	if p.Fit != "スリムフィット" {
		t.Errorf("fit: %q", p.Fit)
	}
	if len(p.Description.Items) != 4 {
		t.Errorf("description items: %v", p.Description.Items)
	}
	if len(p.Care) != 3 {
		t.Errorf("care: %v", p.Care)
	}
	if len(p.Coordinates) != 1 || p.Coordinates[0].ProductID != "IE3439" || p.Coordinates[0].Price != 15950 {
		t.Errorf("coordinates: %+v", p.Coordinates)
	}
	if p.Rating == nil || p.Rating.ReviewCount != 1093 || p.Rating.RecommendPct != 98 {
		t.Fatalf("rating: %+v", p.Rating)
	}
	if p.Rating.Quality < 4.69 || p.Rating.Fit < 2.93 || p.Rating.Distribution[5] != 989 {
		t.Errorf("rating details: %+v", p.Rating)
	}
	if p.SenseOfSize != "2.94/5 ちょうどいい" {
		t.Errorf("sense of size: %q", p.SenseOfSize)
	}
	if len(p.Reviews) != 2 || p.Reviews[0].Date != "2026-12-21" || p.Reviews[0].ReviewerID != "Gandy79" {
		t.Errorf("reviews: %+v", p.Reviews)
	}
	tags := strings.Join(p.KeywordTags, ",")
	for _, want := range []string{"オリジナルス", "ブルー", "ジャージ", "Track Top"} {
		if !strings.Contains(tags, want) {
			t.Errorf("tags %q missing %q", tags, want)
		}
	}
	// 4 rows x 8 sizes (実寸サイズ) + 3 rows x 8 sizes (メンズ参考サイズ / Bottoms);
	// the repeated, half-read 実寸サイズ table is merged into the full one.
	if len(p.SizeChart) != 32+24 {
		t.Errorf("size chart cells: %d", len(p.SizeChart))
	}
}

func TestSizeChartCellsDuplicates(t *testing.T) {
	header := []string{"ラベルサイズ", "J/S", "J/M"}
	full := [][]string{{"ウェスト", "71 - 74cm", "75 - 78cm"}, {"ヒップ", "84 - 87cm", "88 - 91cm"}}
	cells := SizeChartCells([]SizeTable{
		{Caption: "メンズ参考サイズ / Tops", Header: header, Rows: full[:1]}, // read while still rendering
		{Caption: "メンズ参考サイズ / Tops", Header: header, Rows: full},     // same table, complete
		{Caption: "メンズ参考サイズ / Bottoms", Header: header, Rows: full},  // same sizes, other tab
	})
	if len(cells) != 8 {
		t.Fatalf("got %d cells, want 8 (2 tables x 2 rows x 2 sizes)", len(cells))
	}
	if cells[0].Table != "メンズ参考サイズ / Tops" || cells[4].Table != "メンズ参考サイズ / Bottoms" {
		t.Errorf("table order: %q, %q", cells[0].Table, cells[4].Table)
	}
}

// KZ3640 and IN5591 are real responses of performance wear. Their special
// functions are in attribute_list.technologies, in katakana, with English IDs.
func TestSpecialFunctionsFromTechnologies(t *testing.T) {
	var r ProductResponse
	load(t, "product_KZ3640.json", &r)
	fns := specialFunctions(r)
	if len(fns) != 1 || fns[0].Name != "CLIMACOOL (クライマクール)" {
		t.Fatalf("KZ3640 functions: %+v", fns)
	}
	// The description is the subtitle sentence about CLIMACOOL, not the short
	// bullet point "クライマクールテクノロジー".
	// Only that sentence: the subtitle's first sentence is about the design.
	if !strings.Contains(fns[0].Description, "涼しくドライ") || strings.Contains(fns[0].Description, "インスピレーション") {
		t.Errorf("KZ3640 description: %q", fns[0].Description)
	}

	load(t, "product_IN5591.json", &r)
	var names []string
	for _, f := range specialFunctions(r) {
		names = append(names, f.Name)
	}
	got := strings.Join(names, ",")
	// AEROREADY and クライマクール come from technologies; the bullet points
	// add テックフィット and UPF but must not repeat AEROREADY or CLIMACOOL.
	for _, want := range []string{"AEROREADY (エアロレディ)", "CLIMACOOL (クライマクール)", "UPF", "テックフィット"} {
		if !strings.Contains(got, want) {
			t.Errorf("IN5591 functions %q missing %q", got, want)
		}
	}
	if strings.Count(strings.ToLower(got), "aeroready") != 1 || strings.Count(got, "クライマクール") != 1 {
		t.Errorf("IN5591 functions repeated: %q", got)
	}

	tags := strings.Join(keywordTags(r), ",")
	for _, want := range []string{"エアロレディ", "通気性", "速乾"} {
		if !strings.Contains(tags, want) {
			t.Errorf("IN5591 tags %q missing %q", tags, want)
		}
	}
}

func TestCategoryLabel(t *testing.T) {
	cases := []struct{ sub, gender, brand, want string }{
		{"メンズ パフォーマンス", "M", "パフォーマンス", "メンズ パフォーマンス"}, // from the list API
		{"", "M", "オリジナルス", "メンズ オリジナルス"},              // built the same way
		{"", "U", "オリジナルス", "オリジナルス"},                  // unisex has no メンズ
	}
	for _, c := range cases {
		if got := categoryLabel(c.sub, c.gender, c.brand); got != c.want {
			t.Errorf("categoryLabel(%q, %q, %q) = %q, want %q", c.sub, c.gender, c.brand, got, c.want)
		}
	}
}

// KE3527 is a real response from the live site. Its productfit is a list,
// which used to make the whole product fail to decode.
func TestProductFitList(t *testing.T) {
	var r ProductResponse
	load(t, "product_KE3527.json", &r)
	p := BuildProduct(Parts{Product: r})
	if p.Fit != "スリムフィット" {
		t.Errorf("fit: %q", p.Fit)
	}
	if p.ProductType != "ジャージ" || len(p.KeywordTags) == 0 {
		t.Errorf("type %q tags %v", p.ProductType, p.KeywordTags)
	}
}

// The pricing block of a discounted product, as the live API sent it for
// JD1160 on 24 December 2026. None of the 300 crawled men's wear products was
// on sale, so this is the only check of the sale price path.
func TestSalePrice(t *testing.T) {
	var r ProductResponse
	in := `{"id":"JD1160","pricing_information":{"currentPrice":3784,"discount_text":"-20%",
		"sale_price":3784,"sale_price_no_vat":3440,"standard_price":4730,"standard_price_no_vat":4300}}`
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		t.Fatal(err)
	}
	p := BuildProduct(Parts{Product: r})
	if p.Price.Current != 3784 || p.Price.Standard != 4730 || p.Price.Sale != 3784 {
		t.Errorf("price: %+v", p.Price)
	}
}

func TestStringsUnmarshal(t *testing.T) {
	cases := map[string]int{`["a","b"]`: 2, `"a"`: 1, `""`: 0, `null`: 0}
	for in, want := range cases {
		var s Strings
		if err := json.Unmarshal([]byte(in), &s); err != nil || len(s) != want {
			t.Errorf("%s: got %v, %v", in, s, err)
		}
	}
	var s Strings
	if err := json.Unmarshal([]byte(`123`), &s); err == nil {
		t.Errorf("a number should be an error")
	}
}

func TestSizeChartCells(t *testing.T) {
	cells := SizeChartCells([]SizeTable{{
		Caption: "実寸サイズ",
		Header:  []string{"", "J/S", "J/M"},
		Rows:    [][]string{{"胸囲", "98cm", "103cm"}, {"too short"}},
	}})
	if len(cells) != 2 {
		t.Fatalf("got %d cells", len(cells))
	}
	c := cells[1]
	if c.Measurement != "胸囲" || c.Size != "J/M" || c.Value != "103cm" {
		t.Errorf("cell: %+v", c)
	}
}

func TestFilterClothing(t *testing.T) {
	var list ListResponse
	load(t, "list_page.json", &list)
	seen := map[string]bool{}
	got := FilterClothing(list.Raw.ItemList.Items, seen)
	if len(got) != 2 || got[0].ProductID != "LD2425" || got[1].ProductID != "HB9386" {
		t.Errorf("filtered: %+v", got)
	}
	// a second page with the same item adds nothing
	if again := FilterClothing(list.Raw.ItemList.Items, seen); len(again) != 0 {
		t.Errorf("duplicates not removed: %+v", again)
	}
}

func TestSenseOfSize(t *testing.T) {
	cases := map[float64]string{0: "", 2.0: "2.00/5 小さめ", 3.0: "3.00/5 ちょうどいい", 4.1: "4.10/5 大きめ"}
	for in, want := range cases {
		if got := senseOfSize(in); got != want {
			t.Errorf("senseOfSize(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestSpecialFunctions(t *testing.T) {
	var r ProductResponse
	r.ProductDescription.Usps = []string{"AEROREADY", "UPF50+の紫外線カット機能", "リサイクル素材を使用", "レギュラーフィット"}
	got := specialFunctions(r)
	if len(got) != 3 || got[0].Name != "AEROREADY" || got[1].Name != "UPF50" {
		t.Errorf("functions: %+v", got)
	}
}

func TestURLs(t *testing.T) {
	u := ReviewsURL("VD591", "ja*,en*", 20, 0)
	for _, want := range []string{"/api/models/VD591/reviews?", "includeLocales=ja%2A%2Cen%2A", "bazaarVoiceLocale=ja_JP", "limit=20"} {
		if !strings.Contains(u, want) {
			t.Errorf("%s missing %s", u, want)
		}
	}
	if got := PageURL("", "LD2425"); got != "https://www.adidas.jp/x/LD2425.html" {
		t.Errorf("PageURL: %s", got)
	}
}
