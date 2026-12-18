// Package statement reads a bank or e-wallet CSV export into dated, signed rows.
//
// No two banks agree on a layout, so nothing here is per-bank: columns are
// recognised by what they are called, then by what they hold, and a caller can
// always name them outright through Options.Mapping.
package statement

import (
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// None marks a role no column plays.
const None = -1

// headerScan: how far down a title block may push the header row.
const headerScan = 40

var (
	ErrEmpty    = errors.New("statement: the file has no rows")
	ErrUnmapped = errors.New("statement: the date, description and amount columns could not be told apart")
)

// Mapping names the column each role is read from, by index, None when absent.
type Mapping struct {
	Date        int
	Description int
	Amount      int // one signed column, or an unsigned one beside Direction
	Debit       int
	Credit      int
	Direction   int
	Category    int
}

func emptyMapping() Mapping {
	return Mapping{Date: None, Description: None, Amount: None, Debit: None, Credit: None, Direction: None, Category: None}
}

// Complete: enough to read a row from.
func (m Mapping) Complete() bool {
	return m.Date != None && m.Description != None && (m.Amount != None || m.Debit != None || m.Credit != None)
}

type Options struct {
	// Decimals: how many decimals the currency keeps; amounts come back in its smallest unit.
	Decimals int
	// Today settles the year of a date printed without one.
	Today time.Time
	// Location is the zone the dates are in.
	Location *time.Location
	// Mapping overrides detection when set.
	Mapping *Mapping
	// UnsignedIsIncome: which way a figure runs when the file never says. Money out unless set.
	UnsignedIsIncome bool
}

// Column describes one column for a person choosing what it means.
type Column struct {
	Index  int
	Header string
	Sample string
}

type Row struct {
	Line        int
	Date        time.Time
	Description string
	Category    string
	// Amount: smallest unit, money in positive and money out negative.
	Amount int64
}

// Skipped: a line that was not read, and why; footers and opening balances land here.
type Skipped struct {
	Line   int
	Reason string
}

type Result struct {
	Columns []Column
	Mapping Mapping
	Rows    []Row
	Skipped []Skipped
	// DirectionUnknown: no sign, no debit/credit, nothing said which way any row ran.
	DirectionUnknown bool
}

type record struct {
	line  int
	cells []string
}

// Parse reads content. On ErrUnmapped the result still carries Columns, so the caller can ask.
func Parse(content string, opts Options) (Result, error) {
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	if opts.Today.IsZero() {
		opts.Today = time.Now()
	}

	records := readRecords(content)
	if len(records) == 0 {
		return Result{}, ErrEmpty
	}

	header, mapping := findHeader(records)
	body := records[header+1:]
	result := Result{Columns: columnsOf(records, header), Mapping: mapping}

	if opts.Mapping != nil {
		result.Mapping = *opts.Mapping
	} else {
		result.Mapping = inferFromValues(result.Mapping, body)
	}
	if !result.Mapping.Complete() {
		return result, ErrUnmapped
	}

	preamble := records[:header+1]
	reader := rowReader{
		mapping: result.Mapping,
		opts:    opts,
		dates:   newDateReader(body, result.Mapping.Date, periodEnd(preamble, opts), opts.Location),
	}
	reader.columnIsSigned = anySigned(body, result.Mapping.Amount)
	for _, rec := range body {
		row, reason := reader.read(rec)
		if reason != "" {
			result.Skipped = append(result.Skipped, Skipped{Line: rec.line, Reason: reason})
			continue
		}
		result.Rows = append(result.Rows, row)
	}
	result.DirectionUnknown = len(result.Rows) > 0 && !reader.sawDirection
	return result, nil
}

/* ── reading the file ──────────────────────────────────────────────────── */

func readRecords(content string) []record {
	content = strings.TrimPrefix(content, "\ufeff")
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = sniffDelimiter(content)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = true

	var records []record
	for {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return records
		}
		if err != nil {
			continue
		}
		line, _ := reader.FieldPos(0)
		for i := range cells {
			cells[i] = cleanCell(cells[i])
		}
		if strings.Join(cells, "") != "" {
			records = append(records, record{line: line, cells: cells})
		}
	}
}

// cleanCell drops the apostrophe some banks put before a value to stop Excel reformatting it.
func cleanCell(cell string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(cell), "'"))
}

