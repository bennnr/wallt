package llm

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type Row struct {
	Date        string
	Description string
	Amount      int64
	Direction   string
	Category    string
	Confidence  float64
}

var (
	isoDateRe      = regexp.MustCompile(`\b(\d{4})[-/](\d{1,2})[-/](\d{1,2})\b`)
	numericDateRe  = regexp.MustCompile(`\b(\d{1,2})[/-](\d{1,2})(?:[/-](\d{2,4}))?\b`)
	dayMonthRe     = regexp.MustCompile(`(?i)\b(\d{1,2})\s+(januari|january|jan|februari|february|feb|maret|march|mar|april|apr|mei|may|juni|june|jun|juli|july|jul|agustus|august|agu|aug|september|sep|oktober|october|okt|oct|november|nov|desember|december|des|dec)(?:\s+(\d{4}))?\b`)
	monthDayRe     = regexp.MustCompile(`(?i)\b(januari|january|jan|februari|february|feb|maret|march|mar|april|apr|mei|may|juni|june|jun|juli|july|jul|agustus|august|agu|aug|september|sep|oktober|october|okt|oct|november|nov|desember|december|des|dec)\s+(\d{1,2})(?:\s+(\d{4}))?\b`)
	dayOfMonthRe   = regexp.MustCompile(`(?i)\btgl\.?\s+(\d{1,2})\b`)
	todayRe        = regexp.MustCompile(`(?i)\bhari\s+ini\b`)
	yesterdayRe    = regexp.MustCompile(`(?i)\bkemarin\b`)
	tomorrowRe     = regexp.MustCompile(`(?i)\bbesok\b`)
	quantityRe     = regexp.MustCompile(`(?i)\b\d{1,2}\s*[xX]\b`)
	amountRe       = regexp.MustCompile(`(?i)(?:rp\.?\s*)?(\d{1,3}(?:[.,]\d{3})+(?:[.,]\d+)?|\d+(?:[.,]\d+)?)\s*(jt|juta|rb|ribu|k)?\b`)
	amountSuffix   = regexp.MustCompile(`(?i)\s*(jt|juta|rb|ribu|k)$`)
	nonDigits      = regexp.MustCompile(`[^0-9]`)
	spacesRe       = regexp.MustCompile(`\s+`)
	bulletPrefix   = regexp.MustCompile(`^\s*[-*•]+\s*`)
	incomeWords    = []string{"gaji", "salary", "payroll", "lembur", "sppd", "bonus", "thr", "tunjangan", "pemasukan", "pendapatan", "terima", "diterima", "masuk", "refund", "cashback", "dividen", "bunga bank"}
	transferIn     = []string{"transfer masuk", "transferan masuk", "uang masuk", "masuk transfer", "terima transfer"}
	incomeFallback = "Income Etc"
)

func parseAmountParts(num, multiplier string) (int64, error) {
	num = strings.TrimSpace(num)
	multiplier = strings.ToLower(strings.TrimSpace(multiplier))
	if num == "" {
		return 0, errors.New("empty amount")
	}
	if multiplier == "" {
		digits := nonDigits.ReplaceAllString(num, "")
		if digits == "" {
			return 0, errors.New("no digits")
		}
		v, err := strconv.ParseInt(digits, 10, 64)
		if err != nil || v <= 0 || v > 1_000_000_000_000_000 {
			return 0, errors.New("amount out of range")
		}
		return v, nil
	}
	clean := num
	if multiplier == "rb" || multiplier == "ribu" || multiplier == "k" {
		multiplier = "1e3"
	} else {
		multiplier = "1e6"
	}
	if strings.Contains(clean, ",") && strings.Contains(clean, ".") {
		clean = strings.ReplaceAll(clean, ".", "")
		clean = strings.ReplaceAll(clean, ",", ".")
	} else if strings.Contains(clean, ",") {
		clean = strings.ReplaceAll(clean, ",", ".")
	}
	base, err := strconv.ParseFloat(clean, 64)
	if err != nil {
		return 0, err
	}
	mult, _ := strconv.ParseFloat(multiplier, 64)
	v := math.Round(base * mult)
	if v <= 0 || v > 1_000_000_000_000_000 {
		return 0, errors.New("amount out of range")
	}
	return int64(v), nil
}

