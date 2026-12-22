// Package model holds the clean, site-independent data we export.
// The adidas package fills these structs; the export package writes them.
package model

import "time"

// Product is one product detail page (PDP) with everything we collected.
type Product struct {
	ID          string // article number, e.g. LD2425
	ModelID     string // model number shared by all colours, e.g. VD591
	PageURL     string
	Breadcrumb  []string // e.g. [メンズ ウェア・服]
	Category    string   // label shown above the product name, e.g. メンズ パフォーマンス
	Division    string   // e.g. ウェア・服
	ProductType string   // e.g. ジャージ
	Brand       string   // e.g. オリジナルス
	Name        string
	Color       string
	Price       Price

	Images         []Image
	AllSizes       []string // every size the product is made in
	AvailableSizes []string // sizes in stock when we crawled
	Fit            string   // fit written by adidas, e.g. スリムフィット
	SenseOfSize    string   // fit feeling from customer ratings, e.g. "2.94/5 ちょうどいい"

	Description      Description
	SpecialFunctions []Function
	Care             []string
	KeywordTags      []string

	Rating      *RatingSummary // nil when the product has no ratings
	Coordinates []Coordinate
	SizeChart   []SizeChartCell
	Reviews     []Review

	CrawledAt time.Time
	Warnings  []string // parts we could not get; the rest of the row is still valid
}

type Price struct {
	Current  int // what the customer pays now (JPY, tax included)
	Standard int // list price
	Sale     int // 0 when not on sale
}

type Image struct {
	Position int
	Kind     string // model, detail, other, videoasset ...
	URL      string
}

type Description struct {
	Title    string
	Subtitle string
	Text     string   // general description
	Items    []string // itemized bullet points
}

// Function is a special feature like AEROREADY or UPF50 with its explanation.
type Function struct {
	Name        string
	Description string
}

type RatingSummary struct {
	Overall      float64
	ReviewCount  int
	RecommendPct int     // -1 when unknown
	Fit          float64 // 1 = too tight ... 5 = too loose
	Length       float64 // 1 = short ... 5 = long
	Comfort      float64 // shown as 幅 (width) on the site
	Quality      float64
	Distribution map[int]int // stars -> number of reviews
}

// Coordinate is a "complete the look" product suggested on the PDP.
type Coordinate struct {
	ProductID string
	Name      string
	Price     int
	SalePrice int
	ImageURL  string
	PageURL   string
}

// SizeChartCell is one value of the size table in long format:
// (table, measurement, size) -> value. Long format keeps every table shape.
type SizeChartCell struct {
	Table       string // 実寸サイズ, Tops, Bottoms ...
	Measurement string // 胸囲, うしろ着丈 ...
	Size        string // J/S, J/M ...
	Value       string // 98cm
}

type Review struct {
	ID          string
	Date        string // YYYY-MM-DD
	Rating      int
	Title       string
	Text        string
	ReviewerID  string // nickname shown on the site
	Recommended bool
	Helpful     int
	NotHelpful  int
	Locale      string
}
