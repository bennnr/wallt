package api

import (
	"net/http"
	"strings"
	"time"

	"wallt/server/internal/store"
)

type categoryInput struct {
	Name        *string `json:"name"`
	Kind        *string `json:"kind"`
	Group       *string `json:"group"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
	Color       *string `json:"color"`
	Archived    *bool   `json:"archived"`
}

func (a *App) handleListCategories(w http.ResponseWriter, r *http.Request) {
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kind != "" && !validCategoryKind(kind) {
		validationError(w, "kind must be expense, income, or saving", "kind")
		return
	}
	includeArchived := r.URL.Query().Get("include_archived") == "true"
	categories, err := a.db.ListCategories(r.Context(), kind, includeArchived)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (a *App) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var in categoryInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		validationError(w, "name is required", "name")
		return
	}
	if in.Kind == nil {
		validationError(w, "kind is required", "kind")
		return
	}
	name, ok := trimString(*in.Name, 100)
	if !ok || name == "" {
		validationError(w, "name must be between 1 and 100 characters", "name")
		return
	}
	kind := strings.ToLower(strings.TrimSpace(*in.Kind))
	if !validCategoryKind(kind) {
		validationError(w, "kind must be expense, income, or saving", "kind")
		return
	}
	group := "Other"
	if in.Group != nil {
		group, ok = trimString(*in.Group, 100)
		if !ok {
			validationError(w, "group is too long", "group")
			return
		}
		if group == "" {
			group = "Other"
		}
	}
	description := ""
	if in.Description != nil {
		description, ok = trimString(*in.Description, 500)
		if !ok {
			validationError(w, "description is too long", "description")
			return
		}
	}
	icon := ""
	if in.Icon != nil {
		icon, ok = trimString(*in.Icon, 50)
		if !ok {
			validationError(w, "icon is too long", "icon")
			return
		}
	}
	color := ""
	if in.Color != nil {
		color = strings.TrimSpace(*in.Color)
		if !validColor(color) {
			validationError(w, "color must be a hex color like #fca5a5", "color")
			return
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, 0, ?)`,
		name, kind, group, description, icon, color, now)
	if err != nil {
		if isConstraint(err) {
			conflict(w, "a category with that name and kind already exists")
			return
		}
		a.serverError(w, r, err)
		return
	}
	id, _ := res.LastInsertId()
	category, err := a.db.CategoryByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "category.create", Entity: "categories", EntityID: id})
	writeJSON(w, http.StatusCreated, map[string]any{"category": category})
}

func (a *App) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid category id", "id")
		return
	}
	current, err := a.db.CategoryByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "category not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	var in categoryInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	name := current.Name
	if in.Name != nil {
		name, ok = trimString(*in.Name, 100)
		if !ok || name == "" {
			validationError(w, "name must be between 1 and 100 characters", "name")
			return
		}
	}
	kind := current.Kind
	if in.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*in.Kind))
		if !validCategoryKind(kind) {
			validationError(w, "kind must be expense, income, or saving", "kind")
			return
		}
	}
	group := current.Group
	if in.Group != nil {
		group, ok = trimString(*in.Group, 100)
		if !ok {
			validationError(w, "group is too long", "group")
			return
		}
		if group == "" {
			group = "Other"
		}
	}
	description := current.Description
	if in.Description != nil {
		description, ok = trimString(*in.Description, 500)
		if !ok {
			validationError(w, "description is too long", "description")
			return
		}
	}
	icon := current.Icon
	if in.Icon != nil {
		icon, ok = trimString(*in.Icon, 50)
		if !ok {
			validationError(w, "icon is too long", "icon")
			return
		}
	}
	color := current.Color
	if in.Color != nil {
		color = strings.TrimSpace(*in.Color)
		if !validColor(color) {
			validationError(w, "color must be a hex color like #fca5a5", "color")
			return
		}
	}
	archived := current.Archived
	if in.Archived != nil {
		archived = *in.Archived
	}
	archivedInt := 0
	if archived {
		archivedInt = 1
	}
	_, err = a.db.ExecContext(r.Context(),
		`UPDATE categories SET name = ?, kind = ?, group_name = ?, description = ?, icon = ?, color = ?, archived = ? WHERE id = ?`,
		name, kind, group, description, icon, color, archivedInt, id)
	if err != nil {
		if isConstraint(err) {
			conflict(w, "a category with that name and kind already exists")
			return
		}
		a.serverError(w, r, err)
		return
	}
	category, err := a.db.CategoryByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "category.update", Entity: "categories", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"category": category})
}

func (a *App) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid category id", "id")
		return
	}
	var count int
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT (SELECT COUNT(*) FROM transactions WHERE category_id = ?)
		      + (SELECT COUNT(*) FROM budgets WHERE category_id = ?)
		      + (SELECT COUNT(*) FROM bills WHERE category_id = ?)
		      + (SELECT COUNT(*) FROM draft_rows WHERE category_id = ?)`,
		id, id, id, id).Scan(&count); err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	if count > 0 {
		res, err := a.db.ExecContext(r.Context(), `UPDATE categories SET archived = 1 WHERE id = ?`, id)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			notFound(w, "category not found")
			return
		}
		_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "category.archive", Entity: "categories", EntityID: id})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "archived": true})
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		notFound(w, "category not found")
		return
	}
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "category.delete", Entity: "categories", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "archived": false})
}