func ParseAmountString(s string) (int64, error) {
	clean := strings.ToLower(strings.TrimSpace(s))
	clean = strings.ReplaceAll(clean, "rp", "")
	clean = strings.ReplaceAll(clean, "idr", "")
	clean = strings.ReplaceAll(clean, "rupiah", "")
	clean = strings.ReplaceAll(clean, "\u00a0", " ")
	clean = strings.TrimSpace(clean)
	if m := amountSuffix.FindStringSubmatch(clean); m != nil {
		mult := m[1]
		num := strings.TrimSpace(clean[:len(clean)-len(m[0])])
		return parseAmountParts(num, mult)
	}
	digits := nonDigits.ReplaceAllString(clean, "")
	if digits == "" {
		return 0, errors.New("no digits")
	}
	v, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || v <= 0 || v > 1_000_000_000_000_000 {
		return 0, errors.New("amount out of range")
	}
	return v, nil
}

func NormalizeDate(s string, today time.Time) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return today.Format("2006-01-02")
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "hari ini"):
		return today.Format("2006-01-02")
	case strings.Contains(lower, "kemarin"):
		return today.AddDate(0, 0, -1).Format("2006-01-02")
	case strings.Contains(lower, "besok"):
		return today.AddDate(0, 0, 1).Format("2006-01-02")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(today.Location()).Format("2006-01-02")
	}
	layouts := []string{"2006-01-02", "2006/01/02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006", "02/01/06", "2/1/06", "02 Jan 2006", "2 Jan 2006", "02 January 2006", "2 January 2006", "Jan 2, 2006", "January 2, 2006", "2006-01-02 15:04:05"}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, today.Location()); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if m := isoDateRe.FindStringSubmatch(s); m != nil {
		year, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		day, _ := strconv.Atoi(m[3])
		if validYMD(year, month, day) {
			return time.Date(year, time.Month(month), day, 0, 0, 0, 0, today.Location()).Format("2006-01-02")
		}
	}
	if m := dayMonthRe.FindStringSubmatch(s); m != nil {
		day, _ := strconv.Atoi(m[1])
		month := monthNumber(m[2])
		year := today.Year()
		if m[3] != "" {
			year, _ = strconv.Atoi(m[3])
		}
		if validYMD(year, month, day) {
			return time.Date(year, time.Month(month), day, 0, 0, 0, 0, today.Location()).Format("2006-01-02")
		}
	}
	if m := monthDayRe.FindStringSubmatch(s); m != nil {
		day, _ := strconv.Atoi(m[2])
		month := monthNumber(m[1])
		year := today.Year()
		if m[3] != "" {
			year, _ = strconv.Atoi(m[3])
		}
		if validYMD(year, month, day) {
			return time.Date(year, time.Month(month), day, 0, 0, 0, 0, today.Location()).Format("2006-01-02")
		}
	}
	if m := numericDateRe.FindStringSubmatch(s); m != nil {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		year := today.Year()
		if m[3] != "" {
			year, _ = strconv.Atoi(m[3])
			if year < 100 {
				year += 2000
			}
		}
		if validYMD(year, month, day) {
			return time.Date(year, time.Month(month), day, 0, 0, 0, 0, today.Location()).Format("2006-01-02")
		}
	}
	return today.Format("2006-01-02")
}

func validYMD(year, month, day int) bool {
	if year < 2000 || year > 2100 || month < 1 || month > 12 || day < 1 || day > 31 {
		return false
	}
	return true
}

func monthNumber(name string) int {
	switch strings.ToLower(name)[:3] {
	case "jan":
		return 1
	case "feb":
		return 2
	case "mar":
		return 3
	case "apr":
		return 4
	case "mei", "may":
		return 5
	case "jun":
		return 6
	case "jul":
		return 7
	case "agu", "aug":
		return 8
	case "sep":
		return 9
	case "okt", "oct":
		return 10
	case "nov":
		return 11
	case "des", "dec":
		return 12
	}
	return 0
}

func extractDate(line string, today time.Time) (string, string) {
	clean, date, _ := extractDateFound(line, today)
	return clean, date
}

