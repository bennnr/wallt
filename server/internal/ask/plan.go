package ask

import (
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"wallt/server/internal/llm"
)

const (
	MetricSum                   = "sum"
	MetricCount                 = "count"
	MetricAveragePerDay         = "average_per_day"
	MetricAveragePerTransaction = "average_per_transaction"
	MetricMax                   = "max"
	MetricMin                   = "min"
	MetricList                  = "list"
	MetricBreakdown             = "breakdown"
	MetricCompare               = "compare"
	MetricBalance               = "balance"
	MetricBills                 = "bills"
	MetricBudgets               = "budgets"
	MetricSafeToSpend           = "safe_to_spend"

	TypeExpense = "expense"
	TypeIncome  = "income"
	TypeSaving  = "saving"
	TypeBill    = "bill"
	TypeAll     = "all"

	GroupNone     = "none"
	GroupCategory = "category"
	GroupDay      = "day"
	GroupWeek     = "week"
	GroupMonth    = "month"
	GroupAccount  = "account"

	DefaultLimit = 5
	DayListLimit = 10
	MaxLimit     = 20
	maxQueryLen  = 60
)

var Metrics = []string{
	MetricSum, MetricCount, MetricAveragePerDay, MetricAveragePerTransaction, MetricMax, MetricMin,
	MetricList, MetricBreakdown, MetricCompare, MetricBalance, MetricBills, MetricBudgets, MetricSafeToSpend,
}

var GroupBys = []string{GroupNone, GroupCategory, GroupDay, GroupWeek, GroupMonth, GroupAccount}

type Plan struct {
	Metric      string `json:"metric"`
	Type        string `json:"type"`
	From        string `json:"from"`
	To          string `json:"to"`
	CompareFrom string `json:"compare_from"`
	CompareTo   string `json:"compare_to"`
	Category    string `json:"category"`
	Account     string `json:"account"`
	GroupBy     string `json:"group_by"`
	Limit       int    `json:"limit"`
	Q           string `json:"q"`
	MinAmount   int64  `json:"min_amount"`
	MaxAmount   int64  `json:"max_amount"`
}

type Turn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type Context struct {
	Today      time.Time
	Categories []string
	Accounts   []string
}

var ErrInvalidPlan = errors.New("invalid plan")

func ParsePlan(content []byte) (Plan, error) {
	var raw struct {
		Metric      string          `json:"metric"`
		Type        string          `json:"type"`
		From        string          `json:"from"`
		To          string          `json:"to"`
		CompareFrom string          `json:"compare_from"`
		CompareTo   string          `json:"compare_to"`
		Category    string          `json:"category"`
		Account     string          `json:"account"`
		GroupBy     string          `json:"group_by"`
		Limit       json.RawMessage `json:"limit"`
		Q           string          `json:"q"`
		MinAmount   json.RawMessage `json:"min_amount"`
		MaxAmount   json.RawMessage `json:"max_amount"`
	}
	if err := json.Unmarshal(content, &raw); err != nil {
		return Plan{}, ErrInvalidPlan
	}
	return Plan{
		Metric:      raw.Metric,
		Type:        raw.Type,
		From:        raw.From,
		To:          raw.To,
		CompareFrom: raw.CompareFrom,
		CompareTo:   raw.CompareTo,
		Category:    raw.Category,
		Account:     raw.Account,
		GroupBy:     raw.GroupBy,
		Limit:       int(flexInt(raw.Limit, 1000)),
		Q:           raw.Q,
		MinAmount:   flexInt(raw.MinAmount, 1_000_000_000_000),
		MaxAmount:   flexInt(raw.MaxAmount, 1_000_000_000_000),
	}, nil
}

func flexInt(raw json.RawMessage, limit int64) int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		if v, err := n.Int64(); err == nil {
			return min(max(v, 0), limit)
		}
		if f, err := n.Float64(); err == nil && f > 0 {
			return min(int64(f), limit)
		}
		return 0
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if v, err := llm.ParseAmountString(s); err == nil {
			return min(v, limit)
		}
	}
	return 0
}

var metricAliases = map[string]string{
	"total": MetricSum, "jumlah": MetricSum, "summary": MetricSum, "ringkasan": MetricSum,
	"average": MetricAveragePerDay, "avg": MetricAveragePerDay, "rata-rata": MetricAveragePerDay,
	"average_daily": MetricAveragePerDay, "daily_average": MetricAveragePerDay,
	"top": MetricMax, "biggest": MetricMax, "largest": MetricMax, "smallest": MetricMin,
	"transactions": MetricList, "group": MetricBreakdown, "group_by": MetricBreakdown,
	"comparison": MetricCompare, "budget": MetricBudgets, "bill": MetricBills,
	"safe": MetricSafeToSpend, "remaining": MetricSafeToSpend, "safe_to_spend_this_month": MetricSafeToSpend,
}

