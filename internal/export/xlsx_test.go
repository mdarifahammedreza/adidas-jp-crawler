package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"adidas-crawler/internal/adidas"
	"adidas-crawler/internal/model"
)

// sampleProduct builds one product from the saved API responses in adidas/testdata.
func sampleProduct(t *testing.T) model.Product {
	t.Helper()
	dir := filepath.Join("..", "adidas", "testdata")
	read := func(name string, v any) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	p := adidas.Parts{
		Availability: &adidas.AvailabilityResponse{},
		Ratings:      &adidas.RatingsResponse{},
		Reviews:      &adidas.ReviewsResponse{},
	}
	read("product_LD2425.json", &p.Product)
	read("availability_LD2425.json", p.Availability)
	read("ratings_VD591.json", p.Ratings)
	read("reviews_VD591.json", p.Reviews)
	read("sizetables_LD2425.json", &p.SizeTables)
	return adidas.BuildProduct(p)
}

func TestWriteXLSX(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.xlsx")
	// SAMPLE_XLSX=path writes the file somewhere you can open it.
	if p := os.Getenv("SAMPLE_XLSX"); p != "" {
		path = p
	}
	if err := WriteXLSX(path, []model.Product{sampleProduct(t)}); err != nil {
		t.Fatal(err)
	}

	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	want := []string{"Products", "SizeChart", "SizeChartWide", "Ratings", "Reviews", "Coordinates", "Images", "About"}
	got := f.GetSheetList()
	if len(got) != len(want) {
		t.Fatalf("sheets: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sheet %d = %q, want %q", i, got[i], want[i])
		}
	}

	if v, _ := f.GetCellValue("Products", "A2"); v != "LD2425" {
		t.Errorf("Products!A2 = %q", v)
	}
	rows, _ := f.GetRows("SizeChart")
	if len(rows) != 1+56 { // header + cells
		t.Errorf("SizeChart rows = %d", len(rows))
	}
	rows, _ = f.GetRows("Reviews")
	if len(rows) != 3 {
		t.Errorf("Reviews rows = %d", len(rows))
	}

	// Wide size chart: 4 measurements of 実寸サイズ + 3 of the Bottoms table.
	// The size columns are the union of both tables, smallest first.
	rows, _ = f.GetRows("SizeChartWide")
	if len(rows) != 1+7 {
		t.Fatalf("SizeChartWide rows = %d", len(rows))
	}
	wantHeader := "product_id,product_name,table,measurement,J/2XS,J/XS,J/S,J/M,J/L,J/XL,J/2XL,J/3XL,J/4XL"
	if got := strings.Join(rows[0], ","); got != wantHeader {
		t.Errorf("SizeChartWide header = %s", got)
	}
	// 胸囲 of 実寸サイズ has no J/2XS (empty) and starts at J/XS = 95cm.
	if r := rows[1]; r[3] != "胸囲" || r[4] != "" || r[5] != "95cm" {
		t.Errorf("SizeChartWide first row = %q", r)
	}
	if got := strings.Join(rows[5][:5], ","); got != "LD2425,"+rows[5][1]+",メンズ参考サイズ / Bottoms,ウェスト,63 - 66cm" {
		t.Errorf("SizeChartWide Bottoms row = %q", rows[5])
	}

	header, _ := f.GetRows("Products")
	if header[0][4] != "category" || header[0][5] != "division" || header[1][5] != "ウェア・服" {
		t.Errorf("Products category columns: %q / %q", header[0][4:6], header[1][4:6])
	}
}

func TestSizeLess(t *testing.T) {
	in := []string{"J/L", "foo", "J/XS", "J/2XL", "82", "J/M", "76", "J/S", "XS"}
	sort.SliceStable(in, func(i, j int) bool { return sizeLess(in[i], in[j]) })
	want := "J/XS,J/S,J/M,J/L,J/2XL,XS,76,82,foo" // Japanese sizes, then international
	if got := strings.Join(in, ","); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
