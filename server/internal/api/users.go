package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"wallt/server/internal/store"
)

var emailPattern = mustEmailPattern()

func mustEmailPattern() *regexp.Regexp {
	return regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
}

func validEmail(value string) bool {
	return len(value) <= 254 && emailPattern.MatchString(value)
}

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.db.ListUsers(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (a *App) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if name == "" || len(name) > 100 {
		validationError(w, "name is required (max 100 characters)", "name")
		return
	}
	if !validEmail(email) {
		validationError(w, "a valid email is required", "email")
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 200 {
		validationError(w, "password must be between 8 and 200 characters", "password")
		return
	}
	if _, _, err := a.db.UserByEmail(r.Context(), email); err == nil {
		writeError(w, http.StatusConflict, "email_taken", "email is already used", "email")
		return
	} else if !isNoRows(err) {
		a.serverError(w, r, err)
		return
	}
	user, err := a.db.CreateUser(r.Context(), email, name, req.Password, "admin")
	if err != nil {
		if errors.Is(err, store.ErrEmailTaken) {
			writeError(w, http.StatusConflict, "email_taken", "email is already used", "email")
			return
		}
		a.serverError(w, r, err)
		return
	}
	owner, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &owner.ID, store.AuditEntry{Action: "user.create", Entity: "users", EntityID: user.ID, Detail: user.Email})
	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (a *App) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid user id", "id")
		return
	}
	target, err := a.db.UserByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "user not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if target.Role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden", "owner account cannot be changed here", "")
		return
	}
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	name := strings.TrimSpace(req.Name)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if name != "" && len(name) > 100 {
		validationError(w, "name is too long", "name")
		return
	}
	if email != "" && !validEmail(email) {
		validationError(w, "a valid email is required", "email")
		return
	}
	if req.Password != "" && (len(req.Password) < 8 || len(req.Password) > 200) {
		validationError(w, "password must be between 8 and 200 characters", "password")
		return
	}
	user, err := a.db.UpdateUser(r.Context(), id, name, email, req.Password)
	if err != nil {
		if errors.Is(err, store.ErrEmailTaken) {
			writeError(w, http.StatusConflict, "email_taken", "email is already used", "email")
			return
		}
		a.serverError(w, r, err)
		return
	}
	owner, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &owner.ID, store.AuditEntry{Action: "user.update", Entity: "users", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *App) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid user id", "id")
		return
	}
	current, _ := userFrom(r.Context())
	if id == current.ID {
		writeError(w, http.StatusForbidden, "forbidden", "you cannot delete your own account", "")
		return
	}
	target, err := a.db.UserByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "user not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if target.Role != "admin" {
		writeError(w, http.StatusForbidden, "forbidden", "owner account cannot be deleted", "")
		return
	}
	n, err := a.db.DeleteAdmin(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n == 0 {
		notFound(w, "user not found")
		return
	}
	_ = a.db.Audit(r.Context(), &current.ID, store.AuditEntry{Action: "user.delete", Entity: "users", EntityID: id, Detail: target.Email})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": n})
}
