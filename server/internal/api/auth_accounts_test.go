package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAuthLoginMeLogoutAndCookie(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.request(t, http.MethodPost, "/api/auth/login", map[string]string{
		"email": "owner@example.com", "password": "wrong-password",
	})
	expectStatus(t, status, http.StatusUnauthorized, body)
	if decodeMap(t, body)["error"].(map[string]any)["code"] != "invalid_credentials" {
		t.Errorf("unexpected error body: %s", body)
	}

	payload, _ := json.Marshal(map[string]string{"email": "owner@example.com", "password": "password123"})
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, env.srv.URL+"/api/auth/login", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	setCookie := strings.Join(resp.Header.Values("Set-Cookie"), "\n")
	if !strings.Contains(setCookie, "wallt_session=") || !strings.Contains(setCookie, "HttpOnly") || !strings.Contains(setCookie, "SameSite=Lax") {
		t.Errorf("unexpected Set-Cookie: %s", setCookie)
	}

	status, body = env.request(t, http.MethodGet, "/api/auth/me", nil)
	expectStatus(t, status, http.StatusOK, body)
	user := object(t, decodeMap(t, body), "user")
	if user["email"] != "owner@example.com" || user["role"] != "owner" {
		t.Errorf("unexpected user: %v", user)
	}

	status, body = env.request(t, http.MethodPost, "/api/auth/logout", nil)
	expectStatus(t, status, http.StatusOK, body)
	env.cookie = nil
	status, body = env.request(t, http.MethodGet, "/api/auth/me", nil)
	expectStatus(t, status, http.StatusUnauthorized, body)
}

func TestPasswordChange(t *testing.T) {
	env := newTestEnv(t)
	status, body := env.request(t, http.MethodPost, "/api/auth/password", map[string]string{
		"current_password": "password123",
		"new_password":     "new-password-456",
	})
	expectStatus(t, status, http.StatusOK, body)

	env.cookie = nil
	status, body = env.request(t, http.MethodPost, "/api/auth/login", map[string]string{
		"email": "owner@example.com", "password": "password123",
	})
	expectStatus(t, status, http.StatusUnauthorized, body)
	status, body = env.request(t, http.MethodPost, "/api/auth/login", map[string]string{
		"email": "owner@example.com", "password": "new-password-456",
	})
	expectStatus(t, status, http.StatusOK, body)
}

func TestAccountsBalancesTransferAndDeleteRules(t *testing.T) {
	env := newTestEnv(t)
	bank := env.createAccount(t, "Utama", "bank", 100000)
	savings := env.createAccount(t, "Tabungan", "savings", 0)
	incomeCat := env.createCategory(t, "Gaji", "income", "Income")
	expenseCat := env.createCategory(t, "Food", "expense", "Living")

	if got := env.accountBalance(t, bank); got != 100000 {
		t.Fatalf("initial bank balance = %d", got)
	}
	date := "2026-11-02"
	env.createTransaction(t, map[string]any{
		"type": "income", "date": date, "amount": 50000, "account_id": bank, "category_id": incomeCat,
	})
	env.createTransaction(t, map[string]any{
		"type": "expense", "date": date, "amount": 20000, "account_id": bank, "category_id": expenseCat,
	})
	env.createTransaction(t, map[string]any{
		"type": "transfer", "date": date, "amount": 30000, "account_id": bank, "to_account_id": savings,
	})
	if got := env.accountBalance(t, bank); got != 100000 {
		t.Errorf("bank balance = %d, want 100000", got)
	}
	if got := env.accountBalance(t, savings); got != 30000 {
		t.Errorf("savings balance = %d, want 30000", got)
	}

	status, body := env.request(t, http.MethodPost, "/api/accounts/"+itoa(bank)+"/transfer", map[string]any{
		"to_account_id": savings, "amount": 10000, "date": date, "note": "top up",
	})
	expectStatus(t, status, http.StatusCreated, body)
	tx := object(t, decodeMap(t, body), "transaction")
	if tx["type"] != "transfer" || int64(tx["amount"].(float64)) != 10000 {
		t.Errorf("unexpected transfer: %v", tx)
	}
	if got := env.accountBalance(t, bank); got != 90000 {
		t.Errorf("bank balance after transfer = %d", got)
	}
	if got := env.accountBalance(t, savings); got != 40000 {
		t.Errorf("savings balance after transfer = %d", got)
	}

	status, body = env.request(t, http.MethodPost, "/api/accounts/"+itoa(bank)+"/transfer", map[string]any{
		"to_account_id": bank, "amount": 1000, "date": date,
	})
	expectStatus(t, status, http.StatusBadRequest, body)

	status, body = env.request(t, http.MethodDelete, "/api/accounts/"+itoa(bank), nil)
	expectStatus(t, status, http.StatusConflict, body)

	status, body = env.request(t, http.MethodPatch, "/api/accounts/"+itoa(savings), map[string]any{
		"name": "Tabungan Baru", "goal_amount": 10000000, "archived": true,
	})
	expectStatus(t, status, http.StatusOK, body)
	acc := object(t, decodeMap(t, body), "account")
	if acc["name"] != "Tabungan Baru" || acc["archived"] != true {
		t.Errorf("unexpected patched account: %v", acc)
	}

	temp := env.createAccount(t, "Temporary", "cash", 0)
	status, body = env.request(t, http.MethodDelete, "/api/accounts/"+itoa(temp), nil)
	expectStatus(t, status, http.StatusOK, body)

	status, body = env.request(t, http.MethodPost, "/api/accounts", map[string]any{
		"name": "Bad", "type": "invalid",
	})
	expectStatus(t, status, http.StatusBadRequest, body)
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	negative := v < 0
	if negative {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
