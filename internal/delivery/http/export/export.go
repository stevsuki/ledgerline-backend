// Package export writes a ledger as a file: CSV, an Excel workbook, or a printable PDF.
package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"codeberg.org/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"

	"github.com/stevensuki/ledgerline-backend/internal/domain"
)

// Writer takes rows as they are read; nothing is guaranteed on the wire until Close.
type Writer interface {
	Write(rows []domain.Transaction) error
	Close() error
}

// Period is what the file says it covers; a nil side is open.
type Period struct {
	From *time.Time
	To   *time.Time
}

func (p Period) String() string {
	day := func(t *time.Time) string { return t.In(domain.HomeLocation).Format(time.DateOnly) }
	switch {
	case p.From != nil && p.To != nil:
		return day(p.From) + " to " + day(p.To)
	case p.From != nil:
		return "From " + day(p.From)
	case p.To != nil:
		return "Up to " + day(p.To)
	default:
		return "All dates"
	}
}

var contentTypes = map[domain.ExportFormat]string{
	domain.ExportFormatCSV:  "text/csv; charset=utf-8",
	domain.ExportFormatXLSX: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	domain.ExportFormatPDF:  "application/pdf",
}

func ContentType(format domain.ExportFormat) string { return contentTypes[format] }

func Filename(format domain.ExportFormat, now time.Time) string {
	return fmt.Sprintf("transactions_%s.%s", now.In(domain.HomeLocation).Format(time.DateOnly), format)
}

func New(format domain.ExportFormat, out io.Writer, period Period) (Writer, error) {
	switch format {
	case domain.ExportFormatCSV:
		return newCSV(out)
	case domain.ExportFormatXLSX:
		return newXLSX(out)
	case domain.ExportFormatPDF:
		return newPDF(out, period), nil
	}
	return nil, fmt.Errorf("export: unknown format %q", format)
}

var header = []string{"date", "time", "name", "note", "category", "wallet", "type", "amount", "currency"}