var typeAliases = map[string]string{
	"expenses": TypeExpense, "spending": TypeExpense, "spend": TypeExpense, "pengeluaran": TypeExpense,
	"incomes": TypeIncome, "pemasukan": TypeIncome, "savings": TypeSaving, "tabungan": TypeSaving,
	"bills": TypeBill, "tagihan": TypeBill, "any": TypeAll, "": "",
}

func (p Plan) Normalize(c Context) (Plan, error) {
	loc := c.Today.Location()
	p.Metric = strings.ToLower(strings.TrimSpace(p.Metric))
	if alias, ok := metricAliases[p.Metric]; ok {
		if p.Metric == "summary" || p.Metric == "ringkasan" {
			p.Type = TypeAll
		}
		p.Metric = alias
	}
	if !contains(Metrics, p.Metric) {
		return Plan{}, ErrInvalidPlan
	}

	p.Type = strings.ToLower(strings.TrimSpace(p.Type))
	if alias, ok := typeAliases[p.Type]; ok {
		p.Type = alias
	}
	switch {
	case p.Metric == MetricBalance || p.Metric == MetricBudgets || p.Metric == MetricSafeToSpend || p.Metric == MetricBills:
		p.Type = defaultType(p.Metric)
	case p.Type == TypeExpense, p.Type == TypeIncome, p.Type == TypeSaving, p.Type == TypeBill, p.Type == TypeAll:
	default:
		p.Type = defaultType(p.Metric)
	}

	today := StartOfDay(c.Today)
	main, ok := normalizeRange(p.From, p.To, today, loc)
	if !ok {
		main = MonthOf(today)
	}
	p.From, p.To = main.FromString(), main.ToString()

	if p.Metric == MetricCompare {
		cmp, ok := normalizeRange(p.CompareFrom, p.CompareTo, today, loc)
		if !ok || cmp.Equal(main) {
			cmp = PreviousPeriod(main)
		}
		p.CompareFrom, p.CompareTo = cmp.FromString(), cmp.ToString()
	} else {
		p.CompareFrom, p.CompareTo = "", ""
	}

	p.GroupBy = strings.ToLower(strings.TrimSpace(p.GroupBy))
	if !contains(GroupBys, p.GroupBy) {
		p.GroupBy = GroupNone
	}
	if p.Metric == MetricBreakdown && p.GroupBy == GroupNone {
		p.GroupBy = GroupCategory
	}
	if p.Limit <= 0 {
		p.Limit = DefaultLimit
		if p.Metric == MetricList && main.Days() == 1 {
			p.Limit = DayListLimit
		}
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}

	p.Q = cleanQuery(p.Q)
	if name := matchName(p.Category, c.Categories); name != "" {
		p.Category = name
	} else {
		if p.Q == "" {
			p.Q = cleanQuery(p.Category)
		}
		p.Category = ""
	}
	p.Account = matchName(p.Account, c.Accounts)

	if p.MinAmount < 0 {
		p.MinAmount = 0
	}
	if p.MaxAmount < 0 {
		p.MaxAmount = 0
	}
	if p.MaxAmount > 0 && p.MinAmount > p.MaxAmount {
		p.MinAmount, p.MaxAmount = p.MaxAmount, p.MinAmount
	}
	return p, nil
}

func defaultType(metric string) string {
	switch metric {
	case MetricList, MetricCount, MetricBalance, MetricBudgets, MetricSafeToSpend:
		return TypeAll
	case MetricBills:
		return TypeBill
	default:
		return TypeExpense
	}
}

func normalizeRange(fromS, toS string, today time.Time, loc *time.Location) (DateRange, bool) {
	from, okF := ParseDate(fromS, loc)
	to, okT := ParseDate(toS, loc)
	switch {
	case okF && okT:
	case okF:
		to = from
	case okT:
		from = to
	default:
		return DateRange{}, false
	}
	if from.After(to) {
		from, to = to, from
	}
	floor := time.Date(2000, 1, 1, 0, 0, 0, 0, loc)
	ceiling := today.AddDate(1, 0, 0)
	if to.After(ceiling) {
		to = ceiling
	}
	if from.Before(floor) {
		from = floor
	}
	if from.After(to) {
		return DateRange{}, false
	}
	if (DateRange{From: from, To: to}).Days() > maxRangeDays {
		from = to.AddDate(0, 0, -(maxRangeDays - 1))
	}
	return DateRange{From: from, To: to}, true
}

