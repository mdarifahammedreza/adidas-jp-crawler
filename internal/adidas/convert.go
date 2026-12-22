package adidas

import (
	"fmt"
	"regexp"
	"strings"

	"adidas-crawler/internal/model"
)

// FilterClothing keeps only clothing from a list page and drops duplicates.
// The men's wear list also contains some bags, caps and pet items.
func FilterClothing(items []ListItem, seen map[string]bool) []ListItem {
	var out []ListItem
	for _, it := range items {
		if it.ProductID == "" || seen[it.ProductID] || it.Category != "clothing" {
			continue
		}
		seen[it.ProductID] = true
		out = append(out, it)
	}
	return out
}

// Parts is everything we fetched for one product. Only Product is required;
// the others are nil when that request failed or the product has no data.
type Parts struct {
	Product      ProductResponse
	PageURL      string
	ListSubTitle string // category label from the list API, e.g. メンズ パフォーマンス
	Availability *AvailabilityResponse
	Ratings      *RatingsResponse
	Reviews      *ReviewsResponse
	SizeTables   []SizeTable
}

// BuildProduct turns raw API responses into our clean model.Product.
func BuildProduct(p Parts) model.Product {
	r := p.Product
	a := r.AttributeList
	out := model.Product{
		ID:          r.ID,
		ModelID:     r.ModelNumber,
		PageURL:     pageURL(p.PageURL, r.MetaData.Canonical, r.ID),
		Name:        r.Name,
		Brand:       a.Brand,
		Color:       a.Color,
		Category:    categoryLabel(p.ListSubTitle, a.Gender, a.Brand),
		Division:    a.Category,
		ProductType: strings.Join(a.ProductType, ", "),
		Price: model.Price{
			Current:  int(r.PricingInformation.CurrentPrice),
			Standard: int(r.PricingInformation.StandardPrice),
			Sale:     int(r.PricingInformation.SalePrice),
		},
		Description: model.Description{
			Title:    r.ProductDescription.Title,
			Subtitle: r.ProductDescription.Subtitle,
			Text:     r.ProductDescription.Text,
			Items:    r.ProductDescription.Usps,
		},
	}

	for _, b := range r.BreadcrumbList {
		out.Breadcrumb = append(out.Breadcrumb, b.Text)
	}

	for i, v := range r.ViewList {
		u := v.ImageURL
		if v.VideoURL != "" {
			u = v.VideoURL
		}
		out.Images = append(out.Images, model.Image{Position: i + 1, Kind: v.Type, URL: u})
	}

	for _, v := range r.VariationList {
		out.AllSizes = append(out.AllSizes, v.Size)
	}
	if p.Availability != nil {
		for _, v := range p.Availability.VariationList {
			if v.AvailabilityStatus == "IN_STOCK" || v.Availability > 0 {
				out.AvailableSizes = append(out.AvailableSizes, v.Size)
			}
		}
	}

	out.Fit = fitFromProduct(r)
	out.SpecialFunctions = specialFunctions(r)

	for _, c := range r.ProductDescription.WashCareInstructions.CareInstructions {
		out.Care = append(out.Care, c.Description)
	}
	out.Care = append(out.Care, r.ProductDescription.WashCareInstructions.ExtraCareInstructions...)

	out.KeywordTags = keywordTags(r)

	for _, l := range r.ProductLinkList {
		if l.Type != "complete-the-look" {
			continue
		}
		out.Coordinates = append(out.Coordinates, model.Coordinate{
			ProductID: l.ProductID,
			Name:      l.Name,
			Price:     int(l.PricingInformation.StandardPrice),
			SalePrice: int(l.PricingInformation.SalePrice),
			ImageURL:  l.Image,
			PageURL:   PageURL(l.URL, l.ProductID),
		})
	}

	if p.Ratings != nil && p.Ratings.ReviewCount > 0 {
		out.Rating = ratingSummary(p.Ratings)
		out.SenseOfSize = senseOfSize(out.Rating.Fit)
	}
	if p.Reviews != nil {
		out.Reviews = reviews(p.Reviews)
	}
	out.SizeChart = SizeChartCells(p.SizeTables)
	return out
}

