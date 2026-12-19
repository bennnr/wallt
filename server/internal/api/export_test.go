package api_test

import (
	"bytes"
	"net/http"
	"testing"
)

func TestExportImportDedupeBackupAndStats(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 0)
	food := env.createCategory(t, "Food", "expense", "Living")
	env.createTransaction(t, map[string]any{
		"type": "expense", "date": "2026-11-02", "amount": 25000,
		"account_id": bank, "category_id": food, "note": "local",
	})

	status, body := env.request(t, http.MethodGet, "/api/export", nil)
	expectStatus(t, status, http.StatusOK, body)
	exported := decodeMap(t, body)
	if number(t, exported, "version") != 1 {
		t.Errorf("export version = %v", exported["version"])
	}
	if len(exported["accounts"].([]any)) != 1 || len(exported["categories"].([]any)) != 1 || len(exported["transactions"].([]any)) != 1 {
		t.Errorf("export shape = %v", exported)
	}

	payload := map[string]any{
		"data": map[string]any{
			"accounts": []map[string]any{
				{"id": 1, "name": "Imported", "type": "cash", "initial_balance": 0},
			},
			"categories": []map[string]any{
				{"id": 1, "name": "ImportedFood", "kind": "expense", "group": "Living"},
			},
			"transactions": []map[string]any{
				{"external_id": "ext-1", "type": "expense", "date": "2026-11-01", "amount": 12345, "account_id": 1, "category_id": 1, "note": "imported"},
			},
			"day_notes": []map[string]any{
				{"date": "2026-11-01", "note": "imported note"},
			},
			"budgets": []map[string]any{
				{"month": "2026-11", "category_id": 1, "amount": 10000},
			},
			"bills": []map[string]any{
				{"name": "ImportedBill", "amount": 50000, "category_id": 1, "account_id": 1, "due_day": 1, "recurrence": "monthly", "active": true},
			},
			"allocation_rules": []map[string]any{
				{"name": "ImpRule", "kind": "fixed", "value": 1000, "target_account_id": 1, "priority": 0, "active": true},
			},
		},
	}
	status, body = env.request(t, http.MethodPost, "/api/import", payload)
	expectStatus(t, status, http.StatusOK, body)
	first := object(t, decodeMap(t, body), "imported")
	if number(t, first, "accounts") != 1 || number(t, first, "categories") != 1 || number(t, first, "transactions") != 1 {
		t.Errorf("first import = %v", first)
	}
	if number(t, first, "bills") != 1 || number(t, first, "budgets") != 1 || number(t, first, "allocation_rules") != 1 {
		t.Errorf("first import related counts = %v", first)
	}

	status, body = env.request(t, http.MethodPost, "/api/import", payload)
	expectStatus(t, status, http.StatusOK, body)
	second := object(t, decodeMap(t, body), "imported")
	if number(t, second, "transactions") != 0 || number(t, second, "skipped") == 0 {
		t.Errorf("second import should dedupe by external_id: %v", second)
	}

	status, body = env.request(t, http.MethodGet, "/api/transactions?q=imported", nil)
	expectStatus(t, status, http.StatusOK, body)
	if number(t, decodeMap(t, body), "total") != 1 {
		t.Errorf("imported transaction count = %s", body)
	}

	status, body = env.request(t, http.MethodGet, "/api/backup", nil)
	expectStatus(t, status, http.StatusOK, body)
	if !bytes.HasPrefix(body, []byte("SQLite format 3\x00")) {
		t.Errorf("backup does not look like sqlite (len=%d)", len(body))
	}

	status, body = env.request(t, http.MethodGet, "/api/stats", nil)
	expectStatus(t, status, http.StatusOK, body)
	stats := decodeMap(t, body)
	if number(t, stats, "transactions") != 2 || number(t, stats, "accounts") != 2 || number(t, stats, "categories") != 2 {
		t.Errorf("stats = %v", stats)
	}
	if number(t, stats, "db_bytes") <= 0 {
		t.Errorf("db_bytes = %v", stats["db_bytes"])
	}
	if stats["last_backup_at"] == nil || stats["last_backup_at"] == "" {
		t.Errorf("last_backup_at = %v", stats["last_backup_at"])
	}
}
