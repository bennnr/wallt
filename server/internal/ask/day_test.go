package ask

import (
	"strings"
	"testing"
	"time"
)

func TestRulePlanDayReferences(t *testing.T) {
	loc := jakarta(t)
	saturday := time.Date(2026, 12, 19, 10, 0, 0, 0, loc)
	monday := time.Date(2026, 12, 14, 8, 0, 0, 0, loc)
	third := time.Date(2026, 12, 3, 9, 0, 0, 0, loc)
	march := time.Date(2026, 3, 5, 9, 0, 0, 0, loc)
	january := time.Date(2026, 1, 5, 9, 0, 0, 0, loc)

	tests := []struct {
		name     string
		today    time.Time
		text     string
		from, to string
	}{
		{"hari senin", saturday, "check transaksi hari senin", "2026-12-14", "2026-12-14"},
		{"bare senin", saturday, "senin", "2026-12-14", "2026-12-14"},
		{"senin on a monday is today", monday, "transaksi hari senin", "2026-12-14", "2026-12-14"},
		{"sabtu on a saturday is today", saturday, "transaksi sabtu", "2026-12-19", "2026-12-19"},
		{"senin lalu is the monday just past", saturday, "transaksi senin lalu", "2026-12-14", "2026-12-14"},
		{"senin lalu on a monday is a week ago", monday, "transaksi senin lalu", "2026-12-07", "2026-12-07"},
		{"senin kemarin", saturday, "cek transaksi senin kemarin", "2026-12-14", "2026-12-14"},
		{"senin yang lalu", saturday, "transaksi senin yang lalu", "2026-12-14", "2026-12-14"},
		{"senin minggu lalu", saturday, "transaksi senin minggu lalu", "2026-12-07", "2026-12-07"},
		{"senin pekan lalu", saturday, "transaksi senin pekan lalu", "2026-12-07", "2026-12-07"},
		{"senin minggu ini", saturday, "transaksi senin minggu ini", "2026-12-14", "2026-12-14"},
		{"senin ini", saturday, "transaksi senin ini", "2026-12-14", "2026-12-14"},
		{"selasa", saturday, "pengeluaran selasa", "2026-12-15", "2026-12-15"},
		{"rabu", saturday, "transaksi hari rabu", "2026-12-16", "2026-12-16"},
		{"kamis lalu", saturday, "kamis lalu", "2026-12-17", "2026-12-17"},
		{"jumat", saturday, "transaksi jumat", "2026-12-18", "2026-12-18"},
		{"jum'at", saturday, "transaksi jum'at", "2026-12-18", "2026-12-18"},
		{"jumat kemarin is yesterday", saturday, "transaksi jumat kemarin", "2026-12-18", "2026-12-18"},
		{"jumat minggu lalu", saturday, "transaksi jumat minggu lalu", "2026-12-11", "2026-12-11"},
		{"sabtu lalu", saturday, "transaksi sabtu lalu", "2026-12-12", "2026-12-12"},
		{"hari minggu", saturday, "pengeluaran hari minggu", "2026-12-13", "2026-12-13"},
		{"hari minggu lalu", saturday, "transaksi hari minggu lalu", "2026-12-13", "2026-12-13"},
		{"hari minggu ini", saturday, "transaksi hari minggu ini", "2026-12-20", "2026-12-20"},
		{"bare minggu is sunday", saturday, "transaksi minggu", "2026-12-13", "2026-12-13"},
		{"ahad", saturday, "transaksi ahad", "2026-12-13", "2026-12-13"},
		{"monday", saturday, "what did I spend on monday?", "2026-12-14", "2026-12-14"},
		{"last monday", saturday, "transactions last monday", "2026-12-14", "2026-12-14"},
		{"monday last week", saturday, "transactions monday last week", "2026-12-07", "2026-12-07"},
		{"monday this week", saturday, "spending monday this week", "2026-12-14", "2026-12-14"},
		{"this monday", saturday, "transactions this monday", "2026-12-14", "2026-12-14"},
		{"sunday", saturday, "spending sunday", "2026-12-13", "2026-12-13"},
		{"minggu lalu stays week", saturday, "transaksi minggu lalu", "2026-12-07", "2026-12-13"},
		{"minggu kemarin stays week", saturday, "pengeluaran minggu kemarin", "2026-12-07", "2026-12-13"},
		{"minggu yang lalu stays week", saturday, "pengeluaran minggu yang lalu", "2026-12-07", "2026-12-13"},
		{"minggu ini stays week", saturday, "pengeluaran minggu ini", "2026-12-14", "2026-12-20"},
		{"n minggu terakhir stays week", saturday, "pengeluaran 2 minggu terakhir", "2026-12-06", "2026-12-19"},
		{"minggu depan is not sunday", saturday, "pengeluaran minggu depan", "2026-12-01", "2026-12-31"},
		{"per minggu is not sunday", saturday, "pengeluaran per minggu bulan ini", "2026-12-01", "2026-12-31"},
		{"tanggal 15", saturday, "check transaksi tanggal 15", "2026-12-15", "2026-12-15"},
		{"tgl 1", saturday, "tgl 1", "2026-12-01", "2026-12-01"},
		{"tgl. 15", saturday, "transaksi tgl. 15", "2026-12-15", "2026-12-15"},
		{"tanggal today", saturday, "transaksi tanggal 19", "2026-12-19", "2026-12-19"},
		{"tanggal 3 kemarin", saturday, "transaksi tanggal 3 kemarin", "2026-12-03", "2026-12-03"},
		{"future day means last month", saturday, "transaksi tanggal 25", "2026-11-25", "2026-11-25"},
		{"month boundary", third, "check transaksi tanggal 15", "2026-11-15", "2026-11-15"},
		{"invalid day clamps", saturday, "transaksi tanggal 31", "2026-11-30", "2026-11-30"},
		{"invalid day clamps to february", march, "transaksi tanggal 30", "2026-02-28", "2026-02-28"},
		{"previous month crosses year", january, "transaksi tanggal 20", "2025-12-20", "2025-12-20"},
		{"tanggal bulan lalu", saturday, "transaksi tanggal 15 bulan lalu", "2026-11-15", "2026-11-15"},
		{"day and short month", saturday, "transaksi 15 des", "2026-12-15", "2026-12-15"},
		{"future day and month means last year", saturday, "transaksi 20 des", "2025-12-20", "2025-12-20"},
		{"tanggal with month name", saturday, "transaksi tanggal 15 november", "2026-11-15", "2026-11-15"},
		{"tanggal with month and year", saturday, "transaksi tanggal 15 desember 2025", "2025-12-15", "2025-12-15"},
		{"slash date", saturday, "transaksi 15/12", "2026-12-15", "2026-12-15"},
		{"dash date", saturday, "transaksi 15-12", "2026-12-15", "2026-12-15"},
		{"slash date with year", saturday, "transaksi 15/12/2025", "2025-12-15", "2025-12-15"},
		{"slash date clamps", saturday, "transaksi 31/11", "2026-11-30", "2026-11-30"},
		{"tanggal range", saturday, "pengeluaran tanggal 1 sampai 15", "2026-12-01", "2026-12-15"},
		{"tanggal range across months", saturday, "pengeluaran tgl 25-5", "2026-11-25", "2026-12-05"},
		{"weekday range", saturday, "pengeluaran dari senin sampai rabu", "2026-12-14", "2026-12-16"},
		{"day out of range is ignored", saturday, "pengeluaran tanggal 45", "2026-12-01", "2026-12-31"},
		{"iso date still works", saturday, "transaksi 2026-12-10", "2026-12-10", "2026-12-10"},
		{"hari ini still works", saturday, "transaksi hari ini", "2026-12-19", "2026-12-19"},
		{"kemarin still works", saturday, "berapa pengeluaran kemarin?", "2026-12-18", "2026-12-18"},
		{"month name still works", saturday, "pengeluaran november?", "2026-11-01", "2026-11-30"},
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

func TestRulePlanDayMetrics(t *testing.T) {
	today := time.Date(2026, 12, 19, 10, 0, 0, 0, jakarta(t))
	tests := []struct {
		text    string
		metric  string
		typ     string
		groupBy string
	}{
		{"check transaksi hari senin", MetricList, TypeAll, GroupNone},
		{"cek transaksi tanggal 15", MetricList, TypeAll, GroupNone},
		{"chek transaksi kemarin", MetricList, TypeAll, GroupNone},
		{"lihat pemasukan hari senin", MetricList, TypeIncome, GroupNone},
		{"tampilkan pengeluaran tgl 1", MetricList, TypeExpense, GroupNone},
		{"transaksi minggu lalu", MetricList, TypeAll, GroupNone},
		{"apa aja transaksi hari jumat?", MetricList, TypeAll, GroupNone},
		{"pengeluaran hari minggu", MetricList, TypeExpense, GroupNone},
		{"tgl 1", MetricList, TypeAll, GroupNone},
		{"senin lalu", MetricList, TypeAll, GroupNone},
		{"transaksi hari ini", MetricList, TypeAll, GroupNone},
		{"berapa pengeluaran hari senin?", MetricSum, TypeExpense, GroupNone},
		{"total pengeluaran tanggal 15", MetricSum, TypeExpense, GroupNone},
		{"berapa total pengeluaran hari ini?", MetricSum, TypeExpense, GroupNone},
		{"how much did I spend on monday?", MetricSum, TypeExpense, GroupNone},
		{"pengeluaran minggu ini", MetricSum, TypeExpense, GroupNone},
		{"cek tagihan bulan ini", MetricBills, TypeBill, GroupNone},
		{"cek saldo", MetricBalance, TypeAll, GroupNone},
		{"pengeluaran per minggu bulan ini", MetricBreakdown, TypeExpense, GroupWeek},
		{"minggu mana yang paling boros bulan ini?", MetricMax, TypeExpense, GroupWeek},
		{"transaksi terbesar hari senin", MetricMax, TypeExpense, GroupNone},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			p := RulePlan(tt.text, nil, testContext(t, today))
			if p.Metric != tt.metric || p.Type != tt.typ || p.GroupBy != tt.groupBy {
				t.Errorf("RulePlan(%q) = metric %s type %s group %s, want %s %s %s",
					tt.text, p.Metric, p.Type, p.GroupBy, tt.metric, tt.typ, tt.groupBy)
			}
		})
	}

	c := testContext(t, today)
	if p := RulePlan("check transaksi hari senin", nil, c); p.Limit != DayListLimit {
		t.Errorf("single-day list limit = %d, want %d", p.Limit, DayListLimit)
	}
	if p := RulePlan("transaksi minggu lalu", nil, c); p.Limit != DefaultLimit {
		t.Errorf("week list limit = %d, want %d", p.Limit, DefaultLimit)
	}
	if p := RulePlan("transaksi buat parkir hari senin", nil, c); p.Q != "parkir" {
		t.Errorf("day list search = %q, want parkir", p.Q)
	}

	history := []Turn{
		{Role: "user", Text: "check transaksi hari senin"},
		{Role: "assistant", Text: "Transaksi Senin, 14 Des 2026: 3 transaksi."},
	}
	p := RulePlan("kalau selasa?", history, c)
	if p.Metric != MetricList || p.Type != TypeAll || p.From != "2026-12-15" || p.To != "2026-12-15" {
		t.Errorf("weekday follow-up = %+v", p)
	}
	history = []Turn{
		{Role: "user", Text: "berapa pengeluaran minggu ini?"},
		{Role: "assistant", Text: "Pengeluaran minggu ini Rp686.000."},
	}
	p = RulePlan("kalau kemarin?", history, c)
	if p.Metric != MetricSum || p.Type != TypeExpense || p.From != "2026-12-18" {
		t.Errorf("sum follow-up = %+v", p)
	}
}

