package ask

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DateLayout = "2006-01-02"

const maxRangeDays = 1096

var shortMonths = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}

var longMonths = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

type DateRange struct {
	From time.Time
	To   time.Time
}

func (r DateRange) FromString() string { return r.From.Format(DateLayout) }
func (r DateRange) ToString() string   { return r.To.Format(DateLayout) }

func (r DateRange) Equal(o DateRange) bool {
	return r.From.Equal(o.From) && r.To.Equal(o.To)
}

func (r DateRange) Days() int {
	return int(r.To.Sub(r.From).Hours()/24+0.5) + 1
}

func StartOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func WeekOf(t time.Time) DateRange {
	d := StartOfDay(t)
	start := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	return DateRange{From: start, To: start.AddDate(0, 0, 6)}
}

func MonthOf(t time.Time) DateRange {
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	return DateRange{From: start, To: start.AddDate(0, 1, -1)}
}

func YearOf(t time.Time) DateRange {
	start := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, t.Location())
	return DateRange{From: start, To: time.Date(t.Year(), 12, 31, 0, 0, 0, 0, t.Location())}
}

func DayOf(t time.Time) DateRange {
	d := StartOfDay(t)
	return DateRange{From: d, To: d}
}

func PreviousPeriod(r DateRange) DateRange {
	if r.From.Day() == 1 && r.To.Equal(MonthOf(r.To).To) {
		months := (r.To.Year()-r.From.Year())*12 + int(r.To.Month()-r.From.Month()) + 1
		from := r.From.AddDate(0, -months, 0)
		return DateRange{From: from, To: r.From.AddDate(0, 0, -1)}
	}
	days := r.Days()
	return DateRange{From: r.From.AddDate(0, 0, -days), To: r.From.AddDate(0, 0, -1)}
}

func ParseDate(s string, loc *time.Location) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(DateLayout, s, loc)
	if err != nil || t.Format(DateLayout) != s {
		return time.Time{}, false
	}
	return t, true
}

func DescribePeriod(from, to string, today time.Time) string {
	loc := today.Location()
	f, okF := ParseDate(from, loc)
	t, okT := ParseDate(to, loc)
	if !okF || !okT {
		return ""
	}
	r := DateRange{From: f, To: t}
	day := DayOf(today)
	week := WeekOf(today)
	month := MonthOf(today)
	year := YearOf(today)
	switch {
	case r.Equal(day):
		return "hari ini (" + shortDate(f, true) + ")"
	case r.Equal(DayOf(today.AddDate(0, 0, -1))):
		return "kemarin (" + shortDate(f, true) + ")"
	case r.Equal(week):
		return "minggu ini (" + spanLabel(f, t) + ")"
	case r.Equal(PreviousPeriod(week)):
		return "minggu lalu (" + spanLabel(f, t) + ")"
	case r.Equal(month):
		return "bulan ini (" + longMonths[f.Month()-1] + " " + strconv.Itoa(f.Year()) + ")"
	case r.Equal(PreviousPeriod(month)):
		return "bulan lalu (" + longMonths[f.Month()-1] + " " + strconv.Itoa(f.Year()) + ")"
	case r.Equal(year):
		return "tahun ini (" + strconv.Itoa(f.Year()) + ")"
	case r.Equal(YearOf(today.AddDate(-1, 0, 0))):
		return "tahun lalu (" + strconv.Itoa(f.Year()) + ")"
	case f.Equal(t):
		return DayName(f)
	case r.Equal(MonthOf(f)):
		return longMonths[f.Month()-1] + " " + strconv.Itoa(f.Year())
	case r.To.Equal(day.To) && r.Days() > 1:
		return fmt.Sprintf("%d hari terakhir (%s)", r.Days(), spanLabel(f, t))
	default:
		return spanLabel(f, t)
	}
}

var weekdayNames = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}

func WeekdayName(t time.Time) string { return weekdayNames[t.Weekday()] }

func DayName(t time.Time) string {
	return WeekdayName(t) + ", " + shortDate(t, true)
}

