// Package adidas knows the adidas Japan website: its URLs and the JSON it returns.
// Nothing here talks to the network; it only builds URLs and parses responses,
// so all of it can be unit tested with saved JSON files (see testdata/).
package adidas

import (
	"encoding/json"
	"fmt"
	"net/url"
)

// Strings is a list attribute that the API sometimes sends as a single string
// (or null). One unexpected type must not make the whole product fail to decode.
type Strings []string

func (s *Strings) UnmarshalJSON(b []byte) error {
	var list []string
	if err := json.Unmarshal(b, &list); err == nil {
		*s = list
		return nil
	}
	var one string
	if err := json.Unmarshal(b, &one); err != nil {
		return err
	}
	*s = nil
	if one != "" {
		*s = Strings{one}
	}
	return nil
}

// BaseURL is the shop. shop.adidas.jp now redirects here.
const BaseURL = "https://www.adidas.jp"

// ListURL is the product list API used by the category pages (48 items per page).
func ListURL(query string, start int) string {
	return fmt.Sprintf("%s/api/plp/content-engine?query=%s&start=%d", BaseURL, url.QueryEscape(query), start)
}

// ProductURL is the product detail API.
func ProductURL(id string) string { return BaseURL + "/api/products/" + url.PathEscape(id) }

// AvailabilityURL tells which sizes are in stock.
func AvailabilityURL(id string) string { return ProductURL(id) + "/availability" }

// RatingsURL returns the rating summary (BazaarVoice) for a model.
func RatingsURL(modelID string) string {
	return fmt.Sprintf("%s/api/models/%s/ratings?bazaarVoiceLocale=ja_JP", BaseURL, url.PathEscape(modelID))
}

// ReviewsURL returns one page of reviews. locales is a BazaarVoice filter like "ja*,en*".
func ReviewsURL(modelID, locales string, limit, offset int) string {
	q := url.Values{}
	q.Set("bazaarVoiceLocale", "ja_JP")
	if locales != "" {
		q.Set("includeLocales", locales)
	}
	q.Set("limit", fmt.Sprint(limit))
	q.Set("offset", fmt.Sprint(offset))
	q.Set("sort", "newest")
	return fmt.Sprintf("%s/api/models/%s/reviews?%s", BaseURL, url.PathEscape(modelID), q.Encode())
}

// PageURL builds a product page URL. The site redirects any slug to the right one,
// so when we only know the ID we use "x" as the slug.
func PageURL(link, id string) string {
	if link != "" {
		return BaseURL + link
	}
	return BaseURL + "/x/" + url.PathEscape(id) + ".html"
}

// ---------- product list ----------

type ListResponse struct {
	Raw struct {
		ItemList struct {
			Count      int        `json:"count"`
			ViewSize   int        `json:"viewSize"`
			StartIndex int        `json:"startIndex"`
			Items      []ListItem `json:"items"`
		} `json:"itemList"`
	} `json:"raw"`
}

type ListItem struct {
	ProductID   string  `json:"productId"`
	ModelID     string  `json:"modelId"`
	DisplayName string  `json:"displayName"`
	Link        string  `json:"link"`
	Price       float64 `json:"price"`
	SalePrice   float64 `json:"salePrice"`
	Category    string  `json:"category"` // clothing, shoes, accessories
	SubTitle    string  `json:"subTitle"`
}

// ---------- product detail ----------

