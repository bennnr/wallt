package api

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"math/big"
	"net/http"
	"strings"
	"time"

	"wallt/server/internal/store"
)

const linkCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func (a *App) requireBot(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provided := r.Header.Get("X-Bot-Token")
		expected := a.cfg.BotAPIToken
		if len(provided) == 0 || len(expected) == 0 || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeError(w, http.StatusUnauthorized, "unauthorized", "invalid bot token", "")
			return
		}
		next(w, r)
	})
}

func (a *App) handleLinkCode(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r.Context())
	code, err := randomLinkCode(8)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	now := time.Now()
	expires := now.Add(10 * time.Minute)
	if _, err := a.db.ExecContext(r.Context(),
		`INSERT INTO link_codes (code, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		code, user.ID, expires.Format(time.RFC3339), now.Format(time.RFC3339)); err != nil {
		a.serverError(w, r, err)
		return
	}
	username := strings.TrimPrefix(strings.TrimSpace(a.cfg.BotUsername), "@")
	if username == "" {
		username = "wallt_bot"
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"code":       code,
		"expires_at": expires.Format(time.RFC3339),
		"deep_link":  "https://t.me/" + username + "?start=" + code,
	})
}

func randomLinkCode(length int) (string, error) {
	var b strings.Builder
	max := big.NewInt(int64(len(linkCodeAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(linkCodeAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func (a *App) handleListTelegramLinks(w http.ResponseWriter, r *http.Request) {
	links, err := a.db.ListTelegramLinks(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, links)
}

func (a *App) handleDeleteTelegramLink(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid link id", "id")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM telegram_links WHERE id = ?`, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		notFound(w, "telegram link not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "telegram.unlink", Entity: "telegram_links", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleBotLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code           string `json:"code"`
		TelegramUserID int64  `json:"telegram_user_id"`
		ChatID         int64  `json:"chat_id"`
		Username       string `json:"username"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	if len(code) < 4 || len(code) > 16 || req.TelegramUserID <= 0 {
		validationError(w, "code and telegram_user_id are required", "code")
		return
	}
	username, ok := trimString(req.Username, 100)
	if !ok {
		validationError(w, "username is too long", "username")
		return
	}
	limitKey := clientIP(r) + "|bot-link"
	if a.limiter.blocked(limitKey) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many link attempts, try again later", "")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	var userID int64
	var expiresAt string
	var usedAt sql.NullString
	err = tx.QueryRowContext(r.Context(),
		`SELECT user_id, expires_at, used_at FROM link_codes WHERE code = ?`, code).
		Scan(&userID, &expiresAt, &usedAt)
	if err == sql.ErrNoRows || (err == nil && usedAt.Valid) {
		a.limiter.fail(limitKey)
		writeError(w, http.StatusUnprocessableEntity, "invalid_code", "link code is invalid or already used", "code")
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil || time.Now().After(expires) {
		a.limiter.fail(limitKey)
		writeError(w, http.StatusUnprocessableEntity, "invalid_code", "link code has expired", "code")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := tx.ExecContext(r.Context(), `UPDATE link_codes SET used_at = ? WHERE code = ?`, now, code); err != nil {
		a.serverError(w, r, err)
		return
	}
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO telegram_links (telegram_user_id, chat_id, username, user_id, created_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(telegram_user_id) DO UPDATE SET chat_id = excluded.chat_id, username = excluded.username,
		   user_id = excluded.user_id, created_at = excluded.created_at`,
		req.TelegramUserID, req.ChatID, username, userID, now); err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	user, err := a.db.UserByID(r.Context(), userID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	_ = a.db.Audit(r.Context(), &userID, store.AuditEntry{Action: "telegram.link", Entity: "telegram_links", Detail: username})
	writeJSON(w, http.StatusOK, map[string]any{"linked": true, "user": user})
}

func (a *App) handleBotLinkStatus(w http.ResponseWriter, r *http.Request) {
	var telegramID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("telegram_user_id")); raw != "" {
		id, err := strconvParseInt(raw)
		if err != nil || id <= 0 {
			validationError(w, "telegram_user_id must be a positive integer", "telegram_user_id")
			return
		}
		telegramID = id
	} else {
		id, err := botHeaderID(r)
		if err != nil {
			validationError(w, "telegram_user_id is required", "telegram_user_id")
			return
		}
		telegramID = id
	}
	ownerID, err := a.db.TelegramOwner(r.Context(), telegramID)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, map[string]bool{"linked": false})
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, err := a.db.UserByID(r.Context(), ownerID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"linked": true, "user": user})
}

func botHeaderID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.Header.Get("X-Telegram-Id"))
	if raw == "" {
		return 0, sql.ErrNoRows
	}
	id, err := strconvParseInt(raw)
	if err != nil || id <= 0 {
		return 0, sql.ErrNoRows
	}
	return id, nil
}

func (a *App) botOwner(r *http.Request) (store.User, *serviceError) {
	telegramID, err := botHeaderID(r)
	if err != nil {
		return store.User{}, &serviceError{Status: http.StatusBadRequest, Code: "validation_error", Message: "X-Telegram-Id header is required", Field: "X-Telegram-Id"}
	}
	return a.botOwnerByTelegramID(r, telegramID)
}

func (a *App) botOwnerByTelegramID(r *http.Request, telegramID int64) (store.User, *serviceError) {
	if telegramID <= 0 {
		return store.User{}, &serviceError{Status: http.StatusBadRequest, Code: "validation_error", Message: "telegram_user_id is required", Field: "telegram_user_id"}
	}
	ownerID, err := a.db.TelegramOwner(r.Context(), telegramID)
	if err == sql.ErrNoRows {
		return store.User{}, &serviceError{Status: http.StatusForbidden, Code: "not_linked", Message: "telegram account is not linked"}
	}
	if err != nil {
		return store.User{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	user, err := a.db.UserByID(r.Context(), ownerID)
	if err != nil {
		return store.User{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	return user, nil
}