func cleanQuery(q string) string {
	q = strings.Map(func(r rune) rune {
		switch r {
		case '%', '_', '\\', '"', '\'', '`':
			return -1
		}
		if r < 32 {
			return ' '
		}
		return r
	}, q)
	q = strings.Join(strings.Fields(q), " ")
	if utf8.RuneCountInString(q) > maxQueryLen {
		q = string([]rune(q)[:maxQueryLen])
	}
	return strings.TrimSpace(q)
}

func matchName(value string, names []string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	for _, n := range names {
		if strings.ToLower(strings.TrimSpace(n)) == value {
			return n
		}
	}
	return ""
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

type cues struct {
	metric         string
	metricExplicit bool
	sumAsked       bool
	typ            string
	typeExplicit   bool
	periods        []DateRange
	groupBy        string
	limit          int
	category       string
	account        string
	q              string
	minAmount      int64
	maxAmount      int64
}

var (
	limitRe     = regexp.MustCompile(`\b(?:top|last|latest)\s+(\d{1,2})\b|\b(\d{1,2})\s+(?:transaksi|transactions?|kategori|categories|terbesar|terakhir|teratas|terkecil|biggest|largest|latest|recent)\b`)
	minAmountRe = regexp.MustCompile(`(?:di\s?atas|lebih\s+dari|lebih\s+besar\s+dari|minimal|min\.?|over|above|more\s+than|greater\s+than|>=?)\s*(?:rp\.?\s*)?(\d[\d.,]*\s*(?:rb|ribu|k|jt|juta)?)`)
	maxAmountRe = regexp.MustCompile(`(?:di\s?bawah|kurang\s+dari|maksimal|max\.?|under|below|less\s+than|<=?)\s*(?:rp\.?\s*)?(\d[\d.,]*\s*(?:rb|ribu|k|jt|juta)?)`)
	followUpRe  = regexp.MustCompile(`^\s*(?:kalau|kalo|klo|kl|terus|trus|lalu|lantas|bagaimana\s+dengan|gimana\s+dengan|gimana\s+kalau|how\s+about|what\s+about|and|dan|sedangkan)\b`)
)

var spendingWords = []string{
	"pengeluaran", "pengeluaranku", "expense", "expenses", "spend", "spending", "spent", "belanja", "belanjain",
	"keluar", "keluarin", "ngeluarin", "dikeluarkan", "boros", "jajan", "jajanan", "habis", "ngabisin", "dihabiskan", "biaya",
}

var incomeWords = []string{
	"pemasukan", "pemasukanku", "pendapatan", "income", "incomes", "gaji", "gajian", "earn", "earned", "earning",
	"earnings", "masuk", "penghasilan", "salary",
}

var savingWords = []string{"tabungan", "tabunganku", "nabung", "menabung", "saving", "savings", "ditabung"}

var billWords = []string{"tagihan", "bill", "bills", "cicilan"}

var overviewWords = []string{
	"keuangan", "keuanganku", "finance", "finances", "ringkasan", "summary", "laporan", "report", "rekap", "rekapan",
	"cashflow", "semua", "net", "bersih",
}

var searchTriggers = map[string]bool{
	"beli": true, "membeli": true, "jajan": true, "bayar": true, "buat": true, "untuk": true, "for": true, "on": true,
	"buy": true, "bought": true,
}

const searchLookahead = 4

var searchStopwords = buildStopwords(
	[]string{
		"ya", "yah", "sih", "dong", "deh", "nih", "kok", "kah", "lah", "loh", "lho", "aja", "saja", "gak", "nggak", "ngga",
		"enggak", "ga", "gk", "tidak", "nggk", "buat", "untuk", "sampai", "sampe", "hingga", "akhir", "awal", "masih",
		"aman", "aku", "saya", "gue", "gua", "gw", "kita", "kami", "ku", "apa", "berapa", "berapaan", "td", "tadi", "tdi",
		"yang", "yg", "di", "ke", "dari", "dgn", "dengan", "ini", "itu", "hari", "minggu", "pekan", "bulan", "tahun",
		"seminggu", "sepekan", "sebulan", "setahun", "the", "my", "a", "an", "i", "me", "we", "what", "this", "that",
		"last", "next", "kategori", "category", "transaksi", "kali", "total", "jumlah", "banyak", "lagi", "udah",
		"sudah", "sdh", "belum", "blm", "mau", "bisa", "boleh", "nya", "dan", "atau", "sama", "per", "uang", "duit",
		"money", "did", "do", "does", "much", "many", "how", "on", "for", "in", "at", "to", "of", "is", "are", "was",
		"cuma", "hanya", "sekitar", "kira", "kira-kira", "kirakira", "cukup", "sisa", "gimana", "gmn", "kapan", "mana",
		"bagaimana", "doang", "banget", "bgt", "terus", "trus", "kalau", "kalo", "klo", "pas", "waktu", "something",
		"anything", "stuff", "things", "apaan", "tuh", "kemarin", "kemaren", "kmrn", "tanggal", "tgl", "senin", "selasa",
		"rabu", "kamis", "jumat", "jum'at", "sabtu", "ahad", "lalu", "depan",
	},
	spendingWords, incomeWords, savingWords, billWords, overviewWords, listWords, sumWords,
	strongQuestionWords, genericQuestionWords, weakQuestionWords, topicWords,
)

func buildStopwords(lists ...[]string) map[string]bool {
	out := map[string]bool{}
	for _, list := range lists {
		for _, w := range list {
			out[w] = true
		}
	}
	return out
}

func findSearch(words []string) string {
	for i, w := range words {
		if !searchTriggers[w] {
			continue
		}
		for j := i + 1; j < len(words) && j <= i+searchLookahead; j++ {
			cand := words[j]
			if searchStopwords[cand] || utf8.RuneCountInString(cand) < 3 || hasAmount(cand) || !startsWithLetter(cand) {
				continue
			}
			return cand
		}
	}
	return ""
}

func startsWithLetter(s string) bool {
	return s != "" && s[0] >= 'a' && s[0] <= 'z'
}

func detectType(words []string, norm string) (string, bool) {
	found := map[string]bool{}
	if containsWord(words, spendingWords) {
		found[TypeExpense] = true
	}
	if containsWord(words, incomeWords) {
		found[TypeIncome] = true
	}
	if containsWord(words, savingWords) {
		found[TypeSaving] = true
	}
	if containsWord(words, billWords) {
		found[TypeBill] = true
	}
	if containsWord(words, overviewWords) || strings.Contains(norm, " arus kas ") {
		return TypeAll, true
	}
	if len(found) > 1 {
		return TypeAll, true
	}
	for t := range found {
		return t, true
	}
	return "", false
}

func detectMetric(words []string, norm string) (metric, groupBy string, explicit bool) {
	has := func(list ...string) bool { return containsWord(words, list) }
	phrase := func(list ...string) bool { return containsPhrase(norm, list) }
	switch {
	case has("bandingkan", "banding", "dibanding", "dibandingkan", "perbandingan", "compare", "comparison", "vs", "versus"):
		return MetricCompare, "", true
	case has("rata-rata", "rata2", "ratarata", "average", "avg", "mean"):
		if phrase("per transaksi", "tiap transaksi", "setiap transaksi", "per transaction", "each transaction") {
			return MetricAveragePerTransaction, "", true
		}
		return MetricAveragePerDay, "", true
	case isSafeToSpendQuestion(words, norm):
		return MetricSafeToSpend, "", true
	case has("budget", "anggaran", "budgets"):
		return MetricBudgets, "", true
	case has("saldo", "balance", "balances", "uangku", "duitku") || phrase("uang saya", "duit saya", "uang aku", "duit aku"):
		return MetricBalance, "", true
	case has("tagihan", "bill", "bills", "cicilan") && (has("belum", "blm", "sudah", "udah", "sdh", "lunas", "due", "unpaid", "paid", "apa", "mana", "daftar", "list", "status", "outstanding", "which", "what", "cek", "check", "chek") || phrase("jatuh tempo")):
		return MetricBills, "", true
	case phrase("berapa kali", "berapa transaksi", "jumlah transaksi", "banyak transaksi", "how many", "berapa banyak transaksi", "number of transactions") || has("count"):
		return MetricCount, "", true
	case has("paling", "terbesar", "terbanyak", "termahal", "tertinggi", "biggest", "largest", "most", "highest", "top", "teratas", "boros") && !has("terkecil", "termurah", "smallest", "cheapest", "lowest", "terendah"):
		switch {
		case has("kategori", "category", "categories", "boros") && !has("hari", "day", "minggu", "week", "bulan", "month"):
			return MetricBreakdown, GroupCategory, true
		case has("akun", "account", "rekening", "dompet"):
			return MetricBreakdown, GroupAccount, true
		case has("hari", "day"):
			return MetricMax, GroupDay, true
		case has("minggu", "pekan", "week"):
			return MetricMax, GroupWeek, true
		case has("bulan", "month"):
			return MetricMax, GroupMonth, true
		}
		return MetricMax, "", true
	case has("terkecil", "termurah", "smallest", "cheapest", "lowest", "terendah") || phrase("paling kecil", "paling sedikit", "paling murah"):
		return MetricMin, "", true
	case phrase("per kategori", "by category", "per category", "tiap kategori", "setiap kategori", "masing-masing kategori") || has("breakdown", "rincian", "kategorinya"):
		return MetricBreakdown, GroupCategory, true
	case phrase("per hari", "by day", "tiap hari", "setiap hari") || has("harian", "daily"):
		return MetricBreakdown, GroupDay, true
	case phrase("per minggu", "per pekan", "by week", "tiap minggu", "setiap minggu") || has("mingguan", "weekly"):
		return MetricBreakdown, GroupWeek, true
	case phrase("per bulan", "by month", "tiap bulan", "setiap bulan") || has("bulanan", "monthly"):
		return MetricBreakdown, GroupMonth, true
	case phrase("per akun", "by account", "per account", "tiap akun", "per rekening"):
		return MetricBreakdown, GroupAccount, true
	case has(listWords...) || phrase("apa saja", "apa aja", "transaksi apa", "kasih lihat", "kasih liat"):
		return MetricList, "", true
	case has("ringkasan", "summary", "laporan", "report", "rekap", "rekapan", "keuangan", "keuanganku", "cashflow", "finance", "finances") || phrase("arus kas"):
		return MetricSum, "", true
	case has("tagihan", "bills"):
		return MetricBills, "", true
	case has("transaksi", "transaksiku", "transaction", "transactions", "mutasi"):
		return MetricList, "", true
	}
	return MetricSum, "", false
}

var listWords = []string{
	"daftar", "list", "tampilkan", "tampilin", "show", "riwayat", "history", "terakhir", "recent", "latest", "lihat",
	"liat", "lihatin", "tunjukkan", "tunjukin", "cek", "check", "chek", "cekin", "detail", "details", "detil",
}

var sumWords = []string{"berapa", "berapakah", "brp", "brapa", "total", "jumlah", "sum", "much"}

func isSafeToSpendQuestion(words []string, norm string) bool {
	if containsWord(words, []string{"saldo", "balance", "balances"}) {
		return false
	}
	if containsPhrase(norm, []string{
		"aman dibelanjakan", "masih bisa belanja", "bisa belanja", "boleh belanja", "bisa jajan", "boleh jajan",
		"safe to spend", "left this month", "left to spend", "can i spend", "can i still spend", "still spend",
		"akhir bulan", "sampai gajian", "sampe gajian", "end of month", "end of the month",
	}) {
		return true
	}
	return containsWord(words, []string{"aman", "sisa", "cukup", "remaining", "left", "afford"})
}

func parseCues(text string, c Context) cues {
	lower := strings.ToLower(text)
	periods, rest := findPeriods(lower, c.Today)
	words := tokenize(rest)
	norm := " " + strings.Join(words, " ") + " "

	var out cues
	for _, p := range periods {
		out.periods = append(out.periods, p.r)
	}
	out.metric, out.groupBy, out.metricExplicit = detectMetric(words, norm)
	out.sumAsked = containsWord(words, sumWords)
	out.typ, out.typeExplicit = detectType(words, norm)

	if m := minAmountRe.FindStringSubmatch(rest); m != nil {
		if v, err := llm.ParseAmountString(m[1]); err == nil {
			out.minAmount = v
		}
	}
	if m := maxAmountRe.FindStringSubmatch(rest); m != nil {
		if v, err := llm.ParseAmountString(m[1]); err == nil {
			out.maxAmount = v
		}
	}
	if m := limitRe.FindStringSubmatch(rest); m != nil {
		raw := m[1]
		if raw == "" {
			raw = m[2]
		}
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			out.limit = min(n, MaxLimit)
		}
	}
	out.category = findName(norm, c.Categories)
	out.account = findName(norm, c.Accounts)
	if out.category == "" {
		out.q = findSearch(words)
	}
	return out
}