type ProductResponse struct {
	ID          string `json:"id"`
	ModelNumber string `json:"model_number"`
	Name        string `json:"name"`
	MetaData    struct {
		Canonical string `json:"canonical"`
		Keywords  string `json:"keywords"`
		PageTitle string `json:"page_title"`
	} `json:"meta_data"`
	ViewList []struct {
		Type     string `json:"type"`
		ImageURL string `json:"image_url"`
		VideoURL string `json:"video_url"`
	} `json:"view_list"`
	AttributeList struct {
		Brand              string  `json:"brand"`
		Color              string  `json:"color"`
		SearchColor        string  `json:"search_color"`
		Gender             string  `json:"gender"`
		Category           string  `json:"category"`
		Sport              Strings `json:"sport"`
		Functions          Strings `json:"functions"`
		ProductType        Strings `json:"productType"`
		GenericProductType Strings `json:"genericProductType"`
		ProductFit         Strings `json:"productfit"` // a list on the live site, e.g. ["スリムフィット"]
		SizeChartID        string  `json:"size_chart_id"`
		// Technologies are the special functions, e.g. ["クライマクール"], with
		// their English IDs in the same order, e.g. ["CLIMACOOL"].
		Technologies    Strings `json:"technologies"`
		TechnologiesIDs Strings `json:"technologies_ids"`
		ProductFeatures Strings `json:"product_features"` // e.g. 通気性, 速乾
	} `json:"attribute_list"`
	BreadcrumbList []struct {
		Text string `json:"text"`
		Link string `json:"link"`
	} `json:"breadcrumb_list"`
	PricingInformation Pricing `json:"pricing_information"`
	ProductDescription struct {
		Title                string   `json:"title"`
		Subtitle             string   `json:"subtitle"`
		Text                 string   `json:"text"`
		Usps                 []string `json:"usps"`
		WashCareInstructions struct {
			CareInstructions []struct {
				Description string `json:"description"`
			} `json:"care_instructions"`
			ExtraCareInstructions []string `json:"extra_care_instructions"`
		} `json:"wash_care_instructions"`
	} `json:"product_description"`
	// Some products (mostly performance wear) have feature blocks with a
	// headline and a longer text. Not every product has them.
	ProductHighlights []struct {
		Headline string `json:"headline"`
		Copy     string `json:"copy"`
	} `json:"product_highlights"`
	ProductLinkList []struct {
		Type               string  `json:"type"` // color-variation, complete-the-look
		ProductID          string  `json:"productId"`
		Name               string  `json:"name"`
		URL                string  `json:"url"`
		Image              string  `json:"image"`
		PricingInformation Pricing `json:"pricing_information"`
	} `json:"product_link_list"`
	VariationList []struct {
		SKU  string `json:"sku"`
		Size string `json:"size"`
	} `json:"variation_list"`
}

type Pricing struct {
	CurrentPrice  float64 `json:"currentPrice"`
	StandardPrice float64 `json:"standard_price"`
	SalePrice     float64 `json:"sale_price"`
}

// ---------- availability ----------

type AvailabilityResponse struct {
	AvailabilityStatus string `json:"availability_status"`
	VariationList      []struct {
		Size               string `json:"size"`
		Availability       int    `json:"availability"`
		AvailabilityStatus string `json:"availability_status"`
	} `json:"variation_list"`
}

// ---------- ratings & reviews ----------

type RatingsResponse struct {
	OverallRating            float64 `json:"overallRating"`
	ReviewCount              int     `json:"reviewCount"`
	RecommendationPercentage *int    `json:"recommendationPercentage"`
	SecondaryRatings         []struct {
		Name          string  `json:"name"` // Fit, Length, Comfort, Quality
		Label         string  `json:"label"`
		AverageRating float64 `json:"averageRating"`
		MinLabel      struct {
			Value string `json:"value"`
		} `json:"minLabel"`
		MaxLabel struct {
			Value string `json:"value"`
		} `json:"maxLabel"`
	} `json:"secondaryRatings"`
	RatingDistribution []struct {
		Rating int `json:"rating"`
		Count  int `json:"count"`
	} `json:"ratingDistribution"`
}

type ReviewsResponse struct {
	TotalResults int `json:"totalResults"`
	Reviews      []struct {
		ID                    string `json:"id"`
		UserNickname          string `json:"userNickname"`
		Title                 string `json:"title"`
		SubmissionTime        string `json:"submissionTime"`
		Text                  string `json:"text"`
		IsRecommended         bool   `json:"isRecommended"`
		Rating                int    `json:"rating"`
		PositiveFeedbackCount int    `json:"positiveFeedbackCount"`
		NegativeFeedbackCount int    `json:"negativeFeedbackCount"`
		Locale                string `json:"locale"`
	} `json:"reviews"`
}

// SizeTable is a size table read from the product page's size guide panel.
// There is no JSON API for it, so the browser package reads the HTML <table>.
type SizeTable struct {
	Caption string     `json:"caption"`
	Header  []string   `json:"header"`
	Rows    [][]string `json:"rows"`
}
