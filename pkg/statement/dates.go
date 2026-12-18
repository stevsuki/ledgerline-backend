package statement

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// dateParts: the three numbers of a printed date before anyone decides which is the day.
type dateParts struct {
	first, second int
	year          int // 0 when the statement printed none
	isISO         bool
	hour, minute  int
}

var (
	isoDate     = regexp.MustCompile(`^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
	slashDate   = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})(?:[-/.](\d{4}|\d{2}))?(?:\D|$)`)
	namedDate   = regexp.MustCompile(`^(\d{1,2})[-\s]+([A-Za-z]{3,9})\.?,?(?:[-\s]+(\d{4}|\d{2}))?(?:\D|$)`)
	clockOfDay  = regexp.MustCompile(`[T\s](\d{1,2})[:.](\d{2})(?:[:.]\d{2})?`)
	periodDates = regexp.MustCompile(`\d{1,2}[-/]\d{1,2}[-/]\d{4}|\d{4}-\d{2}-\d{2}`)
)

// monthNames by their first three letters, Indonesian and English.
var monthNames = map[string]int{
	"jan": 1, "feb": 2, "peb": 2, "mar": 3, "apr": 4, "mei": 5, "may": 5, "jun": 6, "jul": 7,
	"agu": 8, "ags": 8, "agt": 8, "aug": 8, "sep": 9, "okt": 10, "oct": 10, "nov": 11, "nop": 11, "des": 12, "dec": 12,
}

const twoDigitCentury = 2000

func splitDate(cell string) (dateParts, bool) {
	cell = strings.TrimSpace(cell)
	parts := dateParts{}

	switch {
	case isoDate.MatchString(cell):
		m := isoDate.FindStringSubmatch(cell)
		parts = dateParts{year: number(m[1]), second: number(m[2]), first: number(m[3]), isISO: true}
	case slashDate.MatchString(cell):
		m := slashDate.FindStringSubmatch(cell)
		parts = dateParts{first: number(m[1]), second: number(m[2]), year: fullYear(m[3])}
	case namedDate.MatchString(cell):
		m := namedDate.FindStringSubmatch(cell)
		month, known := monthNames[strings.ToLower(m[2][:3])]
		if !known {
			return parts, false
		}
		// A named month leaves nothing to disagree about, so it reads like an ISO date.
		parts = dateParts{first: number(m[1]), second: month, year: fullYear(m[3]), isISO: true}
	default:
		return parts, false
	}

	if m := clockOfDay.FindStringSubmatch(cell); m != nil {
		if hour, minute := number(m[1]), number(m[2]); hour < 24 && minute < 60 {
			parts.hour, parts.minute = hour, minute
		}
	}
	return parts, parts.first > 0 && parts.second > 0 && parts.first <= 31 && parts.second <= 31
}

func number(text string) int {
	n, _ := strconv.Atoi(text)
	return n
}

func fullYear(text string) int {
	year := number(text)
	if len(text) == 2 {
		return twoDigitCentury + year
	}
	return year
}

type dateReader struct {
	monthFirst bool
	end        time.Time
	location   *time.Location
}

// newDateReader decides day-first or month-first once, from the whole column: 08/27 settles it.
func newDateReader(body []record, column int, end time.Time, location *time.Location) dateReader {
	reader := dateReader{end: end, location: location}
	for _, rec := range body {
		if column == None || column >= len(rec.cells) {
			continue
		}
		parts, ok := splitDate(rec.cells[column])
		if !ok || parts.isISO {
			continue
		}
		if parts.first > 12 {
			return reader
		}
		if parts.second > 12 {
			reader.monthFirst = true
		}
	}
	return reader
}

func (r dateReader) read(cell string) (time.Time, bool) {
	parts, ok := splitDate(cell)
	if !ok {
		return time.Time{}, false
	}
	day, month := parts.first, parts.second
	if r.monthFirst && !parts.isISO {
		day, month = month, day
	}

	year := parts.year
	if year == 0 {
		// No year printed: the latest one that does not run past the statement's end.
		year = r.end.Year()
		if time.Date(year, time.Month(month), day, 0, 0, 0, 0, r.location).After(r.end) {
			year--
		}
	}

	date := time.Date(year, time.Month(month), day, parts.hour, parts.minute, 0, 0, r.location)
	if date.Day() != day || int(date.Month()) != month {
		return time.Time{}, false
	}
	return date, true
}

// periodEnd: the last date the title block names ("Periode : 01/12/2025 - 31/12/2025"), else today.
func periodEnd(preamble []record, opts Options) time.Time {
	today := opts.Today.In(opts.Location)
	end := time.Time{}
	for _, rec := range preamble {
		for _, text := range periodDates.FindAllString(strings.Join(rec.cells, " "), -1) {
			parts, ok := splitDate(text)
			if !ok || parts.second > 12 {
				continue
			}
			date := time.Date(parts.year, time.Month(parts.second), parts.first, 23, 59, 0, 0, opts.Location)
			if date.After(end) {
				end = date
			}
		}
	}
	if end.IsZero() {
		return today
	}
	return end
}
