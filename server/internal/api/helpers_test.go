package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"wallt/server/internal/api"
	"wallt/server/internal/config"
	"wallt/server/internal/store"
)

type testEnv struct {
	app    *api.App
	db     *store.DB
	srv    *httptest.Server
	cfg    config.Config
	cookie *http.Cookie
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWith(t, nil)
}

func newTestEnvWith(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		Port:          8080,
		DBPath:        filepath.Join(dir, "wallt.db"),
		UploadDir:     filepath.Join(dir, "uploads"),
		JWTSecret:     "0123456789abcdef0123456789abcdef",
		AdminEmail:    "owner@example.com",
		AdminPassword: "password123",
		AdminName:     "Owner",
		CookieSecure:  config.CookieSecureFalse,
		PublicBaseURL: "https://example.test",
		BotAPIToken:   "bot-test-token-123",
		BotUsername:   "wallt_test_bot",
		LLMModel:      "test-text-model",
		LLMTimeout:    2 * time.Second,
		SeedOnEmpty:   false,
		Location:      time.UTC,
		TZ:            "UTC",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := db.EnsureAdmin(context.Background(), cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := api.New(db, cfg, logger)
	srv := httptest.NewServer(app.Handler())
	env := &testEnv{app: app, db: db, srv: srv, cfg: cfg}
	t.Cleanup(func() {
		srv.Close()
		db.Close()
	})
	if err := env.login("owner@example.com", "password123"); err != nil {
		t.Fatalf("login: %v", err)
	}
	return env
}

func (e *testEnv) request(t *testing.T, method, path string, body any) (int, []byte) {
	return e.requestWithHeaders(t, method, path, body, nil)
}

func (e *testEnv) requestWithHeaders(t *testing.T, method, path string, body any, headers map[string]string) (int, []byte) {
	t.Helper()
	var reader io.Reader
	switch v := body.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(v)
	default:
		payload, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, e.srv.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		if _, ok := body.([]byte); !ok {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if e.cookie != nil {
		req.AddCookie(e.cookie)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, data
}

func (e *testEnv) login(email, password string) error {
	payload, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.srv.URL+"/api/auth/login", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &loginError{status: resp.StatusCode}
	}
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "wallt_session" {
			e.cookie = cookie
		}
	}
	if e.cookie == nil {
		return &loginError{status: http.StatusInternalServerError}
	}
	return nil
}

type loginError struct{ status int }

func (e *loginError) Error() string {
	return "login failed with status " + http.StatusText(e.status)
}

func decodeMap(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode json object: %v (%s)", err, string(data))
	}
	return out
}

func decodeArray(t *testing.T, data []byte) []any {
	t.Helper()
	var out []any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode json array: %v (%s)", err, string(data))
	}
	return out
}

func number(t *testing.T, m map[string]any, key string) int64 {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing key %q in %v", key, m)
	}
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("key %q is not a number: %T", key, v)
	}
	return int64(f)
}

func object(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key]
	if !ok {
		t.Fatalf("missing key %q in %v", key, m)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("key %q is not an object: %T", key, v)
	}
	return obj
}

func expectStatus(t *testing.T, got, want int, body []byte) {
	t.Helper()
	if got != want {
		t.Fatalf("status = %d, want %d: %s", got, want, string(body))
	}
}

func (e *testEnv) createAccount(t *testing.T, name, typ string, initial int64) int64 {
	t.Helper()
	status, body := e.request(t, http.MethodPost, "/api/accounts", map[string]any{
		"name": name, "type": typ, "initial_balance": initial,
	})
	expectStatus(t, status, http.StatusCreated, body)
	return number(t, object(t, decodeMap(t, body), "account"), "id")
}

func (e *testEnv) createCategory(t *testing.T, name, kind, group string) int64 {
	t.Helper()
	status, body := e.request(t, http.MethodPost, "/api/categories", map[string]any{
		"name": name, "kind": kind, "group": group,
	})
	expectStatus(t, status, http.StatusCreated, body)
	return number(t, object(t, decodeMap(t, body), "category"), "id")
}

func (e *testEnv) createTransaction(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	status, body := e.request(t, http.MethodPost, "/api/transactions", payload)
	expectStatus(t, status, http.StatusCreated, body)
	return object(t, decodeMap(t, body), "transaction")
}

func (e *testEnv) accountBalance(t *testing.T, id int64) int64 {
	t.Helper()
	status, body := e.request(t, http.MethodGet, "/api/accounts", nil)
	expectStatus(t, status, http.StatusOK, body)
	for _, item := range decodeArray(t, body) {
		acc := item.(map[string]any)
		if int64(acc["id"].(float64)) == id {
			return int64(acc["balance"].(float64))
		}
	}
	t.Fatalf("account %d not found", id)
	return 0
}

func (e *testEnv) upload(t *testing.T, path, filename string, content []byte) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	_ = writer.Close()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, e.srv.URL+path, &buf)
	if err != nil {
		t.Fatalf("new upload request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if e.cookie != nil {
		req.AddCookie(e.cookie)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

func (e *testEnv) botHeaders(telegramID string) map[string]string {
	h := map[string]string{"X-Bot-Token": e.cfg.BotAPIToken}
	if telegramID != "" {
		h["X-Telegram-Id"] = telegramID
	}
	return h
}

var pngBytes = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52}