func findName(norm string, names []string) string {
	sorted := append([]string(nil), names...)
	sort.SliceStable(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for _, n := range sorted {
		key := strings.Join(tokenize(strings.ToLower(n)), " ")
		if key == "" {
			continue
		}
		if strings.Contains(norm, " "+key+" ") {
			return n
		}
	}
	return ""
}

// RowsAnswer reports whether the answer is a list of rows. The template renders
// those exactly; models drop rows or claim the data is missing.
func RowsAnswer(metric string) bool {
	switch metric {
	case MetricList, MetricMax, MetricMin, MetricBreakdown:
		return true
	}
	return false
}

// AnchorDates gives a model's plan the rule parser's dates when the question
// names a weekday or a day of the month; models get that arithmetic wrong.
func AnchorDates(p Plan, text string, history []Turn, c Context) Plan {
	if strings.EqualFold(strings.TrimSpace(p.Metric), MetricCompare) || !dayRefRe.MatchString(strings.ToLower(text)) {
		return p
	}
	r := RulePlan(text, history, c)
	p.From, p.To = r.From, r.To
	return p
}

func RulePlan(text string, history []Turn, c Context) Plan {
	cur := parseCues(text, c)
	if isFollowUp(text, cur) {
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].Role != "user" || strings.TrimSpace(history[i].Text) == "" {
				continue
			}
			cur.inherit(parseCues(history[i].Text, c))
			if cur.metricExplicit && cur.typeExplicit && len(cur.periods) > 0 {
				break
			}
		}
	}
	return cur.plan(c)
}

