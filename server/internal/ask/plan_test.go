package ask

import (
	"strings"
	"testing"
	"time"
)

func jakarta(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

func testContext(t *testing.T, today time.Time) Context {
	t.Helper()
	return Context{
		Today:      today,
		Categories: []string{"Food", "Transport", "Gaji", "Home Essential"},
		Accounts:   []string{"Utama", "Dompet"},
	}
}

func TestRulePlanDateRanges(t *testing.T) {
	loc := jakarta(t)
	thursday := time.Date(2026, 12, 17, 9, 0, 0, 0, loc)
	sunday := time.Date(2026, 12, 20, 21, 0, 0, 0, loc)
	newYear := time.Date(2026, 1, 5, 8, 0, 0, 0, loc)
	lateUTC := time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC).In(loc)

	tests := []struct {
		name     string
		today    time.Time
		text     string
		from, to string
	}{
		{"today", thursday, "berapa pengeluaran hari ini?", "2026-12-17", "2026-12-17"},
		{"today english", thursday, "how much did I spend today?", "2026-12-17", "2026-12-17"},
		{"yesterday", thursday, "pengeluaran kemarin berapa?", "2026-12-16", "2026-12-16"},
		{"this week", thursday, "rata-rata pengeluaran minggu ini berapa?", "2026-12-14", "2026-12-20"},
		{"this week english", thursday, "how much did I spend this week?", "2026-12-14", "2026-12-20"},
		{"this week on sunday", sunday, "pengeluaran minggu ini?", "2026-12-14", "2026-12-20"},
		{"last week", thursday, "pengeluaran minggu lalu?", "2026-12-07", "2026-12-13"},
		{"last week english", thursday, "spending last week?", "2026-12-07", "2026-12-13"},
		{"this month", thursday, "pemasukan bulan ini berapa?", "2026-12-01", "2026-12-31"},
		{"last month", thursday, "pemasukan bulan lalu berapa?", "2026-11-01", "2026-11-30"},
		{"last month in january", newYear, "pengeluaran bulan lalu?", "2025-12-01", "2025-12-31"},
		{"last week in january", newYear, "pengeluaran minggu lalu?", "2025-12-29", "2026-01-04"},
		{"this year", thursday, "tabungan tahun ini berapa?", "2026-01-01", "2026-12-31"},
		{"last n days", thursday, "pengeluaran 7 hari terakhir?", "2026-12-11", "2026-12-17"},
		{"last n days english", thursday, "spending in the last 30 days?", "2026-11-18", "2026-12-17"},
		{"month name", thursday, "pengeluaran november?", "2026-11-01", "2026-11-30"},
		{"future month name means last year", newYear, "pengeluaran november?", "2025-11-01", "2025-11-30"},
		{"default month", thursday, "berapa pengeluaranku?", "2026-12-01", "2026-12-31"},
		{"timezone shifts day", lateUTC, "pengeluaran hari ini?", "2026-12-17", "2026-12-17"},
		{"seminggu ini", thursday, "rata2 jajan seminggu ini berapa ya", "2026-12-14", "2026-12-20"},
		{"seminggu", thursday, "jajan seminggu berapa?", "2026-12-14", "2026-12-20"},
		{"sepekan ini", thursday, "pengeluaran sepekan ini?", "2026-12-14", "2026-12-20"},
		{"pekan ini", thursday, "pengeluaran pekan ini?", "2026-12-14", "2026-12-20"},
		{"pekan lalu", thursday, "pengeluaran pekan lalu?", "2026-12-07", "2026-12-13"},
		{"seminggu terakhir", thursday, "pengeluaran seminggu terakhir?", "2026-12-11", "2026-12-17"},
		{"sebulan ini", thursday, "pengeluaran sebulan ini?", "2026-12-01", "2026-12-31"},
		{"sebulan terakhir", thursday, "pengeluaran sebulan terakhir?", "2026-11-18", "2026-12-17"},
		{"setahun", thursday, "pemasukan setahun ini?", "2026-01-01", "2026-12-31"},
		{"kemarin aku beli", thursday, "kemarin aku beli apa aja?", "2026-12-16", "2026-12-16"},
		{"food last month", thursday, "how much did I spend on food last month?", "2026-11-01", "2026-11-30"},
		{"safe to spend defaults to this month", thursday, "masih aman gak buat belanja sampai akhir bulan?", "2026-12-01", "2026-12-31"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := RulePlan(tt.text, nil, testContext(t, tt.today))
			if p.From != tt.from || p.To != tt.to {
				t.Errorf("RulePlan(%q) range = %s..%s, want %s..%s", tt.text, p.From, p.To, tt.from, tt.to)
			}
		})
	}
}