func extractDateFound(line string, today time.Time) (string, string, bool) {
	date := ""
	found := false
	setDate := func(v string) {
		if date == "" {
			date = v
			found = true
		}
	}
	clean := isoDateRe.ReplaceAllStringFunc(line, func(m string) string {
		setDate(NormalizeDate(m, today))
		return " "
	})
	clean = dayMonthRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(NormalizeDate(m, today))
		return " "
	})
	clean = monthDayRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(NormalizeDate(m, today))
		return " "
	})
	clean = numericDateRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(NormalizeDate(m, today))
		return " "
	})
	clean = todayRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(today.Format("2006-01-02"))
		return " "
	})
	clean = yesterdayRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(today.AddDate(0, 0, -1).Format("2006-01-02"))
		return " "
	})
	clean = tomorrowRe.ReplaceAllStringFunc(clean, func(m string) string {
		setDate(today.AddDate(0, 0, 1).Format("2006-01-02"))
		return " "
	})
	clean = dayOfMonthRe.ReplaceAllStringFunc(clean, func(m string) string {
		if date == "" {
			sub := dayOfMonthRe.FindStringSubmatch(m)
			if len(sub) > 1 {
				day, _ := strconv.Atoi(sub[1])
				if validYMD(today.Year(), int(today.Month()), day) {
					setDate(time.Date(today.Year(), today.Month(), day, 0, 0, 0, 0, today.Location()).Format("2006-01-02"))
				}
			}
		}
		return " "
	})
	if date == "" {
		date = today.Format("2006-01-02")
	}
	return clean, date, found
}

func isDateOnlyLine(clean string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(clean))
	for _, word := range []string{"tanggal", "tgl.", "tgl", "date", "pada"} {
		trimmed = strings.TrimSpace(strings.ReplaceAll(trimmed, word, " "))
	}
	trimmed = strings.Trim(trimmed, " \t:;,.()-–—")
	return trimmed == ""
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func guessCategory(text string, direction string) string {
	if direction == "in" {
		switch {
		case containsAny(text, []string{"gaji", "salary", "payroll"}):
			return "Gaji"
		case strings.Contains(text, "lembur"):
			return "Lembur"
		case containsAny(text, []string{"sppd", "perjalanan dinas"}):
			return "SPPD"
		case containsAny(text, []string{"bonus", "thr", "tunjangan"}):
			return "Bonus"
		default:
			return incomeFallback
		}
	}
	switch {
	case containsAny(text, []string{"pln", "listrik", "token listrik"}):
		return "PLN"
	case containsAny(text, []string{"wifi", "internet", "indihome"}):
		return "Wifi"
	case containsAny(text, []string{"pdam", "tagihan air"}):
		return "PDAM"
	case containsAny(text, []string{"ipl", "iuran lingkungan"}):
		return "IPL"
	case strings.Contains(text, "netflix"):
		return "netflix"
	case strings.Contains(text, "icloud"):
		return "icloud"
	case containsAny(text, []string{"gym", "member gym"}):
		return "Member GYM"
	case containsAny(text, []string{"ortu", "orang tua"}):
		return "ORTU"
	case containsAny(text, []string{"makan", "gorengan", "kopi", "nasi", "ayam", "bakso", "mie", "warung", "warteg", "cafe", "kafe", "resto", "restoran", "jajan", "minum", "snack", "pizza", "burger", "buah", "sayur", "martabak", "sate", "soto", "bakery", "roti", "susu", "boba", "es krim"}):
		return "Food"
	case containsAny(text, []string{"bensin", "pertalite", "pertamax", "parkir", "gojek", "grab", "ojek", "taksi", "taxi", "bus", "kereta", "e-toll", "etoll", "transport", "bengkel", "tol"}):
		return "Transport"
	case containsAny(text, []string{"belanja", "groceries", "indomaret", "alfamart", "supermarket", "beras", "minyak", "telur", "detergen", "pewangi", "galon"}):
		return "Groceries"
	case containsAny(text, []string{"skincare", "lotion", "shampoo", "sampo", "sabun muka", "bodycare", "bedak", "sunscreen"}):
		return "Skincare"
	case containsAny(text, []string{"perabot", "laundry", "elektronik", "lampu", "kabel"}):
		return "Home Essential"
	case containsAny(text, []string{"nonton", "bioskop", "liburan", "jalan-jalan", "ngedate", "game", "konser", "tiket"}):
		return "Entertain"
	case containsAny(text, []string{"baju", "sepatu", "tas", "shopee", "tokopedia", "lazada", "celana", "jaket"}):
		return "Shopping"
	case containsAny(text, []string{"keluarga", "kado", "anak", "istri", "suami"}):
		return "Family"
	case containsAny(text, []string{"transfer", "tf"}):
		return "Etc"
	default:
		return "Etc"
	}
}