// sniffDelimiter: the separator that splits the most lines, commas on a tie.
func sniffDelimiter(content string) rune {
	best, bestLines := ',', 0
	for _, candidate := range []rune{',', ';', '\t', '|'} {
		lines := 0
		for i, line := range strings.SplitN(content, "\n", headerScan*2) {
			if i == headerScan*2-1 {
				break
			}
			if strings.Count(line, string(candidate)) >= 2 {
				lines++
			}
		}
		if lines > bestLines {
			best, bestLines = candidate, lines
		}
	}
	return best
}

func columnsOf(records []record, header int) []Column {
	width := 0
	for _, rec := range records {
		width = max(width, len(rec.cells))
	}

	columns := make([]Column, 0, width)
	for i := range width {
		column := Column{Index: i}
		if header >= 0 && i < len(records[header].cells) {
			column.Header = records[header].cells[i]
		}
		for _, rec := range records[header+1:] {
			if i < len(rec.cells) && rec.cells[i] != "" {
				column.Sample = rec.cells[i]
				break
			}
		}
		columns = append(columns, column)
	}
	return columns
}

/* ── telling the columns apart ─────────────────────────────────────────── */

type role int

const (
	roleNone role = iota
	roleBalance
	roleDate
	roleDirection
	roleDebit
	roleCredit
	roleAmount
	roleCategory
	roleDescription
)

// roleWords, in the order they are tried: "Tanggal Transaksi" is a date before it is a description.
var roleWords = []struct {
	role  role
	words []string
}{
	{roleBalance, []string{"saldo", "balance"}},
	{roleDate, []string{"tanggal", "tgl", "date", "waktu"}},
	{roleDirection, []string{"jenis", "tipe", "type", "d/k", "db/cr", "cr/db", "dr/cr", "debit/kredit", "debit/credit", "dc"}},
	{roleDebit, []string{"debit", "debet", "db", "keluar", "pengeluaran", "withdrawal", "withdrawals", "paid out", "money out"}},
	{roleCredit, []string{"kredit", "credit", "cr", "masuk", "pemasukan", "deposit", "deposits", "paid in", "money in"}},
	{roleAmount, []string{"jumlah", "nominal", "amount", "mutasi", "nilai"}},
	{roleCategory, []string{"kategori", "category"}},
	{roleDescription, []string{
		"keterangan", "deskripsi", "uraian", "description", "details", "detail", "remark", "remarks",
		"merchant", "narasi", "narration", "payee", "name", "nama", "transaksi", "transaction", "catatan", "note", "memo", "berita",
	}},
}

// roleOf matches whole words, so "Cabang" is not a category and "Update" is not a date.
func roleOf(header string) role {
	name := " " + strings.Join(strings.FieldsFunc(strings.ToLower(header), func(r rune) bool {
		return r == ' ' || r == '_' || r == '(' || r == ')' || r == '.' || r == ':'
	}), " ") + " "
	for _, entry := range roleWords {
		for _, word := range entry.words {
			if strings.Contains(name, " "+word+" ") {
				return entry.role
			}
		}
	}
	return roleNone
}

// findHeader answers -1 when no row names a date and a figure; the columns are then told by value.
func findHeader(records []record) (int, Mapping) {
	for i, rec := range records {
		if i >= headerScan {
			break
		}
		if mapping, ok := mapHeader(rec.cells); ok {
			return i, mapping
		}
	}
	return -1, emptyMapping()
}

func mapHeader(cells []string) (Mapping, bool) {
	mapping := emptyMapping()
	slots := map[role]*int{
		roleDate: &mapping.Date, roleDescription: &mapping.Description, roleAmount: &mapping.Amount,
		roleDebit: &mapping.Debit, roleCredit: &mapping.Credit, roleDirection: &mapping.Direction,
		roleCategory: &mapping.Category,
	}

	named := 0
	for i, cell := range cells {
		found := roleOf(cell)
		if found == roleNone {
			continue
		}
		named++
		if slot := slots[found]; slot != nil && *slot == None {
			*slot = i
		}
	}
	hasFigure := mapping.Amount != None || mapping.Debit != None || mapping.Credit != None
	return mapping, named >= 2 && mapping.Date != None && hasFigure
}

