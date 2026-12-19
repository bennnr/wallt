package store_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	seedpkg "wallt/server/internal/seed"
	"wallt/server/internal/store"
)

func TestImportSeedCountsAndTotals(t *testing.T) {
	ledger, err := seedpkg.Parse()
	if err != nil {
		t.Fatalf("parse embedded ledger: %v", err)
	}
	if len(ledger.Transactions) == 0 || len(ledger.Bills) == 0 || len(ledger.DayNotes) == 0 {
		t.Fatal("embedded ledger must contain transactions, bills and day notes")
	}

	type key struct{ month, typ string }
	wantSums := map[key]int64{}
	wantTypes := map[string]int{}
	billCategories := map[string]bool{}
	for _, b := range ledger.Bills {
		billCategories[strings.ToLower(b.Category)] = true
	}
	billMonths := map[string]bool{}
	for _, tx := range ledger.Transactions {
		typ := strings.ToLower(tx.Type)
		if strings.EqualFold(tx.Group, "Bills") {
			typ = "bill"
			if billCategories[strings.ToLower(tx.Category)] {
				billMonths[strings.ToLower(tx.Category)+"|"+tx.Date[:7]] = true
			}
		}
		wantSums[key{tx.Date[:7], typ}] += tx.Amount
		wantTypes[typ]++
	}
	noteDates := map[string]bool{}
	for _, n := range ledger.DayNotes {
		if n.Date != "" {
			noteDates[n.Date] = true
		}
	}

	db, err := store.Open(filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	result, err := db.ImportSeed(ctx)
	if err != nil {
		t.Fatalf("import seed: %v", err)
	}
	if !result.Imported {
		t.Fatal("expected first seed import to import data")
	}
	if result.Transactions != len(ledger.Transactions) {
		t.Errorf("transactions = %d, want %d", result.Transactions, len(ledger.Transactions))
	}
	if result.DayNotes != len(noteDates) {
		t.Errorf("day notes = %d, want %d", result.DayNotes, len(noteDates))
	}
	if result.Bills != len(ledger.Bills) {
		t.Errorf("bills = %d, want %d", result.Bills, len(ledger.Bills))
	}
	if result.BillPayments != len(billMonths) || result.BillPayments == 0 {
		t.Errorf("bill payments = %d, want %d (> 0)", result.BillPayments, len(billMonths))
	}

	var txCount, noteCount, billCount, budgetCount int
	for query, dest := range map[string]*int{
		`SELECT COUNT(*) FROM transactions`: &txCount,
		`SELECT COUNT(*) FROM day_notes`:    &noteCount,
		`SELECT COUNT(*) FROM bills`:        &billCount,
		`SELECT COUNT(*) FROM budgets`:      &budgetCount,
	} {
		if err := db.QueryRowContext(ctx, query).Scan(dest); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	if txCount != len(ledger.Transactions) || noteCount != len(noteDates) || billCount != len(ledger.Bills) || budgetCount != 0 {
		t.Errorf("counts tx=%d notes=%d bills=%d budgets=%d", txCount, noteCount, billCount, budgetCount)
	}

	gotSums := map[key]int64{}
	rows, err := db.QueryContext(ctx,
		`SELECT substr(date,1,7), type, SUM(amount) FROM transactions GROUP BY 1, 2`)
	if err != nil {
		t.Fatalf("aggregate transactions: %v", err)
	}
	for rows.Next() {
		var month, typ string
		var amount int64
		if err := rows.Scan(&month, &typ, &amount); err != nil {
			t.Fatalf("scan aggregate: %v", err)
		}
		gotSums[key{month, typ}] = amount
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("aggregate rows: %v", err)
	}
	if len(gotSums) != len(wantSums) {
		t.Errorf("aggregate groups = %d, want %d", len(gotSums), len(wantSums))
	}
	for k, want := range wantSums {
		if got := gotSums[k]; got != want {
			t.Errorf("%s %s = %d, want %d", k.month, k.typ, got, want)
		}
	}

	for typ, want := range wantTypes {
		var got int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions WHERE type = ?`, typ).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("type %s count = %d, want %d", typ, got, want)
		}
	}

	again, err := db.ImportSeed(ctx)
	if err != nil {
		t.Fatalf("second seed import: %v", err)
	}
	if again.Imported {
		t.Error("seed import must be idempotent and skip a non-empty database")
	}
	var batches int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM import_batches`).Scan(&batches); err != nil {
		t.Fatal(err)
	}
	if batches != 1 {
		t.Errorf("import batches = %d, want 1", batches)
	}
}