func pageURL(visited, canonical, id string) string {
	if visited != "" {
		return visited
	}
	if canonical != "" {
		return "https:" + strings.TrimPrefix(canonical, "https:")
	}
	return PageURL("", id)
}

// categoryLabel is the grey label above the product name (the "Category" of
// the task, e.g. メンズ ジム・トレーニング on the old site, メンズ パフォーマンス
// now). The list API sends it as subTitle. It is gender + brand line, so when
// the list did not send it we build it the same way.
func categoryLabel(listSubTitle, gender, brand string) string {
	if s := strings.TrimSpace(listSubTitle); s != "" {
		return s
	}
	if gender == "M" && brand != "" {
		return "メンズ " + brand
	}
	return brand
}

// fitFromProduct uses the fit attribute, or the bullet point that names the fit
// (e.g. "スリムフィット", "レギュラーフィット").
func fitFromProduct(r ProductResponse) string {
	if len(r.AttributeList.ProductFit) > 0 {
		return strings.Join(r.AttributeList.ProductFit, ", ")
	}
	for _, u := range r.ProductDescription.Usps {
		if strings.HasSuffix(u, "フィット") || strings.Contains(strings.ToLower(u), " fit") {
			return u
		}
	}
	return ""
}

// techWords are adidas technologies and functions that the bullet points
// mention, in English and in the katakana the Japanese site uses.
var techWords = regexp.MustCompile(`(?i)(aeroready|エアロレディ|heat\.rdy|ヒートレディ|cold\.rdy|コールドレディ|rain\.rdy|レインレディ|wind\.rdy|ウィンドレディ|climacool|クライマクール|climawarm|クライマウォーム|climalite|クライマライト|climaproof|primegreen|プライムグリーン|primeblue|プライムブルー|primeknit|techfit|テックフィット|boost|lightstrike|gore-tex|ゴアテックス|upf\s*\d*|recycled|リサイクル|吸汗|速乾|撥水|防水|防風|保温|uv)`)

// specialFunctions collects features like CLIMACOOL or UPF50 with a short explanation.
//
//  1. attribute_list.technologies: the site's own list, e.g. クライマクール with
//     the English ID CLIMACOOL. Named "CLIMACOOL (クライマクール)".
//  2. feature blocks (headline + text), for products that have them.
//  3. bullet points that name a technology word (AEROREADY, UPF50, リサイクル...).
//
// The new site has no separate text per technology, so the description is the
// longest bullet point or description sentence that mentions it.
func specialFunctions(r ProductResponse) []model.Function {
	var out []model.Function
	seen := map[string]bool{} // lower-case names and IDs already added
	add := func(name, desc string, keys ...string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		keys = append(keys, name)
		for _, k := range keys {
			if k != "" && seen[strings.ToLower(k)] {
				return
			}
		}
		for _, k := range keys {
			if k != "" {
				seen[strings.ToLower(k)] = true
			}
		}
		out = append(out, model.Function{Name: name, Description: strings.TrimSpace(desc)})
	}

	a := r.AttributeList
	for i, jp := range a.Technologies {
		id := ""
		if i < len(a.TechnologiesIDs) {
			id = a.TechnologiesIDs[i]
		}
		name := jp
		if id != "" && !strings.EqualFold(id, jp) {
			name = id + " (" + jp + ")"
		}
		add(name, describe(r, jp, id), jp, id)
	}
	for _, h := range r.ProductHighlights {
		add(h.Headline, h.Copy)
	}
	for _, u := range r.ProductDescription.Usps {
		if m := techWords.FindString(u); m != "" {
			add(strings.ToUpper(m), describe(r, m), m)
		}
	}
	return out
}

// describe returns the longest bullet point or description sentence that
// mentions one of the words, but not one that is only the word itself.
func describe(r ProductResponse, words ...string) string {
	d := r.ProductDescription
	candidates := append([]string{}, d.Usps...)
	candidates = append(candidates, strings.SplitAfter(d.Subtitle, "。")...)
	candidates = append(candidates, strings.SplitAfter(d.Text, "。")...)
	best := ""
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		lc := strings.ToLower(c)
		for _, w := range words {
			lw := strings.ToLower(strings.TrimSpace(w))
			if lw != "" && lc != lw && strings.Contains(lc, lw) && len(c) > len(best) {
				best = c
			}
		}
	}
	return best
}