func shortDate(t time.Time, withYear bool) string {
	s := strconv.Itoa(t.Day()) + " " + shortMonths[t.Month()-1]
	if withYear {
		s += " " + strconv.Itoa(t.Year())
	}
	return s
}

func spanLabel(f, t time.Time) string {
	if f.Equal(t) {
		return shortDate(f, true)
	}
	if f.Year() == t.Year() {
		if f.Month() == t.Month() {
			return strconv.Itoa(f.Day()) + "–" + shortDate(t, true)
		}
		return shortDate(f, false) + " – " + shortDate(t, true)
	}
	return shortDate(f, true) + " – " + shortDate(t, true)
}

type periodMatch struct {
	r     DateRange
	start int
	end   int
}

type periodPattern struct {
	re      *regexp.Regexp
	resolve func(m []string, today time.Time) (DateRange, bool)
}

const monthNamePattern = `januari|january|jan|februari|february|feb|maret|march|mar|april|apr|mei|may|juni|june|jun|juli|july|jul|agustus|august|agu|aug|agt|september|sept|sep|oktober|october|okt|oct|november|nov|desember|december|des|dec`

var monthIndex = map[string]time.Month{
	"januari": 1, "january": 1, "jan": 1,
	"februari": 2, "february": 2, "feb": 2,
	"maret": 3, "march": 3, "mar": 3,
	"april": 4, "apr": 4,
	"mei": 5, "may": 5,
	"juni": 6, "june": 6, "jun": 6,
	"juli": 7, "july": 7, "jul": 7,
	"agustus": 8, "august": 8, "agu": 8, "aug": 8, "agt": 8,
	"september": 9, "sept": 9, "sep": 9,
	"oktober": 10, "october": 10, "okt": 10, "oct": 10,
	"november": 11, "nov": 11,
	"desember": 12, "december": 12, "des": 12, "dec": 12,
}

func fixed(fn func(today time.Time) DateRange) func([]string, time.Time) (DateRange, bool) {
	return func(_ []string, today time.Time) (DateRange, bool) { return fn(today), true }
}

func atoiClamp(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || n > 1000 {
		return 0, false
	}
	return n, true
}