func TestClassifyDayReferences(t *testing.T) {
	tests := []struct {
		text string
		want Intent
	}{
		{"check transaksi hari senin", IntentQuestion},
		{"check transaksi tanggal 15", IntentQuestion},
		{"transaksi minggu lalu", IntentQuestion},
		{"pengeluaran hari minggu", IntentQuestion},
		{"tgl 1", IntentQuestion},
		{"tanggal 15?", IntentQuestion},
		{"senin lalu", IntentQuestion},
		{"hari minggu", IntentQuestion},
		{"last monday", IntentQuestion},
		{"makan 20rb hari senin", IntentTransaction},
		{"bensin 50rb tgl 15", IntentTransaction},
		{"makan siang senin", IntentUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := Classify(tt.text); got != tt.want {
				t.Errorf("Classify(%q) = %s, want %s", tt.text, got, tt.want)
			}
		})
	}
}

func TestTemplateAnswerDayList(t *testing.T) {
	day := Facts{
		Today:  "2026-12-19",
		Metric: MetricList,
		Type:   TypeAll,
		Period: &Period{From: "2026-12-14", To: "2026-12-14", Label: "Senin, 14 Des 2026", Days: 1},
		Result: &Result{Total: 759000, Count: 4},
		Totals: &PeriodTotals{Income: 500000, Spending: 259000, Count: 4},
		Transactions: []Tx{
			{Date: "2026-12-14", Type: "expense", Amount: 34000, Category: "Transport", Note: "Ojol ke kantor"},
			{Date: "2026-12-14", Type: "income", Amount: 500000, Category: "Bonus"},
			{Date: "2026-12-14", Type: "expense", Amount: 151000, Category: "Entertain", Merchant: "Bioskop"},
		},
	}
	got := TemplateAnswer(day)
	want := "Transaksi Senin, 14 Des 2026: 4 transaksi. Keluar Rp259.000, masuk Rp500.000.\n" +
		"1. Transport · Rp34.000 · Ojol ke kantor\n" +
		"2. Bonus (pemasukan) · Rp500.000\n" +
		"3. Entertain · Rp151.000 · Bioskop\n" +
		"Masih ada 1 transaksi lainnya."
	if got != want {
		t.Errorf("day list =\n%s\nwant\n%s", got, want)
	}

	yesterday := day
	yesterday.Period = &Period{From: "2026-12-18", To: "2026-12-18", Days: 1}
	yesterday.Result = &Result{Count: 0}
	yesterday.Totals = &PeriodTotals{}
	yesterday.Transactions = nil
	if got := TemplateAnswer(yesterday); got != "Tidak ada transaksi kemarin (Jumat, 18 Des 2026)." {
		t.Errorf("empty yesterday = %q", got)
	}
	empty := yesterday
	empty.Period = &Period{From: "2026-12-14", To: "2026-12-14", Days: 1}
	if got := TemplateAnswer(empty); got != "Tidak ada transaksi pada Senin, 14 Des 2026." {
		t.Errorf("empty day = %q", got)
	}

	spend := Facts{
		Today:        "2026-12-19",
		Metric:       MetricList,
		Type:         TypeExpense,
		Period:       &Period{From: "2026-12-13", To: "2026-12-13", Days: 1},
		Result:       &Result{Total: 120000, Count: 1},
		Transactions: []Tx{{Date: "2026-12-13", Type: "bill", Amount: 120000, Category: "Internet"}},
	}
	if got := TemplateAnswer(spend); got != "Pengeluaran Minggu, 13 Des 2026: 1 transaksi. Total Rp120.000.\n1. Internet · Rp120.000" {
		t.Errorf("typed day list = %q", got)
	}

	week := Facts{
		Today:        "2026-12-19",
		Metric:       MetricList,
		Type:         TypeAll,
		Period:       &Period{From: "2026-12-07", To: "2026-12-13", Label: "minggu lalu (7–13 Des 2026)", Days: 7},
		Result:       &Result{Count: 9},
		Totals:       &PeriodTotals{Income: 0, Spending: 900000, Count: 9},
		Transactions: []Tx{{Date: "2026-12-13", Type: "expense", Amount: 50000, Category: "Food", Note: "Makan"}},
	}
	got = TemplateAnswer(week)
	for _, want := range []string{"Transaksi minggu lalu (7–13 Des 2026): 9 transaksi. Keluar Rp900.000, masuk Rp0.", "1 terbaru:", "1. 13 Des · Food · Rp50.000 — Makan"} {
		if !strings.Contains(got, want) {
			t.Errorf("week list %q missing %q", got, want)
		}
	}
}