// keywordTags builds the tag list. The old site had keyword links at the bottom
// of the page; the new site does not, so we use the page keywords plus the
// product attributes that those tag links were made from.
func keywordTags(r ProductResponse) []string {
	a := r.AttributeList
	var all []string
	for _, k := range strings.FieldsFunc(r.MetaData.Keywords, func(c rune) bool { return c == ',' || c == '、' }) {
		all = append(all, k)
	}
	all = append(all, a.Brand, a.Category, a.SearchColor)
	all = append(all, a.Sport...)
	all = append(all, a.ProductType...)
	all = append(all, a.Functions...)
	all = append(all, a.GenericProductType...)
	// The old tag cloud also had technologies and features (クライマクール, UPF50, ...).
	all = append(all, a.Technologies...)
	all = append(all, a.ProductFeatures...)
	return uniqueNonEmpty(all)
}

func ratingSummary(r *RatingsResponse) *model.RatingSummary {
	s := &model.RatingSummary{
		Overall:      r.OverallRating,
		ReviewCount:  r.ReviewCount,
		RecommendPct: -1,
		Distribution: map[int]int{},
	}
	if r.RecommendationPercentage != nil {
		s.RecommendPct = *r.RecommendationPercentage
	}
	for _, sr := range r.SecondaryRatings {
		switch sr.Name {
		case "Fit":
			s.Fit = sr.AverageRating
		case "Length":
			s.Length = sr.AverageRating
		case "Comfort":
			s.Comfort = sr.AverageRating
		case "Quality":
			s.Quality = sr.AverageRating
		}
	}
	for _, d := range r.RatingDistribution {
		s.Distribution[d.Rating] = d.Count
	}
	return s
}

// senseOfSize turns the average "Fit" rating (1 = too tight, 5 = too loose)
// into the words the old site's size slider used.
func senseOfSize(fit float64) string {
	if fit == 0 {
		return ""
	}
	label := "ちょうどいい"
	switch {
	case fit < 2.6:
		label = "小さめ"
	case fit > 3.4:
		label = "大きめ"
	}
	return fmt.Sprintf("%.2f/5 %s", fit, label)
}

func reviews(r *ReviewsResponse) []model.Review {
	out := make([]model.Review, 0, len(r.Reviews))
	for _, v := range r.Reviews {
		date := v.SubmissionTime
		if len(date) >= 10 {
			date = date[:10]
		}
		out = append(out, model.Review{
			ID:          v.ID,
			Date:        date,
			Rating:      v.Rating,
			Title:       v.Title,
			Text:        v.Text,
			ReviewerID:  v.UserNickname,
			Recommended: v.IsRecommended,
			Helpful:     v.PositiveFeedbackCount,
			NotHelpful:  v.NegativeFeedbackCount,
			Locale:      v.Locale,
		})
	}
	return out
}

// SizeChartCells flattens the size tables into long format. The first header
// cell is the corner ("" or ラベルサイズ), the first cell of each row is the
// measurement name, and the rest line up with the size columns.
//
// The size guide is read once before and once after each tab click, so the
// same table can appear several times, sometimes half rendered. Tables with
// the same name and header are one table; the copy with the most rows wins.
func SizeChartCells(tables []SizeTable) []model.SizeChartCell {
	var unique []SizeTable
	index := map[string]int{}
	for _, t := range tables {
		if len(t.Header) < 2 {
			continue
		}
		key := t.Caption + "|" + strings.Join(t.Header, ",")
		if i, ok := index[key]; ok {
			if len(t.Rows) > len(unique[i].Rows) {
				unique[i] = t
			}
			continue
		}
		index[key] = len(unique)
		unique = append(unique, t)
	}

	var out []model.SizeChartCell
	for _, t := range unique {
		for _, row := range t.Rows {
			if len(row) < 2 {
				continue
			}
			for i := 1; i < len(row) && i < len(t.Header); i++ {
				out = append(out, model.SizeChartCell{
					Table:       t.Caption,
					Measurement: row[0],
					Size:        t.Header[i],
					Value:       row[i],
				})
			}
		}
	}
	return out
}

func uniqueNonEmpty(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