var periodPatterns = []periodPattern{
	{regexp.MustCompile(`\b(\d{4})-(\d{1,2})-(\d{1,2})\b`), func(m []string, today time.Time) (DateRange, bool) {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, today.Location())
		if t.Year() != y || int(t.Month()) != mo || t.Day() != d {
			return DateRange{}, false
		}
		return DayOf(t), true
	}},
	{regexp.MustCompile(`\b(?:tanggal|tgl)\.?\s*(\d{1,2})\s*(?:-|–|s/d|sd|sampai|sampe|hingga|to)\s*(?:(?:tanggal|tgl)\.?\s*)?(\d{1,2})\b(?:\s+(` + monthNamePattern + `)\b(?:\s+((?:19|20)\d{2})\b)?)?`), func(m []string, today time.Time) (DateRange, bool) {
		d1, _ := strconv.Atoi(m[1])
		d2, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[4])
		end, ok := resolveDay(d2, int(monthIndex[m[3]]), y, today)
		if !ok || d1 < 1 || d1 > 31 {
			return DateRange{}, false
		}
		month := end.From.Month()
		if d1 > d2 {
			month--
		}
		return DateRange{From: clampDay(end.From.Year(), month, d1, today.Location()), To: end.To}, true
	}},
	{regexp.MustCompile(`\b(?:(?:tanggal|tgl)\.?\s*)?(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}|\d{2}))?\b`), func(m []string, today time.Time) (DateRange, bool) {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		if mo < 1 {
			return DateRange{}, false
		}
		if m[3] != "" && y < 100 {
			y += 2000
		}
		return resolveDay(d, mo, y, today)
	}},
	{regexp.MustCompile(`\b(?:tanggal|tgl)\.?\s*(\d{1,2})\b(?:\s+(` + monthNamePattern + `)\b(?:\s+((?:19|20)\d{2})\b)?)?(?:\s+(?:(?:bulan|bln)\s+(ini|lalu|kemarin|kemaren|sebelumnya)|kemarin|kemaren|kmrn|lalu|yang\s+lalu)\b)?`), func(m []string, today time.Time) (DateRange, bool) {
		d, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[3])
		switch m[4] {
		case "":
			return resolveDay(d, int(monthIndex[m[2]]), y, today)
		case "ini":
			if d < 1 || d > 31 {
				return DateRange{}, false
			}
			return DayOf(clampDay(today.Year(), today.Month(), d, today.Location())), true
		default:
			if d < 1 || d > 31 {
				return DateRange{}, false
			}
			return DayOf(clampDay(today.Year(), today.Month()-1, d, today.Location())), true
		}
	}},
	{regexp.MustCompile(`\b(\d{1,2})\s+(` + monthNamePattern + `)\b(?:\s+((?:19|20)\d{2})\b)?`), func(m []string, today time.Time) (DateRange, bool) {
		d, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[3])
		return resolveDay(d, int(monthIndex[m[2]]), y, today)
	}},
	{regexp.MustCompile(`\b(?:(?:hari|hr)\s+(` + weekdayPattern + `)|(senin|selasa|rabu|kamis|jum['’]?at|jumaat|sabtu|ahad))\b` + weekdayModifier), func(m []string, today time.Time) (DateRange, bool) {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		return weekdayRange(name, m[3], today)
	}},
	{regexp.MustCompile(`\b(?:(last|this|previous|past)\s+)?(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b(?:\s+(last|this|previous|past)\s+week\b)?`), func(m []string, today time.Time) (DateRange, bool) {
		mod := m[1]
		if m[3] != "" {
			mod = m[3] + " week"
		}
		return weekdayRange(m[2], mod, today)
	}},
	{regexp.MustCompile(`\b(?:last|past)\s+(\d{1,3})\s+(days?|weeks?|months?)\b`), func(m []string, today time.Time) (DateRange, bool) {
		n, ok := atoiClamp(m[1])
		if !ok {
			return DateRange{}, false
		}
		return lastN(today, n, m[2][:1]), true
	}},
	{regexp.MustCompile(`\b(\d{1,3})\s+(hari|hr|minggu|pekan|bulan|bln)\s+(?:terakhir|ke\s?belakang|belakangan)\b`), func(m []string, today time.Time) (DateRange, bool) {
		n, ok := atoiClamp(m[1])
		if !ok {
			return DateRange{}, false
		}
		unit := map[string]string{"hari": "d", "hr": "d", "minggu": "w", "pekan": "w", "bulan": "m", "bln": "m"}[m[2]]
		return lastN(today, n, unit), true
	}},
	{regexp.MustCompile(`\b(\d{1,3})\s+(hari|hr|minggu|pekan|bulan|bln|days?|weeks?|months?)\s+(?:yang\s+)?(?:lalu|ago)\b`), func(m []string, today time.Time) (DateRange, bool) {
		n, ok := atoiClamp(m[1])
		if !ok {
			return DateRange{}, false
		}
		switch m[2] {
		case "hari", "hr", "day", "days":
			return DayOf(today.AddDate(0, 0, -n)), true
		case "minggu", "pekan", "week", "weeks":
			return WeekOf(today.AddDate(0, 0, -7*n)), true
		default:
			return MonthOf(time.Date(today.Year(), today.Month()-time.Month(n), 1, 0, 0, 0, 0, today.Location())), true
		}
	}},
	{regexp.MustCompile(`\b(?:seminggu|sepekan)\s+(?:terakhir|ke\s?belakang|belakangan)\b`), fixed(func(t time.Time) DateRange { return lastN(t, 7, "d") })},
	{regexp.MustCompile(`\bsebulan\s+(?:terakhir|ke\s?belakang|belakangan)\b`), fixed(func(t time.Time) DateRange { return lastN(t, 1, "m") })},
	{regexp.MustCompile(`\bsetahun\s+(?:terakhir|ke\s?belakang|belakangan)\b`), fixed(func(t time.Time) DateRange { return lastN(t, 12, "m") })},
	{regexp.MustCompile(`\b(?:seminggu|sepekan)\s+(?:yang\s+)?(?:lalu|kemarin|kemaren|sebelumnya)\b`), fixed(func(t time.Time) DateRange { return PreviousPeriod(WeekOf(t)) })},
	{regexp.MustCompile(`\bsebulan\s+(?:yang\s+)?(?:lalu|kemarin|kemaren|sebelumnya)\b`), fixed(func(t time.Time) DateRange { return PreviousPeriod(MonthOf(t)) })},
	{regexp.MustCompile(`\b(?:seminggu|sepekan)(?:\s+ini)?\b`), fixed(WeekOf)},
	{regexp.MustCompile(`\bsebulan(?:\s+ini)?\b`), fixed(MonthOf)},
	{regexp.MustCompile(`\bsetahun(?:\s+ini)?\b`), fixed(YearOf)},
	{regexp.MustCompile(`\b(?:kemarin\s+lusa|lusa\s+kemarin|day before yesterday)\b`), fixed(func(t time.Time) DateRange { return DayOf(t.AddDate(0, 0, -2)) })},
	{regexp.MustCompile(`\b(?:minggu|pekan)\s+(?:yang\s+)?(?:lalu|kemarin|kemaren|kmrn|sebelumnya)\b|\b(?:last|previous|past)\s+week\b`), fixed(func(t time.Time) DateRange { return PreviousPeriod(WeekOf(t)) })},
	{regexp.MustCompile(`\b(?:minggu|pekan)\s+ini\b|\bthis\s+week\b`), fixed(WeekOf)},
	{regexp.MustCompile(`(?:\b(\d{1,3}|per|tiap|setiap|tiap2|each|beberapa|selama|dalam|sepanjang|akhir|awal)\s+)?\bminggu\b(?:\s+(ini|lalu|kemarin|kemaren|kmrn|sebelumnya|terakhir|depan|belakangan|pertama|mana|yang|paling|ke\S*|ter\S*))?`), func(m []string, today time.Time) (DateRange, bool) {
		if m[1] != "" || m[2] != "" {
			return DateRange{}, false
		}
		return weekdayRange("minggu", "", today)
	}},
	{regexp.MustCompile(`\b(?:bulan|bln)\s+(?:lalu|kemarin|kemaren|sebelumnya)\b|\b(?:last|previous|past)\s+month\b`), fixed(func(t time.Time) DateRange { return PreviousPeriod(MonthOf(t)) })},
	{regexp.MustCompile(`\b(?:bulan|bln)\s+ini\b|\bthis\s+month\b`), fixed(MonthOf)},
	{regexp.MustCompile(`\b(?:tahun|thn)\s+(?:lalu|kemarin|kemaren|sebelumnya)\b|\b(?:last|previous|past)\s+year\b`), fixed(func(t time.Time) DateRange { return YearOf(t.AddDate(-1, 0, 0)) })},
	{regexp.MustCompile(`\b(?:tahun|thn)\s+ini\b|\bthis\s+year\b`), fixed(YearOf)},
	{regexp.MustCompile(`\b(?:hari|hr)\s+ini\b|\btoday\b`), fixed(DayOf)},
	{regexp.MustCompile(`\b(?:kemarin|kemaren|kmrn|kmarin|yesterday)\b`), fixed(func(t time.Time) DateRange { return DayOf(t.AddDate(0, 0, -1)) })},
	{regexp.MustCompile(`\b(?:tahun|thn|year)\s+((?:19|20)\d{2})\b`), func(m []string, today time.Time) (DateRange, bool) {
		y, _ := strconv.Atoi(m[1])
		return YearOf(time.Date(y, 1, 1, 0, 0, 0, 0, today.Location())), true
	}},
	{regexp.MustCompile(`\b(` + monthNamePattern + `)(?:\s+((?:19|20)\d{2}))?\b`), func(m []string, today time.Time) (DateRange, bool) {
		mo, ok := monthIndex[m[1]]
		if !ok {
			return DateRange{}, false
		}
		y := today.Year()
		if m[2] != "" {
			y, _ = strconv.Atoi(m[2])
		} else if mo > today.Month() {
			y--
		}
		return MonthOf(time.Date(y, mo, 1, 0, 0, 0, 0, today.Location())), true
	}},
}

