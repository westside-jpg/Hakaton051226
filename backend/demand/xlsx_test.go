package demand

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadSecondSheetAndCalculateBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sales.xlsx")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	for name, content := range map[string]string{
		"xl/worksheets/sheet2.xml": `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>date</t></is></c><c r="B1" t="inlineStr"><is><t>DOW</t></is></c><c r="C1" t="inlineStr"><is><t>sku</t></is></c><c r="D1" t="inlineStr"><is><t>qty</t></is></c></row>
<row r="2"><c r="A2"><v>46027</v></c><c r="B2" t="inlineStr"><is><t>ignored</t></is></c><c r="C2" t="inlineStr"><is><t>Ролл</t></is></c><c r="D2"><v>10</v></c></row>
<row r="3"><c r="A3"><v>46034</v></c><c r="B3" t="inlineStr"><is><t>ignored</t></is></c><c r="C3" t="inlineStr"><is><t>Ролл</t></is></c><c r="D3"><v>14</v></c></row>
<row r="4"><c r="A4"><v>46028</v></c><c r="C4" t="inlineStr"><is><t>Ролл</t></is></c><c r="D4"><v>99</v></c></row>
</sheetData></worksheet>`,
	} {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	sales, err := ReadSecondSheet(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sales) != 3 {
		t.Fatalf("got %d sales, want 3", len(sales))
	}
	// 2026-01-05 is a Monday. The Monday rows have quantities 10 and 14;
	// Tuesday's 99 must not affect the baseline.
	got := CalculateBaseline(sales, time.Date(2026, 1, 19, 0, 0, 0, 0, time.UTC), 0)
	if len(got) != 1 {
		t.Fatalf("got %d baselines, want 1", len(got))
	}
	if got[0].Quantity != 12 || got[0].Observations != 2 {
		t.Fatalf("got quantity %.2f from %d observations, want 12 from 2", got[0].Quantity, got[0].Observations)
	}
	profile := CalculateWeekdayBaselines(sales, time.Time{}, 0)
	if len(profile) != 2 {
		t.Fatalf("got %d weekday baselines, want Monday and Tuesday", len(profile))
	}
	if profile[0].Weekday != time.Monday || profile[0].Quantity != 12 || profile[1].Weekday != time.Tuesday || profile[1].Quantity != 99 {
		t.Fatalf("unexpected weekday profile: %+v", profile)
	}
}

// Set SALES_XLSX and TARGET_DATE to inspect a real workbook from the command line.
// Example: SALES_XLSX=/path/to/sales.xlsx TARGET_DATE=2027-01-01 go test ./demand -run TestRealWorkbook -v
func TestRealWorkbook(t *testing.T) {
	path := os.Getenv("SALES_XLSX")
	if path == "" {
		t.Skip("set SALES_XLSX to check a real workbook")
	}
	targetText := os.Getenv("TARGET_DATE")
	if targetText == "" {
		t.Fatal("set TARGET_DATE in YYYY-MM-DD format")
	}
	target, err := time.Parse("2006-01-02", strings.TrimSpace(targetText))
	if err != nil {
		t.Fatalf("invalid TARGET_DATE: %v", err)
	}
	sales, err := ReadSecondSheet(path)
	if err != nil {
		t.Fatal(err)
	}
	baselines := CalculateWeekdayBaselines(sales, target, 0)
	if len(baselines) == 0 {
		t.Fatalf("no matching weekday history before %s", target.Format("2006-01-02"))
	}
	weekdays := map[time.Weekday]int{}
	for _, b := range baselines {
		weekdays[b.Weekday]++
	}
	t.Logf("calculated %d SKU/weekday baselines across %d weekdays", len(baselines), len(weekdays))
	for _, b := range baselines {
		t.Logf("%s / %s: %.2f (n=%d, %s..%s)", b.SKU, b.Weekday, b.Quantity, b.Observations, b.HistoryFrom.Format("2006-01-02"), b.HistoryThrough.Format("2006-01-02"))
	}
}