func TestRulePlanMetrics(t *testing.T) {
	today := time.Date(2026, 12, 17, 9, 0, 0, 0, jakarta(t))
	tests := []struct {
		text     string
		metric   string
		typ      string
		groupBy  string
		category string
	}{
		{"berapa pengeluaran hari ini?", MetricSum, TypeExpense, GroupNone, ""},
		{"rata-rata pengeluaran minggu ini berapa?", MetricAveragePerDay, TypeExpense, GroupNone, ""},
		{"rata-rata per transaksi bulan ini", MetricAveragePerTransaction, TypeExpense, GroupNone, ""},
		{"average daily spending last week?", MetricAveragePerDay, TypeExpense, GroupNone, ""},
		{"kategori paling boros bulan ini apa?", MetricBreakdown, TypeExpense, GroupCategory, ""},
		{"which category did I spend the most on this month?", MetricBreakdown, TypeExpense, GroupCategory, ""},
		{"hari paling boros bulan ini?", MetricMax, TypeExpense, GroupDay, ""},
		{"transaksi terbesar bulan ini?", MetricMax, TypeExpense, GroupNone, ""},
		{"pengeluaran per kategori bulan ini", MetricBreakdown, TypeExpense, GroupCategory, ""},
		{"tagihan apa yang belum dibayar?", MetricBills, TypeBill, GroupNone, ""},
		{"what bills are unpaid?", MetricBills, TypeBill, GroupNone, ""},
		{"bandingkan pengeluaran bulan ini vs bulan lalu", MetricCompare, TypeExpense, GroupNone, ""},
		{"berapa transaksi di atas 100rb?", MetricCount, TypeAll, GroupNone, ""},
		{"gimana keuanganku bulan ini?", MetricSum, TypeAll, GroupNone, ""},
		{"saldo semua akun?", MetricBalance, TypeAll, GroupNone, ""},
		{"sisa budget bulan ini", MetricSafeToSpend, TypeAll, GroupNone, ""},
		{"budget makan bulan ini", MetricBudgets, TypeAll, GroupNone, ""},
		{"masih aman gak buat belanja sampai akhir bulan?", MetricSafeToSpend, TypeAll, GroupNone, ""},
		{"duitku cukup gak sampai gajian?", MetricSafeToSpend, TypeAll, GroupNone, ""},
		{"how much is safe to spend this month?", MetricSafeToSpend, TypeAll, GroupNone, ""},
		{"how much money do I have left this month?", MetricSafeToSpend, TypeAll, GroupNone, ""},
		{"rata2 jajan seminggu ini berapa ya", MetricAveragePerDay, TypeExpense, GroupNone, ""},
		{"berapa total pengeluaran hari ini?", MetricSum, TypeExpense, GroupNone, ""},
		{"aku paling boros di kategori apa bulan ini?", MetricBreakdown, TypeExpense, GroupCategory, ""},
		{"how much did I spend on food last month?", MetricSum, TypeExpense, GroupNone, "Food"},
		{"kemarin aku beli apa aja?", MetricList, TypeAll, GroupNone, ""},
		{"show my last 5 transactions", MetricList, TypeAll, GroupNone, ""},
		{"berapa pengeluaran food minggu ini?", MetricSum, TypeExpense, GroupNone, "Food"},
		{"pemasukan bulan ini?", MetricSum, TypeIncome, GroupNone, ""},
		{"berapa tabungan tahun ini?", MetricSum, TypeSaving, GroupNone, ""},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			p := RulePlan(tt.text, nil, testContext(t, today))
			if p.Metric != tt.metric || p.Type != tt.typ || p.GroupBy != tt.groupBy || p.Category != tt.category {
				t.Errorf("RulePlan(%q) = metric %s type %s group %s category %q, want %s %s %s %q",
					tt.text, p.Metric, p.Type, p.GroupBy, p.Category, tt.metric, tt.typ, tt.groupBy, tt.category)
			}
		})
	}
}