func directionFor(text string) string {
	if containsAny(text, transferIn) {
		return "in"
	}
	if containsAny(text, incomeWords) {
		return "in"
	}
	return "out"
}

func removeSpans(s string, spans [][2]int) string {
	if len(spans) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, span := range spans {
		if span[0] < last || span[1] > len(s) {
			continue
		}
		b.WriteString(s[last:span[0]])
		b.WriteByte(' ')
		last = span[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

func cleanDescription(s string) string {
	s = spacesRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	s = strings.Trim(s, " ,.;:-")
	if s == "" {
		return "Tanpa keterangan"
	}
	if utf8.RuneCountInString(s) > 200 {
		runes := []rune(s)
		s = string(runes[:200])
	}
	return s
}

func parseLine(line string, today time.Time, defaultDate string) (Row, bool) {
	line = bulletPrefix.ReplaceAllString(line, "")
	if strings.TrimSpace(line) == "" {
		return Row{}, false
	}
	dateClean, date, found := extractDateFound(line, today)
	if !found {
		if defaultDate != "" {
			date = defaultDate
		}
	}
	quantityClean := quantityRe.ReplaceAllString(dateClean, " ")
	matches := amountRe.FindAllStringSubmatchIndex(quantityClean, -1)
	if len(matches) == 0 {
		return Row{}, false
	}

	type candidate struct {
		amount int64
		score  int
		start  int
		end    int
	}
	candidates := make([]candidate, 0, len(matches))
	spans := make([][2]int, 0, len(matches))
	for _, m := range matches {
		if len(m) < 6 {
			continue
		}
		fullStart, fullEnd := m[0], m[1]
		numStart, numEnd := m[2], m[3]
		mult := ""
		if m[4] >= 0 && m[5] >= 0 {
			mult = quantityClean[m[4]:m[5]]
		}
		amount, err := parseAmountParts(quantityClean[numStart:numEnd], mult)
		if err != nil {
			continue
		}
		score := 0
		if mult != "" {
			score += 3
		}
		if strings.ContainsAny(quantityClean[numStart:numEnd], ".,") {
			score++
		}
		candidates = append(candidates, candidate{amount: amount, score: score, start: fullStart, end: fullEnd})
		spans = append(spans, [2]int{fullStart, fullEnd})
	}
	if len(candidates) == 0 {
		return Row{}, false
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.score > best.score || (c.score == best.score && c.start > best.start) {
			best = c
		}
	}
	descriptionText := removeSpans(quantityClean, spans)
	lower := strings.ToLower(quantityClean)
	direction := directionFor(lower)
	category := guessCategory(lower, direction)
	description := cleanDescription(descriptionText)
	confidence := 0.55
	if category != "Etc" && category != incomeFallback {
		confidence = 0.8
	}
	if best.score >= 3 {
		confidence += 0.1
	}
	if confidence > 0.95 {
		confidence = 0.95
	}
	return Row{
		Date:        date,
		Description: description,
		Amount:      best.amount,
		Direction:   direction,
		Category:    category,
		Confidence:  confidence,
	}, true
}

func ParseIndonesian(text string, today time.Time) []Row {
	if today.IsZero() {
		today = time.Now()
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 1 && strings.Contains(lines[0], ";") {
		lines = strings.Split(lines[0], ";")
	}
	out := make([]Row, 0)
	currentToday := today
	for _, line := range lines {
		clean, date, found := extractDateFound(line, today)
		if found && isDateOnlyLine(clean) {
			if parsed, err := time.ParseInLocation("2006-01-02", date, today.Location()); err == nil {
				currentToday = parsed
			}
			continue
		}
		if row, ok := parseLine(line, today, currentToday.Format("2006-01-02")); ok {
			out = append(out, row)
		}
		if len(out) >= 200 {
			break
		}
	}
	return out
}
