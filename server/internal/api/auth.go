package api

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"wallt/server/internal/store"
)

const (
	sessionCookieName = "wallt_session"
	sessionTTL        = 7 * 24 * time.Hour
	dummyBcryptHash   = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
)

type sessionClaims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

type rateBucket struct {
	count int
	reset time.Time
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*rateBucket
	limit   int
	window  time.Duration
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{buckets: map[string]*rateBucket{}, limit: limit, window: window}
}

func (l *rateLimiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.pruneLocked(now)
	b, ok := l.buckets[key]
	if !ok {
		return false
	}
	if now.After(b.reset) {
		delete(l.buckets, key)
		return false
	}
	return b.count >= l.limit
}

func (l *rateLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	b, ok := l.buckets[key]
	if !ok || now.After(b.reset) {
		l.buckets[key] = &rateBucket{count: 1, reset: now.Add(l.window)}
		return
	}
	b.count++
}

func (l *rateLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
}

func (l *rateLimiter) pruneLocked(now time.Time) {
	if len(l.buckets) < 5000 {
		return
	}
	for k, b := range l.buckets {
		if now.After(b.reset) {
			delete(l.buckets, k)
		}
	}
}

func (a *App) loginRateKey(r *http.Request, email string) string {
	return clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(email))
}

func (a *App) issueSession(u store.User) (string, time.Time, error) {
	now := time.Now()
	expires := now.Add(sessionTTL)
	claims := sessionClaims{
		Email: u.Email,
		Role:  u.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconvFormatInt(u.ID),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			ExpiresAt: jwt.NewNumericDate(expires),
			Issuer:    "wallt",
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(a.cfg.JWTSecret))
	return signed, expires, err
}

func strconvFormatInt(v int64) string {
	const digits = "0123456789"
	if v == 0 {
		return "0"
	}
	buf := make([]byte, 0, 20)
	for v > 0 {
		buf = append(buf, digits[v%10])
		v /= 10
	}
	for i, j := 0, len(buf)-1; i < j; i, j = i+1, j-1 {
		buf[i], buf[j] = buf[j], buf[i]
	}
	return string(buf)
}

func (a *App) parseSession(tokenString string) (int64, error) {
	claims := &sessionClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(a.cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("wallt"))
	if err != nil || !token.Valid {
		return 0, errors.New("invalid session")
	}
	id, err := strconvParseInt(claims.Subject)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid session subject")
	}
	return id, nil
}

func strconvParseInt(s string) (int64, error) {
	var n int64
	if s == "" {
		return 0, errors.New("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errors.New("invalid")
		}
		n = n*10 + int64(r-'0')
		if n > 1<<62 {
			return 0, errors.New("overflow")
		}
	}
	return n, nil
}

func (a *App) setSessionCookie(w http.ResponseWriter, r *http.Request, value string, expires time.Time) {
	cookie := &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecureFor(isHTTPS(r)),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	}
	http.SetCookie(w, cookie)
}

func (a *App) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.CookieSecureFor(isHTTPS(r)),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

func (a *App) requireAuth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required", "")
			return
		}
		userID, err := a.parseSession(cookie.Value)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "invalid or expired session", "")
			return
		}
		user, err := a.db.UserByID(r.Context(), userID)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "invalid or expired session", "")
			return
		}
		next(w, r.WithContext(withUser(r.Context(), user)))
	})
}

func (a *App) requireOwner(next http.HandlerFunc) http.Handler {
	return a.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFrom(r.Context())
		if !ok || user.Role != "owner" {
			writeError(w, http.StatusForbidden, "forbidden", "owner access required", "")
			return
		}
		next(w, r)
	})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large", "")
			return
		}
		validationError(w, err.Error(), "")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		validationError(w, "email and password are required", "email")
		return
	}
	if len(req.Password) > 200 {
		validationError(w, "password is too long", "password")
		return
	}
	key := a.loginRateKey(r, email)
	if a.limiter.blocked(key) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many login attempts, try again later", "")
		return
	}
	user, hash, err := a.db.UserByEmail(r.Context(), email)
	if err != nil {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyBcryptHash), []byte(req.Password))
		a.limiter.fail(key)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password", "")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)); err != nil {
		a.limiter.fail(key)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password", "")
		return
	}
	a.limiter.reset(key)
	token, expires, err := a.issueSession(user)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.setSessionCookie(w, r, token, expires)
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	a.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "authentication required", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *App) handlePassword(w http.ResponseWriter, r *http.Request) {
	user, _ := userFrom(r.Context())
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		validationError(w, "current_password and new_password are required", "current_password")
		return
	}
	if len(req.NewPassword) < 8 || len(req.NewPassword) > 200 {
		validationError(w, "new_password must be between 8 and 200 characters", "new_password")
		return
	}
	_, hash, err := a.db.UserByEmail(r.Context(), user.Email)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect", "current_password")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `UPDATE users SET password_hash = ? WHERE id = ?`, string(newHash), user.ID); err != nil {
		a.serverError(w, r, err)
		return
	}
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "password.change", Entity: "users", EntityID: user.ID})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
