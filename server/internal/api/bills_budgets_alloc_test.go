package api_test

import (
	"net/http"
	"testing"
)

func TestBudgetUpsertBulkAndSpent(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	food := env.createCategory(t, "Food", "expense", "Living")
	transport := env.createCategory(t, "Transport", "expense", "Living")

	status, body := env.request(t, http.MethodPut, "/api/budgets", map[string]any{
		"month": "2026-11", "category_id": food, "amount": 100000,
	})
	expectStatus(t, status, http.StatusOK, body)
	budget := object(t, decodeMap(t, body), "budget")
	budgetID := number(t, budget, "id")

	status, body = env.request(t, http.MethodPut, "/api/budgets", map[string]any{
		"month": "2026-11", "category_id": food, "amount": 150000,
	})
	expectStatus(t, status, http.StatusOK, body)
	if number(t, object(t, decodeMap(t, body), "budget"), "id") != budgetID {
		t.Error("upsert should keep the same budget row")
	}

	status, body = env.request(t, http.MethodPut, "/api/budgets/bulk", map[string]any{
		"month": "2026-11",
		"items": []map[string]any{
			{"category_id": food, "amount": 150000},
			{"category_id": transport, "amount": 50000},
		},
	})
	expectStatus(t, status, http.StatusOK, body)
	if len(decodeMap(t, body)["budgets"].([]any)) != 2 {
		t.Errorf("bulk budgets = %s", body)
	}

	env.createTransaction(t, map[string]any{
		"type": "expense", "date": "2026-11-02", "amount": 60000, "account_id": bank, "category_id": food,
	})
	status, body = env.request(t, http.MethodGet, "/api/budgets?month=2026-11", nil)
	expectStatus(t, status, http.StatusOK, body)
	for _, item := range decodeArray(t, body) {
		row := item.(map[string]any)
		if int64(row["category_id"].(float64)) == food && int64(row["spent"].(float64)) != 60000 {
			t.Errorf("Food spent = %v, want 60000", row["spent"])
		}
	}

	status, body = env.request(t, http.MethodPut, "/api/budgets", map[string]any{
		"month": "bad", "category_id": food, "amount": 1,
	})
	expectStatus(t, status, http.StatusBadRequest, body)
}

func TestBillPayIdempotentAndUnpay(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	pln := env.createCategory(t, "PLN", "expense", "Bills")
	status, body := env.request(t, http.MethodPost, "/api/bills", map[string]any{
		"name": "PLN", "amount": 500000, "category_id": pln, "account_id": bank,
		"due_day": 10, "recurrence": "monthly", "active": true,
	})
	expectStatus(t, status, http.StatusCreated, body)
	billID := number(t, object(t, decodeMap(t, body), "bill"), "id")

	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/pay", map[string]any{"month": "2026-11"})
	expectStatus(t, status, http.StatusCreated, body)
	firstTx := number(t, object(t, decodeMap(t, body), "transaction"), "id")
	firstBill := object(t, decodeMap(t, body), "bill")
	if firstBill["status"] != "paid" {
		t.Errorf("bill status = %v", firstBill["status"])
	}

	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/pay", map[string]any{"month": "2026-11", "amount": 999999})
	expectStatus(t, status, http.StatusOK, body)
	secondTx := number(t, object(t, decodeMap(t, body), "transaction"), "id")
	if secondTx != firstTx {
		t.Errorf("pay was not idempotent: first=%d second=%d", firstTx, secondTx)
	}
	var billCount int
	if err := env.db.QueryRow("SELECT COUNT(*) FROM transactions WHERE type='bill'").Scan(&billCount); err != nil {
		t.Fatal(err)
	}
	if billCount != 1 {
		t.Errorf("bill transactions = %d, want 1", billCount)
	}

	status, body = env.request(t, http.MethodGet, "/api/bills?month=2026-11", nil)
	expectStatus(t, status, http.StatusOK, body)
	bills := decodeArray(t, body)
	if len(bills) != 1 || bills[0].(map[string]any)["status"] != "paid" {
		t.Errorf("bills list = %v", bills)
	}

	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/unpay", map[string]any{"month": "2026-11"})
	expectStatus(t, status, http.StatusOK, body)
	if err := env.db.QueryRow("SELECT COUNT(*) FROM transactions WHERE type='bill'").Scan(&billCount); err != nil {
		t.Fatal(err)
	}
	if billCount != 0 {
		t.Errorf("bill transactions after unpay = %d", billCount)
	}
	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/unpay", map[string]any{"month": "2026-11"})
	expectStatus(t, status, http.StatusOK, body)

	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/pay", map[string]any{
		"month": "2026-11", "date": "2026-12-01",
	})
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = env.request(t, http.MethodPost, "/api/bills/999999/pay", map[string]any{"month": "2026-11"})
	expectStatus(t, status, http.StatusNotFound, body)
}

