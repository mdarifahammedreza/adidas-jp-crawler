// Package export writes the crawled products to an Excel file.
//
// Layout: one sheet per kind of data, all joined by product_id, so the size
// table and reviews (which have many rows per product) stay easy to filter:
//
//	Products     one row per product (main sheet)
//	SizeChart    long format: product_id, table, measurement, size, value
//	SizeChartWide the same data laid out like the page: one row per
//	             measurement, one column per size, sizes in order
//	Ratings      rating summary and fit/length/comfort/quality per product
//	Reviews      one row per review
//	Coordinates  "complete the look" products
//	Images       one row per image/video URL
//	About        what each sheet means and when it was crawled
package export

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"adidas-crawler/internal/model"
)

type sheet struct {
	name   string
	header []string
	widths map[string]float64 // column letter -> width
	rows   [][]any
}

func WriteXLSX(path string, products []model.Product) error {
	sort.Slice(products, func(i, j int) bool { return products[i].ID < products[j].ID })

	sheets := []*sheet{
		productsSheet(products),
		sizeChartSheet(products),
		sizeChartWideSheet(products),
		ratingsSheet(products),
		reviewsSheet(products),
		coordinatesSheet(products),
		imagesSheet(products),
		aboutSheet(len(products)),
	}

	f := excelize.NewFile()
	defer f.Close()
	headerStyle, err := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F1F1F"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return err
	}
	wrapStyle, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return err
	}

	for i, s := range sheets {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", s.name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(s.name); err != nil {
			return err
		}
		if err := writeSheet(f, s, headerStyle, wrapStyle); err != nil {
			return fmt.Errorf("sheet %s: %w", s.name, err)
		}
	}
	f.SetActiveSheet(0)
	return f.SaveAs(path)
}

func writeSheet(f *excelize.File, s *sheet, headerStyle, wrapStyle int) error {
	if err := f.SetSheetRow(s.name, "A1", &s.header); err != nil {
		return err
	}
	for i, r := range s.rows {
		row := r
		if err := f.SetSheetRow(s.name, fmt.Sprintf("A%d", i+2), &row); err != nil {
			return err
		}
	}
	lastCol, _ := excelize.ColumnNumberToName(len(s.header))
	if err := f.SetCellStyle(s.name, "A1", lastCol+"1", headerStyle); err != nil {
		return err
	}
	if len(s.rows) > 0 {
		if err := f.SetCellStyle(s.name, "A2", fmt.Sprintf("%s%d", lastCol, len(s.rows)+1), wrapStyle); err != nil {
			return err
		}
		if err := f.AutoFilter(s.name, fmt.Sprintf("A1:%s%d", lastCol, len(s.rows)+1), nil); err != nil {
			return err
		}
	}
	for col := 1; col <= len(s.header); col++ {
		name, _ := excelize.ColumnNumberToName(col)
		w := 18.0
		if v, ok := s.widths[name]; ok {
			w = v
		}
		if err := f.SetColWidth(s.name, name, name, w); err != nil {
			return err
		}
	}
	// Keep the header row and the product_id column visible while scrolling.
	return f.SetPanes(s.name, &excelize.Panes{Freeze: true, XSplit: 1, YSplit: 1, TopLeftCell: "B2", ActivePane: "bottomRight"})
}

func productsSheet(ps []model.Product) *sheet {
	s := &sheet{
		name: "Products",
		header: []string{
			"product_id", "model_id", "page_url", "breadcrumb", "category", "division", "product_type", "brand",
			"product_name", "color", "price_jpy", "list_price_jpy", "sale_price_jpy",
			"available_sizes", "all_sizes", "fit", "sense_of_size",
			"description_title", "description_subtitle", "description_general", "description_items",
			"special_functions", "care", "rating", "review_count", "recommend_pct",
			"image_count", "image_urls", "coordinated_product_ids", "size_chart_rows",
			"keyword_tags", "crawled_at", "warnings",
		},
		// page_url, product_name, description_general, description_items,
		// special_functions, care, image_urls, keyword_tags
		widths: map[string]float64{"C": 40, "I": 30, "T": 60, "U": 40, "V": 50, "W": 40, "AB": 60, "AE": 50},
	}
	for _, p := range ps {
		var funcs []string
		for _, fn := range p.SpecialFunctions {
			if fn.Description != "" && fn.Description != fn.Name {
				funcs = append(funcs, fn.Name+": "+fn.Description)
			} else {
				funcs = append(funcs, fn.Name)
			}
		}
		var imgs, coords []string
		for _, im := range p.Images {
			imgs = append(imgs, im.URL)
		}
		for _, c := range p.Coordinates {
			coords = append(coords, c.ProductID)
		}
		rating, count, rec := any(""), any(""), any("")
		if p.Rating != nil {
			rating, count = p.Rating.Overall, p.Rating.ReviewCount
			if p.Rating.RecommendPct >= 0 {
				rec = p.Rating.RecommendPct
			}
		}
		s.rows = append(s.rows, []any{
			p.ID, p.ModelID, p.PageURL, strings.Join(p.Breadcrumb, " > "), p.Category, p.Division, p.ProductType, p.Brand,
			p.Name, p.Color, p.Price.Current, p.Price.Standard, zeroAsBlank(p.Price.Sale),
			strings.Join(p.AvailableSizes, ", "), strings.Join(p.AllSizes, ", "), p.Fit, p.SenseOfSize,
			p.Description.Title, p.Description.Subtitle, p.Description.Text, lines(p.Description.Items),
			lines(funcs), lines(p.Care), rating, count, rec,
			len(p.Images), lines(imgs), strings.Join(coords, ", "), len(p.SizeChart),
			strings.Join(p.KeywordTags, ", "), p.CrawledAt.Format(time.RFC3339), lines(p.Warnings),
		})
	}
	return s
}

