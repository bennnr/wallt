package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"wallt/server/internal/config"
	"wallt/server/internal/llm"
	"wallt/server/internal/store"
)

type App struct {
	db      *store.DB
	cfg     config.Config
	llm     *llm.Client
	logger  *slog.Logger
	limiter *rateLimiter
}

func New(db *store.DB, cfg config.Config, logger *slog.Logger) *App {
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(cfg.UploadDir, 0o750); err != nil {
		logger.Warn("could not create upload directory", "error", err)
	}
	return &App{
		db:      db,
		cfg:     cfg,
		llm:     llm.New(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel, cfg.LLMVisionModel, cfg.LLMTimeout),
		logger:  logger,
		limiter: newRateLimiter(10, 10*time.Minute),
	}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", a.handleHealth)
	mux.HandleFunc("GET /readyz", a.handleReady)
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)

	private := func(h http.HandlerFunc) http.Handler { return a.requireAuth(h) }
	owner := func(h http.HandlerFunc) http.Handler { return a.requireOwner(h) }
	mux.HandleFunc("POST /api/auth/logout", a.handleLogout)
	mux.Handle("GET /api/auth/me", private(a.handleMe))
	mux.Handle("POST /api/auth/password", private(a.handlePassword))
	mux.Handle("GET /api/users", owner(a.handleListUsers))
	mux.Handle("POST /api/users", owner(a.handleCreateUser))
	mux.Handle("PATCH /api/users/{id}", owner(a.handleUpdateUser))
	mux.Handle("DELETE /api/users/{id}", owner(a.handleDeleteUser))

	mux.Handle("GET /api/accounts", private(a.handleListAccounts))
	mux.Handle("POST /api/accounts", private(a.handleCreateAccount))
	mux.Handle("PATCH /api/accounts/{id}", private(a.handleUpdateAccount))
	mux.Handle("DELETE /api/accounts/{id}", private(a.handleDeleteAccount))
	mux.Handle("POST /api/accounts/{id}/transfer", private(a.handleAccountTransfer))

	mux.Handle("GET /api/categories", private(a.handleListCategories))
	mux.Handle("POST /api/categories", private(a.handleCreateCategory))
	mux.Handle("PATCH /api/categories/{id}", private(a.handleUpdateCategory))
	mux.Handle("DELETE /api/categories/{id}", private(a.handleDeleteCategory))

	mux.Handle("GET /api/transactions", private(a.handleListTransactions))
	mux.Handle("POST /api/transactions", private(a.handleCreateTransaction))
	mux.Handle("DELETE /api/transactions", private(a.handleBulkDeleteTransactions))
	mux.Handle("GET /api/transactions/{id}", private(a.handleGetTransaction))
	mux.Handle("PATCH /api/transactions/{id}", private(a.handleUpdateTransaction))
	mux.Handle("DELETE /api/transactions/{id}", private(a.handleDeleteTransaction))

	mux.Handle("GET /api/day-notes", private(a.handleListDayNotes))
	mux.Handle("PUT /api/day-notes/{date}", private(a.handlePutDayNote))

	mux.Handle("GET /api/dashboard", private(a.handleDashboard))
	mux.Handle("GET /api/review", private(a.handleReview))

	mux.Handle("GET /api/budgets", private(a.handleListBudgets))
	mux.Handle("GET /api/budgets/base", private(a.handleGetBudgetBase))
	mux.Handle("PUT /api/budgets", private(a.handleUpsertBudget))
	mux.Handle("PUT /api/budgets/base", private(a.handleSetBudgetBase))
	mux.Handle("PUT /api/budgets/bulk", private(a.handleBulkUpsertBudgets))
	mux.Handle("DELETE /api/budgets/{id}", private(a.handleDeleteBudget))

	mux.Handle("GET /api/bills", private(a.handleListBills))
	mux.Handle("POST /api/bills", private(a.handleCreateBill))
	mux.Handle("PATCH /api/bills/{id}", private(a.handleUpdateBill))
	mux.Handle("DELETE /api/bills/{id}", private(a.handleDeleteBill))
	mux.Handle("POST /api/bills/{id}/pay", private(a.handlePayBill))
	mux.Handle("POST /api/bills/{id}/unpay", private(a.handleUnpayBill))

	mux.Handle("GET /api/allocations", private(a.handleListAllocations))
	mux.Handle("POST /api/allocations", private(a.handleCreateAllocation))
	mux.Handle("PATCH /api/allocations/{id}", private(a.handleUpdateAllocation))
	mux.Handle("DELETE /api/allocations/{id}", private(a.handleDeleteAllocation))
	mux.Handle("POST /api/allocations/preview", private(a.handlePreviewAllocation))
	mux.Handle("POST /api/allocations/apply", private(a.handleApplyAllocation))

	mux.Handle("GET /api/drafts", private(a.handleListDrafts))
	mux.Handle("POST /api/drafts", private(a.handleCreateDraft))
	mux.Handle("GET /api/drafts/{id}", private(a.handleGetDraft))
	mux.Handle("PATCH /api/drafts/{id}", private(a.handlePatchDraft))
	mux.Handle("POST /api/drafts/{id}/approve", private(a.handleApproveDraft))
	mux.Handle("POST /api/drafts/{id}/reject", private(a.handleRejectDraft))
	mux.Handle("POST /api/drafts/{id}/rollback", private(a.handleRollbackDraft))

	mux.Handle("POST /api/attachments", private(a.handleCreateAttachment))
	mux.Handle("DELETE /api/attachments/{id}", private(a.handleDeleteAttachment))
	mux.Handle("GET /uploads/{name}", private(a.handleServeUpload))

	mux.Handle("POST /api/telegram/link-code", private(a.handleLinkCode))
	mux.Handle("GET /api/telegram/links", private(a.handleListTelegramLinks))
	mux.Handle("DELETE /api/telegram/links/{id}", private(a.handleDeleteTelegramLink))

	mux.Handle("GET /api/export", private(a.handleExport))
	mux.Handle("GET /api/backup", private(a.handleBackup))
	mux.Handle("POST /api/import", private(a.handleImport))
	mux.Handle("GET /api/stats", private(a.handleStats))
	mux.Handle("POST /api/ask", private(a.handleAsk))

	bot := func(h http.HandlerFunc) http.Handler { return a.requireBot(h) }
	mux.Handle("POST /api/bot/link", bot(a.handleBotLink))
	mux.Handle("GET /api/bot/link-status", bot(a.handleBotLinkStatus))
	mux.Handle("POST /api/bot/interpret", bot(a.handleBotInterpret))
	mux.Handle("POST /api/bot/ask", bot(a.handleBotAsk))
	mux.Handle("GET /api/bot/drafts", bot(a.handleBotListDrafts))
	mux.Handle("POST /api/bot/drafts/{id}/approve", bot(a.handleBotApproveDraft))
	mux.Handle("POST /api/bot/drafts/{id}/reject", bot(a.handleBotRejectDraft))
	mux.Handle("PATCH /api/bot/drafts/{id}/rows/{rowId}", bot(a.handleBotPatchRow))
	mux.Handle("GET /api/bot/today", bot(a.handleBotToday))
	mux.Handle("GET /api/bot/summary", bot(a.handleBotSummary))
	mux.Handle("GET /api/bot/accounts", bot(a.handleBotAccounts))
	mux.Handle("GET /api/bot/categories", bot(a.handleBotCategories))

	var h http.Handler = mux
	h = a.recoverer(h)
	h = a.securityHeaders(h)
	h = a.requestLogger(h)
	return h
}

