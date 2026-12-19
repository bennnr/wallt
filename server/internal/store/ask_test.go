package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"wallt/server/internal/store"
)

type askFixture struct {
	db        *store.DB
	main      int64
	wallet    int64
	savings   int64
	food      int64
	transport int64
	utilities int64
}

func newAskFixture(t *testing.T) askFixture {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "ask.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	insertID := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.ExecContext(ctx, query, args...)
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	f := askFixture{db: db}
	f.main = insertID(`INSERT INTO accounts (name, type, initial_balance, created_at) VALUES ('Utama', 'bank', 1000000, ?)`, now)
	f.wallet = insertID(`INSERT INTO accounts (name, type, initial_balance, created_at) VALUES ('Dompet', 'cash', 0, ?)`, now)
	f.savings = insertID(`INSERT INTO accounts (name, type, initial_balance, created_at) VALUES ('Tabungan', 'savings', 0, ?)`, now)
	f.food = insertID(`INSERT INTO categories (name, kind, group_name, created_at) VALUES ('Food', 'expense', 'Living', ?)`, now)
	f.transport = insertID(`INSERT INTO categories (name, kind, group_name, created_at) VALUES ('Transport', 'expense', 'Living', ?)`, now)
	f.utilities = insertID(`INSERT INTO categories (name, kind, group_name, created_at) VALUES ('Listrik', 'expense', 'Bills', ?)`, now)
	salary := insertID(`INSERT INTO categories (name, kind, group_name, created_at) VALUES ('Gaji', 'income', 'Income', ?)`, now)

	tx := func(typ, date string, amount, account int64, to, category any, note, merchant string) {
		t.Helper()
		insertID(`INSERT INTO transactions (type, date, amount, account_id, to_account_id, category_id, note, merchant, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, typ, date, amount, account, to, category, note, merchant, now, now)
	}
	tx("income", "2026-12-01", 10000000, f.main, nil, salary, "gajian", "")
	tx("expense", "2026-12-14", 25000, f.wallet, nil, f.food, "makan siang", "warteg")
	tx("expense", "2026-12-14", 15000, f.wallet, nil, f.food, "kopi susu", "kedai kopi")
	tx("expense", "2026-12-16", 50000, f.main, nil, f.transport, "bensin", "")
	tx("bill", "2026-12-16", 300000, f.main, nil, f.utilities, "token listrik", "")
	tx("saving", "2026-12-16", 500000, f.main, f.savings, nil, "nabung", "")
	tx("transfer", "2026-12-17", 200000, f.main, f.wallet, nil, "isi dompet", "")
	tx("expense", "2026-12-17", 120000, f.wallet, nil, f.food, "makan malam keluarga", "")
	tx("expense", "2026-12-09", 40000, f.wallet, nil, f.food, "kopi", "kedai kopi")
	tx("expense", "2026-11-28", 75000, f.main, nil, f.transport, "ojek", "")
	return f
}

func TestTypeTotals(t *testing.T) {
	f := newAskFixture(t)
	got, err := f.db.TypeTotals(context.Background(), store.TxQuery{From: "2026-12-14", To: "2026-12-20"})
	if err != nil {
		t.Fatalf("type totals: %v", err)
	}
	if got.Expense != 210000 || got.ExpenseCount != 4 || got.Bills != 300000 || got.BillsCount != 1 ||
		got.Saving != 500000 || got.Transfer != 200000 || got.Income != 0 {
		t.Errorf("week totals = %+v", got)
	}
	if got.Spending() != 510000 || got.Net() != -1010000 || got.Count() != 7 {
		t.Errorf("derived = spending %d net %d count %d", got.Spending(), got.Net(), got.Count())
	}

	month, err := f.db.TypeTotals(context.Background(), store.TxQuery{From: "2026-12-01", To: "2026-12-31", AccountID: &f.wallet})
	if err != nil {
		t.Fatalf("type totals: %v", err)
	}
	if month.Expense != 200000 || month.Transfer != 200000 || month.Income != 0 {
		t.Errorf("wallet month totals = %+v", month)
	}
}

func TestTransactionStatsFilters(t *testing.T) {
	f := newAskFixture(t)
	ctx := context.Background()
	spending := []string{"expense", "bill"}

	got, err := f.db.TransactionStats(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got.Count != 6 || got.Sum != 550000 || got.Max != 300000 || got.Min != 15000 {
		t.Errorf("december spending = %+v", got)
	}

	got, err = f.db.TransactionStats(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending, CategoryIDs: []int64{f.food}})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got.Count != 4 || got.Sum != 200000 {
		t.Errorf("food = %+v", got)
	}

	got, err = f.db.TransactionStats(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending, Query: "KOPI"})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got.Count != 2 || got.Sum != 55000 {
		t.Errorf("kopi = %+v", got)
	}

	got, err = f.db.TransactionStats(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", MinAmount: 100000})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if got.Count != 5 {
		t.Errorf("min amount count = %d, want 5", got.Count)
	}

	if _, err := f.db.TransactionStats(ctx, store.TxQuery{Types: []string{"expense'; DROP TABLE transactions; --"}}); err == nil {
		t.Error("invalid type must be rejected")
	}
}

func TestGroupTransactions(t *testing.T) {
	f := newAskFixture(t)
	ctx := context.Background()
	spending := []string{"expense", "bill"}

	byCategory, err := f.db.GroupTransactions(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending}, "category", "amount_desc", 5)
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	if len(byCategory) != 3 || byCategory[0].Label != "Listrik" || byCategory[0].Amount != 300000 ||
		byCategory[1].Label != "Food" || byCategory[1].Amount != 200000 || byCategory[1].Count != 4 {
		t.Errorf("by category = %+v", byCategory)
	}

	byWeek, err := f.db.GroupTransactions(ctx, store.TxQuery{From: "2026-11-01", To: "2026-12-31", Types: spending}, "week", "key_asc", 0)
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	want := []store.TxGroup{
		{Key: "2026-11-23", Label: "2026-11-23", Amount: 75000, Count: 1},
		{Key: "2026-12-07", Label: "2026-12-07", Amount: 40000, Count: 1},
		{Key: "2026-12-14", Label: "2026-12-14", Amount: 510000, Count: 5},
	}
	if len(byWeek) != len(want) {
		t.Fatalf("by week = %+v", byWeek)
	}
	for i := range want {
		if byWeek[i] != want[i] {
			t.Errorf("week %d = %+v, want %+v", i, byWeek[i], want[i])
		}
	}

	byDay, err := f.db.GroupTransactions(ctx, store.TxQuery{From: "2026-12-14", To: "2026-12-20", Types: spending}, "day", "amount_desc", 1)
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	if len(byDay) != 1 || byDay[0].Key != "2026-12-16" || byDay[0].Amount != 350000 {
		t.Errorf("top day = %+v", byDay)
	}

	byAccount, err := f.db.GroupTransactions(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending}, "account", "amount_desc", 5)
	if err != nil {
		t.Fatalf("group: %v", err)
	}
	if len(byAccount) != 2 || byAccount[0].Label != "Utama" || byAccount[0].Amount != 350000 {
		t.Errorf("by account = %+v", byAccount)
	}

	if _, err := f.db.GroupTransactions(ctx, store.TxQuery{}, "1; DROP TABLE x", "", 5); err == nil {
		t.Error("invalid group must be rejected")
	}
}

func TestTransactionBriefs(t *testing.T) {
	f := newAskFixture(t)
	ctx := context.Background()
	spending := []string{"expense", "bill"}

	biggest, err := f.db.TransactionBriefs(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending}, "amount_desc", 2)
	if err != nil {
		t.Fatalf("briefs: %v", err)
	}
	if len(biggest) != 2 || biggest[0].Amount != 300000 || biggest[0].Category != "Listrik" || biggest[1].Amount != 120000 || biggest[1].Account != "Dompet" {
		t.Errorf("biggest = %+v", biggest)
	}

	recent, err := f.db.TransactionBriefs(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31"}, "date_desc", 3)
	if err != nil {
		t.Fatalf("briefs: %v", err)
	}
	if len(recent) != 3 || recent[0].Date != "2026-12-17" || recent[2].Date != "2026-12-16" {
		t.Errorf("recent = %+v", recent)
	}

	smallest, err := f.db.TransactionBriefs(ctx, store.TxQuery{From: "2026-12-01", To: "2026-12-31", Types: spending}, "amount_asc", 1)
	if err != nil {
		t.Fatalf("briefs: %v", err)
	}
	if len(smallest) != 1 || smallest[0].Amount != 15000 || smallest[0].Merchant != "kedai kopi" {
		t.Errorf("smallest = %+v", smallest)
	}
}