func sizeChartSheet(ps []model.Product) *sheet {
	s := &sheet{
		name:   "SizeChart",
		header: []string{"product_id", "product_name", "table", "measurement", "size", "value"},
		widths: map[string]float64{"B": 30},
	}
	for _, p := range ps {
		for _, c := range p.SizeChart {
			s.rows = append(s.rows, []any{p.ID, p.Name, c.Table, c.Measurement, c.Size, c.Value})
		}
	}
	return s
}

// sizeChartWideSheet shows each size table the way the product page does: one
// row per (product, table, measurement), one column per size. The columns are
// every size seen in the crawl, smallest first, so "J/S" is always in the same
// column and a product without that size has an empty cell.
func sizeChartWideSheet(ps []model.Product) *sheet {
	var sizes []string
	seen := map[string]bool{}
	for _, p := range ps {
		for _, c := range p.SizeChart {
			if !seen[c.Size] {
				seen[c.Size] = true
				sizes = append(sizes, c.Size)
			}
		}
	}
	sort.SliceStable(sizes, func(i, j int) bool { return sizeLess(sizes[i], sizes[j]) })

	const fixed = 4 // product_id, product_name, table, measurement
	col := map[string]int{}
	for i, sz := range sizes {
		col[sz] = fixed + i
	}
	s := &sheet{
		name:   "SizeChartWide",
		header: append([]string{"product_id", "product_name", "table", "measurement"}, sizes...),
		widths: map[string]float64{"B": 30, "C": 24, "D": 14},
	}
	for _, p := range ps {
		type key struct{ table, measurement string }
		index := map[key]int{}
		var rows [][]any
		for _, c := range p.SizeChart {
			k := key{c.Table, c.Measurement}
			i, ok := index[k]
			if !ok {
				row := make([]any, len(s.header))
				for j := range row {
					row[j] = ""
				}
				row[0], row[1], row[2], row[3] = p.ID, p.Name, c.Table, c.Measurement
				rows = append(rows, row)
				i = len(rows) - 1
				index[k] = i
			}
			rows[i][col[c.Size]] = c.Value
		}
		s.rows = append(s.rows, rows...)
	}
	return s
}

// letterSizes is the order of letter sizes, smallest first.
var letterSizes = map[string]int{
	"5XS": 0, "4XS": 1, "3XS": 2, "XXXS": 2, "2XS": 3, "XXS": 3, "XS": 4, "S": 5, "M": 6, "L": 7,
	"XL": 8, "2XL": 9, "XXL": 9, "3XL": 10, "XXXL": 10, "4XL": 11, "5XL": 12, "6XL": 13,
}

// sizeLess orders sizes like the size table does. Some products use Japanese
// sizes (J/S) and international sizes (S) side by side; they are different
// sizes, so they are kept in two blocks instead of mixed:
//
//	J/3XS ... J/5XL, then 3XS ... 6XL, then numeric (76 < 82), then anything
//	else in the order it was first seen.
func sizeLess(a, b string) bool {
	ga, va := sizeRank(a)
	gb, vb := sizeRank(b)
	if ga != gb {
		return ga < gb
	}
	if ga == 3 { // unknown: keep first-seen order (the sort is stable)
		return false
	}
	if va != vb {
		return va < vb
	}
	return a < b
}

func sizeRank(s string) (group int, value float64) {
	base := strings.ToUpper(strings.TrimSpace(s))
	prefixed := false
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base, prefixed = base[i+1:], true // J/M -> M
	}
	if v, ok := letterSizes[base]; ok {
		if prefixed {
			return 0, float64(v)
		}
		return 1, float64(v)
	}
	var f float64
	if _, err := fmt.Sscanf(strings.TrimSuffix(base, "CM"), "%g", &f); err == nil {
		return 2, f
	}
	return 3, 0
}