func (cu *cues) inherit(base cues) {
	if !cu.metricExplicit && base.metricExplicit {
		cu.metric, cu.groupBy, cu.metricExplicit = base.metric, base.groupBy, true
	}
	if !cu.metricExplicit && !cu.sumAsked {
		cu.sumAsked = base.sumAsked
	}
	if !cu.typeExplicit && base.typeExplicit {
		cu.typ, cu.typeExplicit = base.typ, true
	}
	if len(cu.periods) == 0 {
		cu.periods = base.periods
	}
	if cu.category == "" && cu.q == "" {
		cu.category, cu.q = base.category, base.q
	}
	if cu.account == "" {
		cu.account = base.account
	}
	if cu.limit == 0 {
		cu.limit = base.limit
	}
	if cu.minAmount == 0 && cu.maxAmount == 0 {
		cu.minAmount, cu.maxAmount = base.minAmount, base.maxAmount
	}
}

func isFollowUp(text string, cur cues) bool {
	if followUpRe.MatchString(strings.ToLower(text)) {
		return true
	}
	return !cur.metricExplicit && !cur.typeExplicit && cur.category == "" && cur.q == ""
}

func (cu cues) plan(c Context) Plan {
	today := StartOfDay(c.Today)
	p := Plan{
		Metric:    cu.metric,
		Type:      cu.typ,
		GroupBy:   cu.groupBy,
		Limit:     cu.limit,
		Category:  cu.category,
		Account:   cu.account,
		Q:         cu.q,
		MinAmount: cu.minAmount,
		MaxAmount: cu.maxAmount,
	}
	main := MonthOf(today)
	switch {
	case len(cu.periods) > 0:
		main = cu.periods[0]
	case p.Metric == MetricList:
		main = DateRange{From: today.AddDate(0, 0, -364), To: today}
	}
	if p.Metric != MetricCompare && len(cu.periods) == 2 && cu.periods[0].Days() == 1 && cu.periods[1].Days() == 1 {
		a, b := cu.periods[0].From, cu.periods[1].From
		if b.Before(a) {
			a, b = b, a
		}
		main = DateRange{From: a, To: b}
	}
	if p.Metric == MetricSum && !cu.metricExplicit && !cu.sumAsked && main.Days() == 1 {
		p.Metric = MetricList
	}
	if p.Type == "" {
		p.Type = defaultType(p.Metric)
	}
	p.From, p.To = main.FromString(), main.ToString()
	if p.Metric == MetricCompare {
		cmp := PreviousPeriod(main)
		if len(cu.periods) > 1 {
			cmp = cu.periods[1]
		}
		p.CompareFrom, p.CompareTo = cmp.FromString(), cmp.ToString()
	}
	normalized, err := p.Normalize(c)
	if err != nil {
		fallback := Plan{Metric: MetricSum, Type: TypeExpense, From: p.From, To: p.To}
		normalized, _ = fallback.Normalize(c)
	}
	return normalized
}