func TestAllocationPreviewApplyAndRules(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 10000000)
	savings := env.createAccount(t, "Tabungan", "savings", 0)
	emergency := env.createAccount(t, "Darurat", "savings", 0)

	status, body := env.request(t, http.MethodPost, "/api/allocations", map[string]any{
		"name": "Tabungan", "kind": "percent", "value": 2000, "target_account_id": savings, "priority": 1,
	})
	expectStatus(t, status, http.StatusCreated, body)
	percentRule := number(t, object(t, decodeMap(t, body), "rule"), "id")
	status, body = env.request(t, http.MethodPost, "/api/allocations", map[string]any{
		"name": "Darurat", "kind": "fixed", "value": 100000, "target_account_id": emergency, "priority": 2,
	})
	expectStatus(t, status, http.StatusCreated, body)

	status, body = env.request(t, http.MethodPost, "/api/allocations/preview", map[string]any{
		"amount": 1000000, "account_id": bank,
	})
	expectStatus(t, status, http.StatusOK, body)
	preview := decodeMap(t, body)
	lines := preview["lines"].([]any)
	if len(lines) != 2 {
		t.Fatalf("preview lines = %v", lines)
	}
	if int64(lines[0].(map[string]any)["amount"].(float64)) != 200000 {
		t.Errorf("percent line = %v", lines[0])
	}
	if int64(lines[1].(map[string]any)["amount"].(float64)) != 100000 {
		t.Errorf("fixed line = %v", lines[1])
	}
	if number(t, preview, "unallocated") != 700000 {
		t.Errorf("unallocated = %d", number(t, preview, "unallocated"))
	}

	status, body = env.request(t, http.MethodPost, "/api/allocations/apply", map[string]any{
		"amount": 1000000, "account_id": bank, "date": "2026-11-02",
	})
	expectStatus(t, status, http.StatusCreated, body)
	transactions := decodeMap(t, body)["transactions"].([]any)
	if len(transactions) != 2 {
		t.Fatalf("applied transactions = %v", transactions)
	}
	if got := env.accountBalance(t, bank); got != 9700000 {
		t.Errorf("bank balance = %d, want 9700000", got)
	}
	if got := env.accountBalance(t, savings); got != 200000 {
		t.Errorf("savings = %d", got)
	}
	if got := env.accountBalance(t, emergency); got != 100000 {
		t.Errorf("emergency = %d", got)
	}

	status, body = env.request(t, http.MethodPost, "/api/allocations", map[string]any{
		"name": "Self", "kind": "fixed", "value": 1000, "target_account_id": bank,
	})
	expectStatus(t, status, http.StatusCreated, body)
	selfRule := number(t, object(t, decodeMap(t, body), "rule"), "id")
	status, body = env.request(t, http.MethodPost, "/api/allocations/apply", map[string]any{
		"amount": 1000000, "account_id": bank, "date": "2026-11-02", "rule_ids": []int64{selfRule},
	})
	expectStatus(t, status, http.StatusBadRequest, body)

	status, body = env.request(t, http.MethodPatch, "/api/allocations/"+itoa(percentRule), map[string]any{
		"value": 2500, "active": false,
	})
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.request(t, http.MethodDelete, "/api/allocations/"+itoa(percentRule), nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.request(t, http.MethodGet, "/api/allocations", nil)
	expectStatus(t, status, http.StatusOK, body)
	if len(decodeArray(t, body)) != 2 {
		t.Errorf("allocation list = %s", body)
	}
}