func ratingsSheet(ps []model.Product) *sheet {
	s := &sheet{
		name: "Ratings",
		header: []string{"product_id", "model_id", "rating", "review_count", "recommend_pct",
			"fit (1 tight - 5 loose)", "length (1 short - 5 long)", "comfort / width", "quality",
			"5_star", "4_star", "3_star", "2_star", "1_star"},
	}
	for _, p := range ps {
		r := p.Rating
		if r == nil {
			continue
		}
		rec := any("")
		if r.RecommendPct >= 0 {
			rec = r.RecommendPct
		}
		s.rows = append(s.rows, []any{p.ID, p.ModelID, r.Overall, r.ReviewCount, rec,
			round2(r.Fit), round2(r.Length), round2(r.Comfort), round2(r.Quality),
			r.Distribution[5], r.Distribution[4], r.Distribution[3], r.Distribution[2], r.Distribution[1]})
	}
	return s
}

func reviewsSheet(ps []model.Product) *sheet {
	s := &sheet{
		name: "Reviews",
		header: []string{"product_id", "review_id", "date", "rating", "title", "description",
			"reviewer_id", "recommended", "helpful", "not_helpful", "locale"},
		widths: map[string]float64{"E": 30, "F": 70},
	}
	for _, p := range ps {
		for _, r := range p.Reviews {
			s.rows = append(s.rows, []any{p.ID, r.ID, r.Date, r.Rating, r.Title, r.Text,
				r.ReviewerID, r.Recommended, r.Helpful, r.NotHelpful, r.Locale})
		}
	}
	return s
}

func coordinatesSheet(ps []model.Product) *sheet {
	s := &sheet{
		name:   "Coordinates",
		header: []string{"product_id", "coordinated_product_id", "name", "price_jpy", "sale_price_jpy", "image_url", "page_url"},
		widths: map[string]float64{"C": 30, "F": 50, "G": 50},
	}
	for _, p := range ps {
		for _, c := range p.Coordinates {
			s.rows = append(s.rows, []any{p.ID, c.ProductID, c.Name, c.Price, zeroAsBlank(c.SalePrice), c.ImageURL, c.PageURL})
		}
	}
	return s
}

func imagesSheet(ps []model.Product) *sheet {
	s := &sheet{
		name:   "Images",
		header: []string{"product_id", "position", "kind", "url"},
		widths: map[string]float64{"D": 90},
	}
	for _, p := range ps {
		for _, im := range p.Images {
			s.rows = append(s.rows, []any{p.ID, im.Position, im.Kind, im.URL})
		}
	}
	return s
}

func aboutSheet(n int) *sheet {
	s := &sheet{
		name:   "About",
		header: []string{"sheet", "what it holds"},
		widths: map[string]float64{"B": 100},
	}
	s.rows = [][]any{
		{"Source", "https://www.adidas.jp (men's wear). shop.adidas.jp now redirects there."},
		{"Crawled at", time.Now().Format("2006-01-02 15:04 MST")},
		{"Products", fmt.Sprintf("%d products, one row each. Lists inside a cell are one item per line.", n)},
		{"SizeChart", "Size table in long format (one value per row), joined to Products by product_id. Filter or pivot by product_id."},
		{"SizeChartWide", "The same size tables laid out like the product page: one row per measurement (胸囲, うしろ着丈...), one column per size, smallest size first."},
		{"category", "The label above the product name (e.g. メンズ パフォーマンス). division is the product group (e.g. ウェア・服)."},
		{"special_functions", "Technologies of the product (e.g. CLIMACOOL (クライマクール), AEROREADY, UPF) with the bullet point or sentence of the description that explains it."},
		{"Ratings", "Average rating, review count, recommend rate, and fit/length/comfort/quality averages from the review site (1-5 scale)."},
		{"Reviews", "Newest reviews per product: date, rating, title, text, reviewer ID."},
		{"Coordinates", "Products the page suggests to complete the look."},
		{"Images", "All image and video URLs of each product, in page order."},
		{"sense_of_size", "From the customers' Fit rating: below 2.6 = 小さめ, above 3.4 = 大きめ, else ちょうどいい."},
		{"keyword_tags", "Comma-separated. Built from the page keywords and product attributes, because the new site has no tag links."},
	}
	return s
}

func lines(xs []string) string { return strings.Join(xs, "\n") }

func zeroAsBlank(v int) any {
	if v == 0 {
		return ""
	}
	return v
}

func round2(v float64) any {
	if v == 0 {
		return ""
	}
	return float64(int(v*100+0.5)) / 100
}
