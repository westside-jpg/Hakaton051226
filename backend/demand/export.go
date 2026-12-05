package demand

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// WriteOrderWorkbook creates an order sheet with the proposed quantity and the
// composed factor coefficient/reason used to calculate it.
func WriteOrderWorkbook(output io.Writer, items []Item) error {
	sheet, err := orderSheetXML(items)
	if err != nil {
		return fmt.Errorf("build order worksheet: %w", err)
	}

	archive := zip.NewWriter(output)
	files := []struct {
		name string
		body string
	}{
		{"[Content_Types].xml", contentTypesXML},
		{"_rels/.rels", rootRelationshipsXML},
		{"xl/workbook.xml", workbookXML},
		{"xl/_rels/workbook.xml.rels", workbookRelationshipsXML},
		{"xl/worksheets/sheet1.xml", sheet},
	}
	for _, file := range files {
		writer, err := archive.Create(file.name)
		if err != nil {
			_ = archive.Close()
			return fmt.Errorf("create workbook part %s: %w", file.name, err)
		}
		if _, err := io.WriteString(writer, file.body); err != nil {
			_ = archive.Close()
			return fmt.Errorf("write workbook part %s: %w", file.name, err)
		}
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("finish workbook: %w", err)
	}
	return nil
}

func orderSheetXML(items []Item) (string, error) {
	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sheet.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	sheet.WriteString(`<row r="1">`)
	if err := writeInlineCell(&sheet, "A1", "Номенклатура"); err != nil {
		return "", err
	}
	if err := writeInlineCell(&sheet, "B1", "Количество"); err != nil {
		return "", err
	}
	if err := writeInlineCell(&sheet, "C1", "Почему"); err != nil {
		return "", err
	}
	sheet.WriteString(`</row>`)

	rowNumber := 2
	reasonWritten := false
	for _, item := range items {
		if item.Quantity <= 0 {
			continue
		}
		fmt.Fprintf(&sheet, `<row r="%d">`, rowNumber)
		if err := writeInlineCell(&sheet, fmt.Sprintf("A%d", rowNumber), item.Position); err != nil {
			return "", err
		}
		fmt.Fprintf(&sheet, `<c r="B%d"><v>%d</v></c>`, rowNumber, item.Quantity)
		// The current factor assessment applies to the whole order, so show its
		// explanation once instead of repeating it for every product.
		if !reasonWritten && item.FactorReason != "" {
			if err := writeInlineCell(&sheet, fmt.Sprintf("C%d", rowNumber), item.FactorReason); err != nil {
				return "", err
			}
			reasonWritten = true
		}
		sheet.WriteString(`</row>`)
		rowNumber++
	}
	sheet.WriteString(`</sheetData></worksheet>`)
	return sheet.String(), nil
}

func writeInlineCell(sheet *strings.Builder, reference, value string) error {
	sheet.WriteString(`<c r="`)
	sheet.WriteString(reference)
	sheet.WriteString(`" t="inlineStr"><is><t xml:space="preserve">`)
	if err := xml.EscapeText(sheet, []byte(value)); err != nil {
		return fmt.Errorf("escape cell %s: %w", reference, err)
	}
	sheet.WriteString(`</t></is></c>`)
	return nil
}

const contentTypesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`

const rootRelationshipsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`

const workbookXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
<sheets><sheet name="Заказ" sheetId="1" r:id="rId1"/></sheets>
</workbook>`

const workbookRelationshipsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
</Relationships>`
