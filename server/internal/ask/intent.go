package ask

import (
	"regexp"
	"strings"
	"unicode"
)

type Intent string

const (
	IntentQuestion    Intent = "question"
	IntentTransaction Intent = "transaction"
	IntentUnknown     Intent = "unknown"
)

var (
	amountTokenRe   = regexp.MustCompile(`(?i)(?:\brp\.?\s*\d)|(?:\b\d+(?:[.,]\d+)?\s*(?:rb|ribu|k|jt|juta)\b)|(?:\b\d{1,3}(?:[.,]\d{3})+\b)|(?:\b\d{4,}\b)|(?:\b(?:ribu|juta|rb|jt)\b)`)
	yearTokenRe     = regexp.MustCompile(`(?i)\b(?:tahun|thn|year|januari|january|jan|februari|february|feb|maret|march|mar|april|apr|mei|may|juni|june|jun|juli|july|jul|agustus|august|agu|aug|september|sep|oktober|october|okt|oct|november|nov|desember|december|des|dec)\s+(?:19|20)\d{2}\b`)
	dateTokenRe     = regexp.MustCompile(`\b\d{4}-\d{1,2}-\d{1,2}\b|\b\d{1,2}[/-]\d{1,2}[/-]\d{2,4}\b`)
	relativeRangeRe = regexp.MustCompile(`\b(?:last|past)\s+\d{1,3}\s+(?:days?|weeks?|months?)\b|\b\d{1,3}\s+(?:hari|minggu|pekan|bulan)\s+(?:terakhir|ke\s?belakang|lalu)\b`)
	dayRefRe        = regexp.MustCompile(`\b(?:hari|hr)\s+(?:` + weekdayPattern + `)\b|\b(?:senin|selasa|rabu|kamis|jum['’]?at|jumaat|sabtu|ahad|monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b|\b(?:tanggal|tgl)\.?\s*\d{1,2}\b`)
)

var strongQuestionWords = []string{
	"berapa", "berapakah", "brp", "brapa", "rata-rata", "rata2", "ratarata", "average", "avg",
	"bandingkan", "banding", "dibanding", "dibandingkan", "perbandingan", "compare", "comparison", "vs", "versus",
	"ringkasan", "summary", "laporan", "report", "rekap", "rekapan",
}

var genericQuestionWords = []string{
	"apa", "apakah", "adakah", "kapan", "gimana", "bagaimana", "gmn", "what", "which", "when", "how", "whats", "what's",
}

var topicWords = []string{
	"uang", "duit", "money", "kategori", "category", "categories", "akun", "account", "accounts", "rekening", "dompet",
}

var leadingQuestionWords = []string{
	"show", "list", "tampilkan", "tunjukkan", "lihat", "liat", "cek", "check", "sebutkan", "daftar", "tolong tampilkan",
}

var weakQuestionWords = []string{
	"total", "paling", "terbesar", "terbanyak", "terkecil", "termahal", "termurah", "teratas", "biggest", "largest",
	"smallest", "most", "top", "sisa", "saldo", "balance", "budget", "anggaran", "tagihan", "bills", "bill",
	"due", "unpaid", "pengeluaran", "pengeluaranku", "pemasukan", "pemasukanku", "pendapatan", "expense", "expenses",
	"spending", "spend", "spent", "income", "keuangan", "keuanganku", "finance", "finances", "transaksi", "transaksiku",
	"transactions", "tabungan", "tabunganku", "savings", "boros", "mana", "aman", "cukup", "remaining",
}

var periodPhrases = []string{
	"hari ini", "today", "kemarin", "yesterday", "minggu ini", "minggu lalu", "minggu kemarin", "pekan ini", "pekan lalu",
	"this week", "last week", "bulan ini", "bulan lalu", "bulan kemarin", "this month", "last month", "tahun ini",
	"tahun lalu", "this year", "last year", "seminggu", "sepekan", "sebulan", "setahun",
}

var spendEarnWords = []string{
	"makan", "minum", "beli", "membeli", "bayar", "membayar", "bensin", "jajan", "belanja", "ngopi", "kopi",
	"gaji", "gajian", "terima", "dapat", "dapet", "bonus", "transfer", "tf", "topup", "top-up", "nabung", "isi",
	"parkir", "ongkir", "sewa", "cicilan", "langganan", "paid", "bought", "buy", "pay", "received", "salary",
}

func Classify(text string) Intent {
	raw := strings.ToLower(strings.TrimSpace(text))
	if raw == "" {
		return IntentUnknown
	}
	words := tokenize(raw)
	norm := " " + strings.Join(words, " ") + " "
	if hasStrongQuestion(words, norm) {
		return IntentQuestion
	}
	amount := hasAmount(raw)
	spend := containsWord(words, spendEarnWords) || strings.Contains(norm, " top up ")
	weak := hasWeakQuestion(words, norm)
	period := containsPhrase(norm, periodPhrases) || relativeRangeRe.MatchString(norm) || dayRefRe.MatchString(raw)
	if strings.Contains(raw, "?") || containsWord(words, genericQuestionWords) {
		if weak || period || amount || spend || containsWord(words, topicWords) {
			return IntentQuestion
		}
		return IntentUnknown
	}
	switch {
	case amount && (spend || !weak):
		return IntentTransaction
	case amount:
		return IntentUnknown
	case weak:
		return IntentQuestion
	case period && (!spend || containsWord(words, spendingWords)):
		return IntentQuestion
	default:
		return IntentUnknown
	}
}

func hasStrongQuestion(words []string, norm string) bool {
	if containsWord(words, strongQuestionWords) {
		return true
	}
	if containsPhrase(norm, []string{"sudah bayar", "udah bayar", "sdh bayar", "belum bayar", "belum dibayar", "blm bayar", "jatuh tempo"}) && !hasAmount(norm) {
		return true
	}
	if len(words) > 1 && (words[len(words)-1] == "belum" || words[len(words)-1] == "blm") {
		return true
	}
	for _, lead := range leadingQuestionWords {
		if strings.HasPrefix(norm, " "+lead+" ") {
			return true
		}
	}
	return false
}

func hasWeakQuestion(words []string, norm string) bool {
	for _, w := range weakQuestionWords {
		if w == "top" {
			if strings.Contains(norm, " top ") && !strings.Contains(norm, " top up ") {
				return true
			}
			continue
		}
		if containsWord(words, []string{w}) {
			return true
		}
	}
	return false
}

func hasAmount(text string) bool {
	cleaned := yearTokenRe.ReplaceAllString(text, " ")
	cleaned = dateTokenRe.ReplaceAllString(cleaned, " ")
	return amountTokenRe.MatchString(cleaned)
}

func tokenize(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '\''
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.Trim(f, "-'")
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func containsWord(words []string, list []string) bool {
	for _, w := range words {
		for _, l := range list {
			if w == l {
				return true
			}
		}
	}
	return false
}

func containsPhrase(norm string, phrases []string) bool {
	for _, p := range phrases {
		if strings.Contains(norm, " "+p+" ") {
			return true
		}
	}
	return false
}