const weekdayPattern = `senin|selasa|rabu|kamis|jum['’]?at|jumaat|sabtu|minggu|ahad`

const weekdayModifier = `(?:\s+(ini|lalu|kemarin|kemaren|kmrn|sebelumnya|yang\s+lalu|(?:minggu|pekan)\s+(?:ini|lalu|kemarin|kemaren|kmrn|sebelumnya|yang\s+lalu))\b)?`

var weekdayIndex = map[string]time.Weekday{
	"minggu": time.Sunday, "ahad": time.Sunday, "sunday": time.Sunday,
	"senin": time.Monday, "monday": time.Monday,
	"selasa": time.Tuesday, "tuesday": time.Tuesday,
	"rabu": time.Wednesday, "wednesday": time.Wednesday,
	"kamis": time.Thursday, "thursday": time.Thursday,
	"jumat": time.Friday, "jumaat": time.Friday, "friday": time.Friday,
	"sabtu": time.Saturday, "saturday": time.Saturday,
}

func weekdayRange(name, modifier string, today time.Time) (DateRange, bool) {
	name = strings.NewReplacer("'", "", "’", "").Replace(name)
	wd, ok := weekdayIndex[name]
	if !ok {
		return DateRange{}, false
	}
	offset := (int(wd) + 6) % 7
	t := StartOfDay(today)
	back := (int(t.Weekday()) - int(wd) + 7) % 7
	fields := strings.Fields(modifier)
	if len(fields) == 0 {
		return DayOf(t.AddDate(0, 0, -back)), true
	}
	first, last := fields[0], fields[len(fields)-1]
	switch {
	case first == "this" || last == "ini":
		return DayOf(WeekOf(t).From.AddDate(0, 0, offset)), true
	case first == "minggu" || first == "pekan" || last == "week":
		return DayOf(PreviousPeriod(WeekOf(t)).From.AddDate(0, 0, offset)), true
	default:
		if back == 0 {
			back = 7
		}
		return DayOf(t.AddDate(0, 0, -back)), true
	}
}

func clampDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	first := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	if last := first.AddDate(0, 1, -1).Day(); day > last {
		day = last
	}
	return first.AddDate(0, 0, day-1)
}

func resolveDay(day, month, year int, today time.Time) (DateRange, bool) {
	if day < 1 || day > 31 || month < 0 || month > 12 {
		return DateRange{}, false
	}
	t := StartOfDay(today)
	loc := t.Location()
	if month == 0 {
		m := t.Month()
		if day > t.Day() {
			m--
		}
		return DayOf(clampDay(t.Year(), m, day, loc)), true
	}
	if year == 0 {
		year = t.Year()
		if clampDay(year, time.Month(month), day, loc).After(t) {
			year--
		}
	}
	return DayOf(clampDay(year, time.Month(month), day, loc)), true
}

func lastN(today time.Time, n int, unit string) DateRange {
	end := StartOfDay(today)
	switch unit {
	case "w":
		return DateRange{From: end.AddDate(0, 0, -7*n+1), To: end}
	case "m":
		return DateRange{From: end.AddDate(0, -n, 1), To: end}
	default:
		return DateRange{From: end.AddDate(0, 0, -n+1), To: end}
	}
}

func findPeriods(text string, today time.Time) ([]periodMatch, string) {
	used := make([]bool, len(text))
	var out []periodMatch
	for _, p := range periodPatterns {
		for _, idx := range p.re.FindAllStringSubmatchIndex(text, -1) {
			overlap := false
			for i := idx[0]; i < idx[1]; i++ {
				if used[i] {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			groups := make([]string, len(idx)/2)
			for g := range groups {
				if idx[2*g] >= 0 {
					groups[g] = text[idx[2*g]:idx[2*g+1]]
				}
			}
			r, ok := p.resolve(groups, today)
			if !ok {
				continue
			}
			for i := idx[0]; i < idx[1]; i++ {
				used[i] = true
			}
			out = append(out, periodMatch{r: r, start: idx[0], end: idx[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	rest := []byte(text)
	for i := range rest {
		if used[i] {
			rest[i] = ' '
		}
	}
	return out, string(rest)
}