type apiError struct {
	Error apiErrorBody `json:"error"`
}

type apiErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message, field string) {
	writeJSON(w, status, apiError{Error: apiErrorBody{Code: code, Message: message, Field: field}})
}

func validationError(w http.ResponseWriter, message, field string) {
	writeError(w, http.StatusBadRequest, "validation_error", message, field)
}

func notFound(w http.ResponseWriter, message string) {
	writeError(w, http.StatusNotFound, "not_found", message, "")
}

func conflict(w http.ResponseWriter, message string) {
	writeError(w, http.StatusConflict, "conflict", message, "")
}

func (a *App) serverError(w http.ResponseWriter, r *http.Request, err error) {
	a.logger.Error("request failed", "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", "")
}

func (a *App) decodeJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 2 << 20
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errBodyTooLarge
		}
		if errors.Is(err, io.EOF) {
			return errors.New("request body is required")
		}
		return errors.New("invalid json body")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("request body must contain a single json object")
	}
	return nil
}

var errBodyTooLarge = errors.New("request body too large")

func (a *App) now() time.Time {
	return time.Now().In(a.cfg.Location)
}

func (a *App) today() string {
	return a.now().Format("2006-01-02")
}

func (a *App) currentMonth() string {
	return a.now().Format("2006-01")
}

func isNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}

func parseID(r *http.Request, name string) (int64, bool) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func parseDateStrict(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Format("2006-01-02") != s {
		return "", false
	}
	return s, true
}

func parseMonthStrict(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 7 {
		return "", false
	}
	t, err := time.Parse("2006-01", s)
	if err != nil || t.Format("2006-01") != s {
		return "", false
	}
	return s, true
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
		return xr
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		if isHTTPS(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

func (a *App) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.status == 0 {
			rec.status = http.StatusOK
		}
		a.logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"bytes", rec.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", clientIP(r),
		)
	})
}

func (a *App) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				a.logger.Error("panic recovered", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", "")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type contextKey int

const userContextKey contextKey = 1

func withUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(ctx, userContextKey, u)
}

func userFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(userContextKey).(store.User)
	return u, ok
}
