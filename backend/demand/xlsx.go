// Package demand reads the sales workbook and builds a simple weekday baseline.
package demand

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const sheetPath = "xl/worksheets/sheet2.xml"
const firstSheetPath = "xl/worksheets/sheet1.xml"

// Sale is one SKU/day observation from the workbook.
type Sale struct {
	Date time.Time
	SKU  string
	Qty  float64
}

// Baseline is the historical mean for a SKU on the requested weekday.
type Baseline struct {
	SKU            string       `json:"sku"`
	Weekday        time.Weekday `json:"weekday"`
	Quantity       float64      `json:"quantity"`
	Observations   int          `json:"observations"`
	HistoryFrom    time.Time    `json:"history_from"`
	HistoryThrough time.Time    `json:"history_through"`
}

type cell struct {
	Ref  string `xml:"r,attr"`
	Type string `xml:"t,attr"`
	V    string `xml:"v"`
	Text string `xml:"is>t"`
}
type row struct {
	Cells []cell `xml:"c"`
}
type sheet struct {
	Rows []row `xml:"sheetData>row"`
}

// ReadSecondSheet parses date, sku and qty columns from the workbook's second sheet.
// It deliberately ignores any DOW column and derives weekdays from date.
func ReadSecondSheet(path string) ([]Sale, error) {
	if strings.ToLower(filepath.Ext(path)) != ".xlsx" {
		return nil, errors.New("expected an .xlsx file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return ReadSecondSheetFromReader(f, info.Size())
}

// ReadSecondSheetFromReader parses the second worksheet from an xlsx zip stream.
// It supports multipart uploads without first writing the workbook to disk.
func ReadSecondSheetFromReader(reader io.ReaderAt, size int64) ([]Sale, error) {
	return readSheetFromReader(reader, size, sheetPath)
}

// ReadFirstSheetFromReader parses date, sku and qty columns from the first worksheet.
func ReadFirstSheetFromReader(reader io.ReaderAt, size int64) ([]Sale, error) {
	return readSheetFromReader(reader, size, firstSheetPath)
}

func readSheetFromReader(reader io.ReaderAt, size int64, path string) ([]Sale, error) {
	z, err := zip.NewReader(reader, size)
	if err != nil {
		return nil, err
	}
	var f *zip.File
	for _, candidate := range z.File {
		if candidate.Name == path {
			f = candidate
			break
		}
	}
	if f == nil {
		return nil, fmt.Errorf("worksheet %s not found", path)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var s sheet
	if err := xml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse worksheet: %w", err)
	}
	if len(s.Rows) == 0 {
		return nil, errors.New("worksheet is empty")
	}
	indices := map[string]int{}
	for _, c := range s.Rows[0].Cells {
		indices[strings.ToLower(strings.TrimSpace(cellValue(c)))] = columnIndex(c.Ref)
	}
	for _, name := range []string{"date", "sku", "qty"} {
		if _, ok := indices[name]; !ok {
			return nil, fmt.Errorf("required column %q not found", name)
		}
	}
	var sales []Sale
	for rowNum, rr := range s.Rows[1:] {
		values := make(map[int]cell, len(rr.Cells))
		for _, c := range rr.Cells {
			values[columnIndex(c.Ref)] = c
		}
		dateCell, ok := values[indices["date"]]
		if !ok {
			continue
		}
		d, err := parseDate(cellValue(dateCell))
		if err != nil {
			return nil, fmt.Errorf("row %d date: %w", rowNum+2, err)
		}
		sku := strings.TrimSpace(cellValue(values[indices["sku"]]))
		if sku == "" {
			continue
		}
		qty, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(cellValue(values[indices["qty"]])), ",", "."), 64)
		if err != nil {
			return nil, fmt.Errorf("row %d qty: %w", rowNum+2, err)
		}
		sales = append(sales, Sale{Date: d, SKU: sku, Qty: qty})
	}
	return sales, nil
}

// CalculateBaseline averages matching weekdays strictly before target. The optional
// lookback limits history; zero uses all available history. Quantities remain fractional
// so the caller can apply ordering/pack-size rules separately.
func CalculateBaseline(sales []Sale, target time.Time, lookback time.Duration) []Baseline {
	matchingWeekday := make([]Sale, 0)
	for _, s := range sales {
		if day(s.Date).Before(day(target)) && s.Date.Weekday() == target.Weekday() {
			matchingWeekday = append(matchingWeekday, s)
		}
	}
	return CalculateWeekdayBaselines(matchingWeekday, target, lookback)
}

// CalculateWeekdayBaselines calculates a SKU baseline for every weekday represented
// in the sales history. With target set, only observations before that date are used.
// The optional lookback limits history; zero uses all available history.
func CalculateWeekdayBaselines(sales []Sale, target time.Time, lookback time.Duration) []Baseline {
	type key struct {
		sku     string
		weekday time.Weekday
	}
	type aggregate struct {
		sum           float64
		count         int
		from, through time.Time
	}
	aggregates := map[key]aggregate{}
	anchor := target
	if anchor.IsZero() {
		for _, s := range sales {
			if anchor.IsZero() || s.Date.After(anchor) {
				anchor = s.Date
			}
		}
	}
	for _, s := range sales {
		if !target.IsZero() && !day(s.Date).Before(day(target)) {
			continue
		}
		if lookback > 0 && s.Date.Before(anchor.Add(-lookback)) {
			continue
		}
		k := key{s.SKU, s.Date.Weekday()}
		a := aggregates[k]
		a.sum += s.Qty
		a.count++
		if a.from.IsZero() || s.Date.Before(a.from) {
			a.from = day(s.Date)
		}
		if a.through.IsZero() || s.Date.After(a.through) {
			a.through = day(s.Date)
		}
		aggregates[k] = a
	}
	keys := make([]key, 0, len(aggregates))
	for k := range aggregates {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && (keys[j].sku < keys[j-1].sku || (keys[j].sku == keys[j-1].sku && keys[j].weekday < keys[j-1].weekday)); j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	result := make([]Baseline, 0, len(keys))
	for _, k := range keys {
		a := aggregates[k]
		result = append(result, Baseline{SKU: k.sku, Weekday: k.weekday, Quantity: math.Round(a.sum/float64(a.count)*100) / 100, Observations: a.count, HistoryFrom: a.from, HistoryThrough: a.through})
	}
	return result
}

func cellValue(c cell) string {
	if c.Type == "inlineStr" {
		return c.Text
	}
	return c.V
}
func columnIndex(ref string) int {
	n := 0
	for _, ch := range ref {
		if ch >= 'A' && ch <= 'Z' {
			n = n*26 + int(ch-'A'+1)
		} else if ch >= 'a' && ch <= 'z' {
			n = n*26 + int(ch-'a'+1)
		} else {
			break
		}
	}
	return n - 1
}
func parseDate(v string) (time.Time, error) {
	if serial, err := strconv.ParseFloat(v, 64); err == nil {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(time.Duration(serial * float64(24*time.Hour))), nil
	}
	for _, layout := range []string{"2006-01-02", "02.01.2006", "2006-01-02T15:04:05"} {
		if d, err := time.Parse(layout, v); err == nil {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported date %q", v)
}
func day(d time.Time) time.Time {
	y, m, dd := d.Date()
	return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
}
func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
