package api_test

import (
	"net/http"
	"testing"
)

func TestTransactionCRUDFiltersPaginationAndBulkDelete(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	food := env.createCategory(t, "Food", "expense", "Living")
	income := env.createCategory(t, "Gaji", "income", "Income")

	first := env.createTransaction(t, map[string]any{
		"type": "expense", "date": "2026-11-02", "amount": 25000,
		"account_id": bank, "category_id": food, "note": "makan siang", "merchant": "warteg",
	})
	env.createTransaction(t, map[string]any{
		"type": "income", "date": "2026-11-01", "amount": 100000,
		"account_id": bank, "category_id": income,
	})
	env.createTransaction(t, map[string]any{
		"type": "expense", "date": "2026-10-31", "amount": 50000,
		"account_id": bank, "category_id": food,
	})
	if first["type"] != "expense" || first["account"] == nil || first["category"] == nil {
		t.Fatalf("transaction missing embedded objects: %v", first)
	}

	status, body := env.request(t, http.MethodGet, "/api/transactions?from=2026-11-01&to=2026-11-30", nil)
	expectStatus(t, status, http.StatusOK, body)
	list := decodeMap(t, body)
	if number(t, list, "total") != 2 || len(list["items"].([]any)) != 2 {
		t.Errorf("unexpected list: %v", list)
	}

	status, body = env.request(t, http.MethodGet, "/api/transactions?type=expense", nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "total") != 2 {
		t.Errorf("expense filter failed: %s", body)
	}
	status, body = env.request(t, http.MethodGet, "/api/transactions?category_id="+itoa(food), nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "total") != 2 {
		t.Errorf("category filter failed: %s", body)
	}
	status, body = env.request(t, http.MethodGet, "/api/transactions?account_id="+itoa(bank), nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "total") != 3 {
		t.Errorf("account filter failed: %s", body)
	}
	status, body = env.request(t, http.MethodGet, "/api/transactions?q=warteg", nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "total") != 1 {
		t.Errorf("q filter failed: %s", body)
	}
	status, body = env.request(t, http.MethodGet, "/api/transactions?limit=1&offset=1", nil)
	expectStatus(t, status, http.StatusOK, body)
	page := decodeMap(t, body)
	if number(t, page, "total") != 3 || number(t, page, "limit") != 1 || number(t, page, "offset") != 1 || len(page["items"].([]any)) != 1 {
		t.Errorf("pagination failed: %v", page)
	}

	id := int64(first["id"].(float64))
	status, body = env.request(t, http.MethodGet, "/api/transactions/"+itoa(id), nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.request(t, http.MethodPatch, "/api/transactions/"+itoa(id), map[string]any{
		"amount": 30000, "note": "makan malam", "merchant": "sederhana",
	})
	expectStatus(t, status, http.StatusOK, body)
	patched := object(t, decodeMap(t, body), "transaction")
	if int64(patched["amount"].(float64)) != 30000 || patched["note"] != "makan malam" {
		t.Errorf("patch failed: %v", patched)
	}

	status, body = env.request(t, http.MethodDelete, "/api/transactions/"+itoa(id), nil)
	expectStatus(t, status, http.StatusOK, body)
	status, body = env.request(t, http.MethodGet, "/api/transactions/"+itoa(id), nil)
	expectStatus(t, status, http.StatusNotFound, body)

	ids := make([]int64, 0, 3)
	for i := 0; i < 3; i++ {
		tx := env.createTransaction(t, map[string]any{
			"type": "expense", "date": "2026-11-03", "amount": 1000 + i,
			"account_id": bank, "category_id": food,
		})
		ids = append(ids, int64(tx["id"].(float64)))
	}
	status, body = env.request(t, http.MethodDelete, "/api/transactions?ids="+itoa(ids[0])+","+itoa(ids[1])+","+itoa(ids[2]), nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "deleted") != 3 {
		t.Errorf("bulk delete failed: %s", body)
	}

	status, body = env.request(t, http.MethodPost, "/api/transactions", map[string]any{
		"type": "expense", "date": "2026-11-02", "amount": 0, "account_id": bank, "category_id": food,
	})
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = env.request(t, http.MethodPost, "/api/transactions", map[string]any{
		"type": "transfer", "date": "2026-11-02", "amount": 1000, "account_id": bank,
	})
	expectStatus(t, status, http.StatusBadRequest, body)
	status, body = env.request(t, http.MethodPost, "/api/transactions", map[string]any{
		"type": "expense", "date": "nope", "amount": 1000, "account_id": bank, "category_id": food,
	})
	expectStatus(t, status, http.StatusBadRequest, body)
}

func TestDashboardTotalsBillsAndTransferExclusion(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	savings := env.createAccount(t, "Tabungan", "savings", 0)
	food := env.createCategory(t, "Food", "expense", "Living")
	income := env.createCategory(t, "Gaji", "income", "Income")
	pln := env.createCategory(t, "PLN", "expense", "Bills")

	env.createTransaction(t, map[string]any{
		"type": "income", "date": "2026-11-01", "amount": 1000000,
		"account_id": bank, "category_id": income,
	})
	env.createTransaction(t, map[string]any{
		"type": "expense", "date": "2026-11-02", "amount": 200000,
		"account_id": bank, "category_id": food, "note": "makan",
	})
	env.createTransaction(t, map[string]any{
		"type": "transfer", "date": "2026-11-02", "amount": 100000,
		"account_id": bank, "to_account_id": savings,
	})

	status, body := env.request(t, http.MethodPut, "/api/budgets", map[string]any{
		"month": "2026-11", "category_id": food, "amount": 100000,
	})
	expectStatus(t, status, http.StatusOK, body)

	status, body = env.request(t, http.MethodPost, "/api/bills", map[string]any{
		"name": "PLN", "amount": 300000, "category_id": pln, "account_id": bank,
		"due_day": 5, "recurrence": "monthly", "active": true,
	})
	expectStatus(t, status, http.StatusCreated, body)
	billID := number(t, object(t, decodeMap(t, body), "bill"), "id")
	status, body = env.request(t, http.MethodPost, "/api/bills/"+itoa(billID)+"/pay", map[string]any{
		"month": "2026-11", "date": "2026-11-02",
	})
	expectStatus(t, status, http.StatusCreated, body)

	status, body = env.request(t, http.MethodGet, "/api/dashboard?month=2026-11", nil)
	expectStatus(t, status, http.StatusOK, body)
	dash := decodeMap(t, body)
	summary := object(t, dash, "summary")
	checks := map[string]int64{
		"income":       1000000,
		"expense":      200000,
		"bills":        300000,
		"saving":       0,
		"net":          500000,
		"budget_total": 100000,
		"spent_total":  200000,
		"remaining":    -100000,
	}
	for key, want := range checks {
		if got := number(t, summary, key); got != want {
			t.Errorf("summary.%s = %d, want %d", key, got, want)
		}
	}
	if number(t, summary, "safe_to_spend") != 500000 {
		t.Errorf("safe_to_spend = %d, want 500000", number(t, summary, "safe_to_spend"))
	}

	cats := dash["categories"].([]any)
	var foodRow map[string]any
	for _, item := range cats {
		row := item.(map[string]any)
		if int64(row["category_id"].(float64)) == food {
			foodRow = row
		}
	}
	if foodRow == nil {
		t.Fatalf("Food category row missing: %v", cats)
	}
	if int64(foodRow["budget"].(float64)) != 100000 || int64(foodRow["spent"].(float64)) != 200000 || int64(foodRow["pct"].(float64)) != 200 {
		t.Errorf("category budget row = %v", foodRow)
	}
	daily := dash["daily"].([]any)
	if len(daily) != 30 {
		t.Errorf("daily rows = %d, want 30", len(daily))
	}
	day1 := daily[0].(map[string]any)
	if int64(day1["income"].(float64)) != 1000000 || int64(day1["expense"].(float64)) != 0 {
		t.Errorf("day 1 = %v", day1)
	}
	day2 := daily[1].(map[string]any)
	if int64(day2["expense"].(float64)) != 500000 || int64(day2["income"].(float64)) != 0 {
		t.Errorf("day 2 = %v", day2)
	}
	weekly := dash["weekly"].([]any)
	if len(weekly) != 5 {
		t.Errorf("weekly rows = %d, want 5", len(weekly))
	}
	if int64(weekly[0].(map[string]any)["expense"].(float64)) != 500000 {
		t.Errorf("week 1 = %v", weekly[0])
	}
	bills := dash["bills"].([]any)
	if len(bills) != 1 {
		t.Fatalf("bills = %v", bills)
	}
	bill := bills[0].(map[string]any)
	if bill["status"] != "paid" {
		t.Errorf("bill status = %v", bill["status"])
	}
	if bill["transaction_id"] == nil {
		t.Error("bill transaction_id is nil")
	}
	recent := dash["recent"].([]any)
	if len(recent) != 4 {
		t.Errorf("recent = %d, want 4", len(recent))
	}
	insights := dash["insights"].([]any)
	found := false
	for _, insight := range insights {
		if s, ok := insight.(string); ok && len(s) > 0 {
			found = true
		}
	}
	if !found {
		t.Error("expected at least one insight")
	}

	status, body = env.request(t, http.MethodGet, "/api/dashboard?month=2026-11&account_id="+itoa(bank), nil)
	expectStatus(t, status, http.StatusOK, body)
	filtered := object(t, decodeMap(t, body), "summary")
	if number(t, filtered, "expense") != 200000 {
		t.Errorf("account-filtered dashboard = %v", filtered)
	}
}