func TestRulePlanDetails(t *testing.T) {
	today := time.Date(2026, 12, 17, 9, 0, 0, 0, jakarta(t))
	c := testContext(t, today)

	p := RulePlan("berapa transaksi di atas 100rb?", nil, c)
	if p.MinAmount != 100000 {
		t.Errorf("min amount = %d, want 100000", p.MinAmount)
	}

	p = RulePlan("bandingkan pengeluaran bulan ini vs bulan lalu", nil, c)
	if p.From != "2026-12-01" || p.To != "2026-12-31" || p.CompareFrom != "2026-11-01" || p.CompareTo != "2026-11-30" {
		t.Errorf("compare plan = %+v", p)
	}
	p = RulePlan("compare spending this week", nil, c)
	if p.CompareFrom != "2026-12-07" || p.CompareTo != "2026-12-13" {
		t.Errorf("implicit compare range = %s..%s", p.CompareFrom, p.CompareTo)
	}

	p = RulePlan("show my last 5 transactions", nil, c)
	if p.Limit != 5 || p.To != "2026-12-17" {
		t.Errorf("list plan = %+v", p)
	}

	p = RulePlan("berapa kali beli kopi bulan ini?", nil, c)
	if p.Metric != MetricCount || p.Q != "kopi" {
		t.Errorf("search plan = %+v", p)
	}

	for _, text := range []string{
		"rata2 jajan seminggu ini berapa ya",
		"masih aman gak buat belanja sampai akhir bulan?",
		"kemarin aku beli apa aja?",
		"berapa yang aku keluarin buat belanja sih sebulan ini?",
		"untuk jajan dong berapa nih",
		"spent on stuff this week?",
	} {
		if p := RulePlan(text, nil, c); p.Q != "" {
			t.Errorf("RulePlan(%q) search = %q, want none", text, p.Q)
		}
	}
	p = RulePlan("berapa kali jajan boba minggu ini?", nil, c)
	if p.Q != "boba" || p.Type != TypeExpense {
		t.Errorf("jajan keyword plan = %+v", p)
	}
	p = RulePlan("tadi beli apa aja di indomaret?", nil, c)
	if p.Q != "indomaret" {
		t.Errorf("lookahead keyword = %q, want indomaret", p.Q)
	}

	p = RulePlan("pengeluaran di akun dompet minggu ini?", nil, c)
	if p.Account != "Dompet" {
		t.Errorf("account = %q, want Dompet", p.Account)
	}

	history := []Turn{
		{Role: "user", Text: "rata-rata pengeluaran minggu ini berapa?"},
		{Role: "assistant", Text: "Rata-rata pengeluaran per hari minggu ini: Rp50.000."},
	}
	p = RulePlan("kalau minggu lalu?", history, c)
	if p.Metric != MetricAveragePerDay || p.Type != TypeExpense || p.From != "2026-12-07" || p.To != "2026-12-13" {
		t.Errorf("follow-up plan = %+v", p)
	}
	p = RulePlan("kalau pemasukan?", history, c)
	if p.Metric != MetricAveragePerDay || p.Type != TypeIncome || p.From != "2026-12-14" {
		t.Errorf("follow-up type plan = %+v", p)
	}

	chain := append(history, Turn{Role: "user", Text: "kalau minggu lalu?"}, Turn{Role: "assistant", Text: "Rp40.000 per hari."})
	p = RulePlan("kalau bulan lalu?", chain, c)
	if p.Metric != MetricAveragePerDay || p.Type != TypeExpense || p.From != "2026-11-01" || p.To != "2026-11-30" {
		t.Errorf("chained follow-up plan = %+v", p)
	}
	p = RulePlan("saldo?", chain, c)
	if p.Metric != MetricBalance {
		t.Errorf("new question must not inherit: %+v", p)
	}
}