func TestAnchorDates(t *testing.T) {
	c := Context{Today: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)}
	wrong := Plan{Metric: MetricList, Type: TypeAll, From: "2026-12-07", To: "2026-12-07"}
	if p := AnchorDates(wrong, "transaksi senin kemarin", nil, c); p.From != "2026-12-14" || p.To != "2026-12-14" || p.Metric != MetricList {
		t.Errorf("weekday anchor = %+v", p)
	}
	if p := AnchorDates(wrong, "cek transaksi tanggal 15", nil, c); p.From != "2026-12-15" || p.To != "2026-12-15" {
		t.Errorf("day-of-month anchor = %+v", p)
	}
	week := Plan{Metric: MetricSum, Type: TypeExpense, From: "2026-12-07", To: "2026-12-13"}
	if p := AnchorDates(week, "pengeluaran minggu lalu", nil, c); p != week {
		t.Errorf("week question changed: %+v", p)
	}
	cmp := Plan{Metric: MetricCompare, From: "2026-12-14", To: "2026-12-14", CompareFrom: "2026-12-15", CompareTo: "2026-12-15"}
	if p := AnchorDates(cmp, "bandingkan senin dan selasa", nil, c); p != cmp {
		t.Errorf("compare plan changed: %+v", p)
	}
}