// inferFromValues fills the roles the header left open from what the columns hold.
func inferFromValues(mapping Mapping, body []record) Mapping {
	width := 0
	for _, rec := range body {
		width = max(width, len(rec.cells))
	}
	taken := func(i int) bool {
		return i == mapping.Date || i == mapping.Description || i == mapping.Amount ||
			i == mapping.Debit || i == mapping.Credit || i == mapping.Category
	}

	if mapping.Date == None {
		mapping.Date = firstColumn(width, func(i int) bool { return share(body, i, looksLikeDate) > mostly })
	}
	if mapping.Amount == None && mapping.Debit == None && mapping.Credit == None {
		mapping.Amount = firstColumn(width, func(i int) bool {
			return !taken(i) && share(body, i, looksLikeMoney) > mostly
		})
	}
	if mapping.Description == None {
		mapping.Description = longestColumn(body, width, taken)
	}

	// BCA prints DB/CR in a column of its own with no name above it, and a
	// "type" column may hold anything, so a direction is believed on its values.
	if mapping.Direction != None && share(body, mapping.Direction, looksLikeDirection) <= mostly {
		mapping.Direction = None
	}
	if mapping.Direction == None && mapping.Amount != None {
		mapping.Direction = firstColumn(width, func(i int) bool {
			return !taken(i) && share(body, i, looksLikeDirection) > mostly
		})
	}
	return mapping
}

// mostly: a column plays a role when more than this share of its filled cells do.
const mostly = 0.6

func firstColumn(width int, matches func(int) bool) int {
	for i := range width {
		if matches(i) {
			return i
		}
	}
	return None
}

func longestColumn(body []record, width int, taken func(int) bool) int {
	best, bestLength := None, 0
	for i := range width {
		if taken(i) || share(body, i, looksLikeMoney) > mostly {
			continue
		}
		length := 0
		for _, rec := range body {
			if i < len(rec.cells) {
				length += len(rec.cells[i])
			}
		}
		if length > bestLength {
			best, bestLength = i, length
		}
	}
	return best
}

func share(body []record, column int, matches func(string) bool) float64 {
	filled, matched := 0, 0
	for _, rec := range body {
		if column >= len(rec.cells) || rec.cells[column] == "" {
			continue
		}
		filled++
		if matches(rec.cells[column]) {
			matched++
		}
	}
	if filled == 0 {
		return 0
	}
	return float64(matched) / float64(filled)
}

func looksLikeDate(cell string) bool {
	_, ok := splitDate(cell)
	return ok
}

func looksLikeMoney(cell string) bool {
	_, _, ok := ParseAmount(cell, 0)
	return ok
}

func looksLikeDirection(cell string) bool { return directionOf(cell) != 0 }

/* ── reading a row ─────────────────────────────────────────────────────── */

type rowReader struct {
	mapping Mapping
	opts    Options
	dates   dateReader
	// columnIsSigned: some figure in the amount column carries a sign, so a bare one means money in.
	columnIsSigned bool
	sawDirection   bool
}

func anySigned(body []record, column int) bool {
	return column != None && share(body, column, func(cell string) bool {
		_, signed, ok := ParseAmount(cell, 0)
		return ok && signed
	}) > 0
}

func (r *rowReader) read(rec record) (Row, string) {
	cell := func(i int) string {
		if i == None || i >= len(rec.cells) {
			return ""
		}
		return rec.cells[i]
	}

	date, ok := r.dates.read(cell(r.mapping.Date))
	if !ok {
		return Row{}, "no date on this line"
	}
	amount, ok := r.amount(cell)
	if !ok {
		return Row{}, "no amount on this line"
	}
	if amount == 0 {
		return Row{}, "the amount is zero"
	}
	return Row{
		Line:        rec.line,
		Date:        date,
		Description: strings.Join(strings.Fields(cell(r.mapping.Description)), " "),
		Category:    cell(r.mapping.Category),
		Amount:      amount,
	}, ""
}

func (r *rowReader) amount(cell func(int) string) (int64, bool) {
	if r.mapping.Debit != None || r.mapping.Credit != None {
		out, _, hasOut := ParseAmount(cell(r.mapping.Debit), r.opts.Decimals)
		in, _, hasIn := ParseAmount(cell(r.mapping.Credit), r.opts.Decimals)
		if hasOut || hasIn {
			r.sawDirection = true
			return magnitude(in) - magnitude(out), true
		}
		if r.mapping.Amount == None {
			return 0, false
		}
	}

	value, signed, ok := ParseAmount(cell(r.mapping.Amount), r.opts.Decimals)
	if !ok {
		return 0, false
	}
	if direction := directionOf(cell(r.mapping.Direction)); direction != 0 {
		r.sawDirection = true
		return magnitude(value) * int64(direction), true
	}
	if signed {
		r.sawDirection = true
		return value, true
	}
	if r.opts.UnsignedIsIncome || r.columnIsSigned {
		return value, true
	}
	return -value, true
}