func TestNormalizeClampsLLMPlan(t *testing.T) {
	today := time.Date(2026, 12, 17, 9, 0, 0, 0, jakarta(t))
	c := testContext(t, today)

	if _, err := (Plan{Metric: "predict_future"}).Normalize(c); err == nil {
		t.Fatal("unknown metric must be rejected")
	}

	p, err := (Plan{
		Metric: "breakdown", Type: "EXPENSES", From: "2010-01-01", To: "2026-12-17",
		Category: "food", Account: "unknown", Limit: 500, GroupBy: "galaxy",
	}).Normalize(c)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.Type != TypeExpense || p.Category != "Food" || p.Account != "" || p.Limit != MaxLimit || p.GroupBy != GroupCategory {
		t.Errorf("normalized = %+v", p)
	}
	if p.From != "2023-12-18" {
		t.Errorf("range not clamped: from %s", p.From)
	}

	p, err = (Plan{Metric: "sum", From: "2026-12-20", To: "2026-12-10", Category: "Makanan"}).Normalize(c)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.From != "2026-12-10" || p.To != "2026-12-20" || p.Category != "" || p.Q != "Makanan" || p.Type != TypeExpense {
		t.Errorf("normalized = %+v", p)
	}

	p, err = (Plan{Metric: "compare", From: "bad", To: ""}).Normalize(c)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.From != "2026-12-01" || p.CompareFrom != "2026-11-01" || p.CompareTo != "2026-11-30" {
		t.Errorf("compare defaults = %+v", p)
	}
}

func TestParsePlan(t *testing.T) {
	p, err := ParsePlan([]byte(`{"metric":"list","type":"all","from":"2026-12-01","to":"2026-12-17","limit":"7","min_amount":"100rb","q":null}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Metric != "list" || p.Limit != 7 || p.MinAmount != 100000 {
		t.Errorf("parsed = %+v", p)
	}
	if _, err := ParsePlan([]byte(`not json`)); err == nil {
		t.Error("expected error")
	}
}

func TestDescribePeriod(t *testing.T) {
	today := time.Date(2026, 12, 17, 9, 0, 0, 0, jakarta(t))
	tests := map[[2]string]string{
		{"2026-12-17", "2026-12-17"}: "hari ini (17 Des 2026)",
		{"2026-12-14", "2026-12-20"}: "minggu ini (14–20 Des 2026)",
		{"2026-12-07", "2026-12-13"}: "minggu lalu (7–13 Des 2026)",
		{"2026-12-01", "2026-12-31"}: "bulan ini (Desember 2026)",
		{"2026-11-01", "2026-11-30"}: "bulan lalu (November 2026)",
		{"2026-03-01", "2026-03-31"}: "Maret 2026",
	}
	for in, want := range tests {
		if got := DescribePeriod(in[0], in[1], today); got != want {
			t.Errorf("DescribePeriod(%s, %s) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestTemplateAnswerSpendingSplit(t *testing.T) {
	f := Facts{
		Metric: MetricSum,
		Type:   TypeExpense,
		Period: &Period{From: "2026-12-17", To: "2026-12-17", Label: "hari ini (17 Des 2026)"},
		Result: &Result{Total: 125000, Count: 3, Split: &Split{DailyExpense: 75000, DailyExpenseCount: 2, Bills: 50000, BillsCount: 1}},
	}
	got := TemplateAnswer(f)
	for _, want := range []string{"Pengeluaran hari ini (17 Des 2026): Rp125.000 dari 3 transaksi.", "harian Rp75.000", "tagihan Rp50.000"} {
		if !strings.Contains(got, want) {
			t.Errorf("answer %q missing %q", got, want)
		}
	}
	if Money(1234567).String() != "Rp1.234.567" || Money(-5000).String() != "-Rp5.000" {
		t.Errorf("money format = %s %s", Money(1234567), Money(-5000))
	}
}