// safeText stops a spreadsheet running a name or note as a formula; an import strips the mark again.
func safeText(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

// decimalOf writes smallest units as a plain number: -25000 in rupiah, -12.50 in dollars.
func decimalOf(amount int64, currency domain.Currency) string {
	decimals := currency.Decimals()
	if decimals == 0 {
		return fmt.Sprintf("%d", amount)
	}
	sign := ""
	if amount < 0 {
		sign, amount = "-", -amount
	}
	scale := int64(1)
	for range decimals {
		scale *= 10
	}
	return fmt.Sprintf("%s%d.%0*d", sign, amount/scale, decimals, amount%scale)
}

/* ── CSV ───────────────────────────────────────────────────────────────── */

type csvWriter struct{ out *csv.Writer }

func newCSV(out io.Writer) (*csvWriter, error) {
	// The mark is what makes Excel read the file as UTF-8.
	if _, err := io.WriteString(out, "\ufeff"); err != nil {
		return nil, err
	}
	writer := csv.NewWriter(out)
	return &csvWriter{out: writer}, writer.Write(header)
}

func (w *csvWriter) Write(rows []domain.Transaction) error {
	for _, row := range rows {
		at := row.OccurredAt.In(domain.HomeLocation)
		err := w.out.Write([]string{
			at.Format(time.DateOnly), at.Format("15:04"), safeText(row.Name), safeText(row.Note),
			safeText(row.CategoryName), safeText(row.WalletName), string(row.Type),
			decimalOf(row.Amount, row.Currency), string(row.Currency),
		})
		if err != nil {
			return err
		}
	}
	w.out.Flush()
	return w.out.Error()
}

func (w *csvWriter) Close() error {
	w.out.Flush()
	return w.out.Error()
}

/* ── Excel ─────────────────────────────────────────────────────────────── */

const sheetName = "Transactions"

var columnWidths = []float64{12, 8, 32, 36, 18, 18, 10, 16, 10}

type xlsxWriter struct {
	out    io.Writer
	file   *excelize.File
	sheet  *excelize.StreamWriter
	row    int
	date   int
	whole  int
	cents  int
	header int
}

func newXLSX(out io.Writer) (*xlsxWriter, error) {
	w := &xlsxWriter{out: out, file: excelize.NewFile(), row: 1}
	if err := w.file.SetSheetName("Sheet1", sheetName); err != nil {
		return nil, err
	}

	dateFormat, wholeFormat, centsFormat := "yyyy-mm-dd", "#,##0", "#,##0.00"
	styles := []struct {
		target *int
		style  *excelize.Style
	}{
		{&w.date, &excelize.Style{CustomNumFmt: &dateFormat}},
		{&w.whole, &excelize.Style{CustomNumFmt: &wholeFormat}},
		{&w.cents, &excelize.Style{CustomNumFmt: &centsFormat}},
		{&w.header, &excelize.Style{Font: &excelize.Font{Bold: true}}},
	}
	for _, entry := range styles {
		id, err := w.file.NewStyle(entry.style)
		if err != nil {
			return nil, err
		}
		*entry.target = id
	}

	var err error
	if w.sheet, err = w.file.NewStreamWriter(sheetName); err != nil {
		return nil, err
	}
	for i, width := range columnWidths {
		if err := w.sheet.SetColWidth(i+1, i+1, width); err != nil {
			return nil, err
		}
	}
	err = w.sheet.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	if err != nil {
		return nil, err
	}

	cells := make([]any, 0, len(header))
	for _, name := range header {
		cells = append(cells, excelize.Cell{StyleID: w.header, Value: name})
	}
	return w, w.next(cells)
}

func (w *xlsxWriter) next(cells []any) error {
	cell, err := excelize.CoordinatesToCellName(1, w.row)
	if err != nil {
		return err
	}
	w.row++
	return w.sheet.SetRow(cell, cells)
}

func (w *xlsxWriter) Write(rows []domain.Transaction) error {
	for _, row := range rows {
		at := row.OccurredAt.In(domain.HomeLocation)
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)

		amount, style := float64(row.Amount), w.whole
		if row.Currency.Decimals() > 0 {
			amount, style = amount/100, w.cents
		}
		// A workbook cell is typed, so text cannot turn into a formula and needs no mark.
		err := w.next([]any{
			excelize.Cell{StyleID: w.date, Value: day},
			at.Format("15:04"), row.Name, row.Note,
			row.CategoryName, row.WalletName, string(row.Type),
			excelize.Cell{StyleID: style, Value: amount},
			string(row.Currency),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *xlsxWriter) Close() error {
	if err := w.sheet.Flush(); err != nil {
		return err
	}
	if _, err := w.file.WriteTo(w.out); err != nil {
		return err
	}
	return w.file.Close()
}

/* ── PDF ───────────────────────────────────────────────────────────────── */

const (
	pdfMargin     = 12.0
	pdfLine       = 6.0
	pdfFont       = "Helvetica"
	pdfBodySize   = 8.5
	pdfFooterSize = 7.5
)

var pdfColumns = []struct {
	title string
	width float64
	align string
}{
	{"Date", 22, "L"}, {"Name", 78, "L"}, {"Note", 70, "L"}, {"Category", 35, "L"}, {"Wallet", 30, "L"}, {"Amount", 38, "R"},
}

type currencyTotals struct{ in, out int64 }

type pdfWriter struct {
	out    io.Writer
	doc    *fpdf.Fpdf
	text   func(string) string
	totals map[domain.Currency]currencyTotals
	rows   int
}

func newPDF(out io.Writer, period Period) *pdfWriter {
	doc := fpdf.New("L", "mm", "A4", "")
	w := &pdfWriter{
		out: out, doc: doc,
		// The built-in fonts cover Latin text; anything outside it prints as a dot.
		text:   doc.UnicodeTranslatorFromDescriptor(""),
		totals: map[domain.Currency]currencyTotals{},
	}

	doc.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	doc.SetAutoPageBreak(true, pdfMargin+pdfLine)
	doc.SetHeaderFuncMode(func() { w.pageHeader(period) }, true)
	doc.SetFooterFunc(func() {
		doc.SetY(-pdfMargin)
		doc.SetFont(pdfFont, "", pdfFooterSize)
		doc.CellFormat(0, pdfLine, fmt.Sprintf("Page %d", doc.PageNo()), "", 0, "R", false, 0, "")
	})
	doc.AddPage()
	return w
}

func (w *pdfWriter) pageHeader(period Period) {
	const titleSize = 14
	w.doc.SetFont(pdfFont, "B", titleSize)
	w.doc.CellFormat(0, pdfLine+2, "Ledgerline transactions", "", 1, "L", false, 0, "")
	w.doc.SetFont(pdfFont, "", pdfBodySize)
	w.doc.CellFormat(0, pdfLine, period.String(), "", 1, "L", false, 0, "")
	w.doc.Ln(2)

	w.doc.SetFont(pdfFont, "B", pdfBodySize)
	for _, column := range pdfColumns {
		w.doc.CellFormat(column.width, pdfLine+1, column.title, "B", 0, column.align, false, 0, "")
	}
	w.doc.Ln(-1)
	w.doc.SetFont(pdfFont, "", pdfBodySize)
}

// fit cuts text to a column rather than let it run into the next one.
func (w *pdfWriter) fit(text string, width float64) string {
	const ellipsis = "..."
	room := width - 2
	translated := w.text(text)
	if w.doc.GetStringWidth(translated) <= room {
		return translated
	}
	// The translated string is one byte per character, so cutting by byte is safe here.
	for translated != "" && w.doc.GetStringWidth(translated+ellipsis) > room {
		translated = translated[:len(translated)-1]
	}
	return translated + ellipsis
}

func (w *pdfWriter) Write(rows []domain.Transaction) error {
	for _, row := range rows {
		money := domain.Money{Amount: row.Amount, Currency: row.Currency}
		cells := []string{
			row.OccurredAt.In(domain.HomeLocation).Format(time.DateOnly),
			row.Name, row.Note, row.CategoryName, row.WalletName, money.String(),
		}
		for i, column := range pdfColumns {
			w.doc.CellFormat(column.width, pdfLine, w.fit(cells[i], column.width), "", 0, column.align, false, 0, "")
		}
		w.doc.Ln(-1)

		total := w.totals[row.Currency]
		if row.Amount > 0 {
			total.in += row.Amount
		} else {
			total.out += row.Amount
		}
		w.totals[row.Currency] = total
		w.rows++
	}
	return w.doc.Error()
}

// Close prints one line of totals per currency, since nothing here converts one into another.
func (w *pdfWriter) Close() error {
	w.doc.Ln(3)
	w.doc.SetFont(pdfFont, "B", pdfBodySize)
	if w.rows == 0 {
		w.doc.CellFormat(0, pdfLine, "No transactions in this period.", "", 1, "L", false, 0, "")
	}

	currencies := make([]string, 0, len(w.totals))
	for currency := range w.totals {
		currencies = append(currencies, string(currency))
	}
	sort.Strings(currencies)
	for _, code := range currencies {
		total := w.totals[domain.Currency(code)]
		money := func(amount int64) string {
			return domain.Money{Amount: amount, Currency: domain.Currency(code)}.String()
		}
		w.doc.CellFormat(0, pdfLine, fmt.Sprintf("%s   in %s   out %s   net %s",
			code, money(total.in), money(total.out), money(total.in+total.out)), "", 1, "R", false, 0, "")
	}
	return w.doc.Output(w.out)
}