func magnitude(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

var directions = map[string]int{
	"db": -1, "d": -1, "dr": -1, "debit": -1, "debet": -1, "out": -1, "keluar": -1, "expense": -1, "pengeluaran": -1, "money out": -1,
	"cr": 1, "c": 1, "k": 1, "kredit": 1, "credit": 1, "in": 1, "masuk": 1, "income": 1, "pemasukan": 1, "money in": 1,
}

func directionOf(cell string) int { return directions[strings.ToLower(strings.TrimSpace(cell))] }

/* ── amounts ───────────────────────────────────────────────────────────── */

var (
	currencyMark  = regexp.MustCompile(`(?i)^(rp\.?|idr|usd|sgd|s\$|\$)\s*|\s*(idr|usd|sgd)$`)
	directionMark = regexp.MustCompile(`(?i)\s*(db|dr|cr|d|k|c)\.?$`)
	figureShape   = regexp.MustCompile(`^\d[\d.,\s]*$`)
)

// ParseAmount reads a printed figure into its smallest unit; signed says whether it carried a direction.
//
// "1.234.567", "1,234,567.00" and "1.234.567,00" are the same money. Whichever
// separator comes last is the decimal one when both appear; alone, it groups
// thousands only when exactly three digits follow it.
func ParseAmount(text string, decimals int) (amount int64, signed, ok bool) {
	body := strings.TrimSpace(text)
	if body == "" {
		return 0, false, false
	}

	sign := int64(1)
	if strings.HasPrefix(body, "(") && strings.HasSuffix(body, ")") {
		sign, signed, body = -1, true, strings.TrimSpace(body[1:len(body)-1])
	}
	if mark := directionMark.FindStringSubmatch(body); mark != nil {
		sign, signed = int64(directionOf(mark[1])), true
		body = strings.TrimSpace(strings.TrimSuffix(body, mark[0]))
	}

	body, sign, signed = takeSign(body, sign, signed)
	body = strings.TrimSpace(currencyMark.ReplaceAllString(body, ""))
	body, sign, signed = takeSign(body, sign, signed)
	if !figureShape.MatchString(body) {
		return 0, false, false
	}

	units, fraction := splitFigure(strings.Join(strings.Fields(body), ""))
	value, err := strconv.ParseInt(units, 10, 64)
	if err != nil {
		return 0, false, false
	}
	const mostDigits = 1_000_000_000_000_000
	if value > mostDigits {
		return 0, false, false
	}

	for i := range decimals {
		digit := int64(0)
		if i < len(fraction) {
			digit = int64(fraction[i] - '0')
		}
		value = value*10 + digit
	}
	if len(fraction) > decimals && fraction[decimals] >= '5' {
		value++
	}
	return sign * value, signed, true
}

func takeSign(body string, sign int64, signed bool) (string, int64, bool) {
	switch {
	case strings.HasPrefix(body, "-"):
		return strings.TrimSpace(body[1:]), -1, true
	case strings.HasPrefix(body, "−"):
		return strings.TrimSpace(strings.TrimPrefix(body, "−")), -1, true
	case strings.HasPrefix(body, "+"):
		return strings.TrimSpace(body[1:]), 1, true
	case strings.HasSuffix(body, "-"):
		return strings.TrimSpace(body[:len(body)-1]), -1, true
	}
	return body, sign, signed
}

// splitFigure separates whole units from decimals and drops the grouping marks.
func splitFigure(body string) (units, fraction string) {
	digits := func(s string) string { return strings.NewReplacer(".", "", ",", "").Replace(s) }

	last := strings.LastIndexAny(body, ".,")
	if last == -1 {
		return body, ""
	}
	mark := body[last : last+1]
	other := strings.Trim(".,", mark)
	tail := body[last+1:]

	hasBoth := strings.Contains(body, other)
	isGrouping := strings.Count(body, mark) > 1 || (!hasBoth && len(tail) == 3)
	if isGrouping {
		return digits(body), ""
	}
	return digits(body[:last]), tail
}
