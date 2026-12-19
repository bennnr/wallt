package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"wallt/server/internal/store"
)

type accountInput struct {
	Name           *string `json:"name"`
	Type           *string `json:"type"`
	Institution    *string `json:"institution"`
	Color          *string `json:"color"`
	InitialBalance *int64  `json:"initial_balance"`
	GoalAmount     *int64  `json:"goal_amount"`
	SortOrder      *int    `json:"sort_order"`
	Archived       *bool   `json:"archived"`
}

func (a *App) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	var (
		accounts []store.Account
		err      error
	)
	if month != "" {
		month, ok := parseMonthStrict(month)
		if !ok {
			validationError(w, "month must be YYYY-MM", "month")
			return
		}
		accounts, err = a.db.ListAccountsFlow(r.Context(), month)
	} else {
		accounts, err = a.db.ListAccounts(r.Context())
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

func (a *App) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var in accountInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		validationError(w, "name is required", "name")
		return
	}
	if in.Type == nil {
		validationError(w, "type is required", "type")
		return
	}
	name, ok := trimString(*in.Name, 100)
	if !ok || name == "" {
		validationError(w, "name must be between 1 and 100 characters", "name")
		return
	}
	typ := strings.ToLower(strings.TrimSpace(*in.Type))
	if !validAccountType(typ) {
		validationError(w, "type must be bank, ewallet, cash, savings, or credit", "type")
		return
	}
	institution := ""
	if in.Institution != nil {
		institution, ok = trimString(*in.Institution, 100)
		if !ok {
			validationError(w, "institution is too long", "institution")
			return
		}
	}
	color := ""
	if in.Color != nil {
		color = strings.TrimSpace(*in.Color)
		if !validColor(color) {
			validationError(w, "color must be a hex color like #7dd3fc", "color")
			return
		}
	}
	initial := int64(0)
	if in.InitialBalance != nil {
		initial = *in.InitialBalance
		if initial < -maxBalance || initial > maxBalance {
			validationError(w, "initial_balance is out of range", "initial_balance")
			return
		}
	}
	goal := int64(0)
	if in.GoalAmount != nil {
		goal = *in.GoalAmount
		if goal < 0 || goal > maxBalance {
			validationError(w, "goal_amount is out of range", "goal_amount")
			return
		}
	}
	sortOrder := 0
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
		if sortOrder < -1_000_000 || sortOrder > 1_000_000 {
			validationError(w, "sort_order is out of range", "sort_order")
			return
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO accounts (name, type, institution, color, initial_balance, goal_amount, archived, sort_order, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		name, typ, institution, color, initial, goal, sortOrder, now)
	if err != nil {
		if isConstraint(err) {
			conflict(w, "an account with that name already exists")
			return
		}
		a.serverError(w, r, err)
		return
	}
	id, _ := res.LastInsertId()
	account, err := a.db.AccountByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "account.create", Entity: "accounts", EntityID: id})
	writeJSON(w, http.StatusCreated, map[string]any{"account": account})
}

func (a *App) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid account id", "id")
		return
	}
	current, err := a.db.AccountByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "account not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	var in accountInput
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
	typ := current.Type
	if in.Type != nil {
		typ = strings.ToLower(strings.TrimSpace(*in.Type))
		if !validAccountType(typ) {
			validationError(w, "type must be bank, ewallet, cash, savings, or credit", "type")
			return
		}
	}
	institution := current.Institution
	if in.Institution != nil {
		institution, ok = trimString(*in.Institution, 100)
		if !ok {
			validationError(w, "institution is too long", "institution")
			return
		}
	}
	color := current.Color
	if in.Color != nil {
		color = strings.TrimSpace(*in.Color)
		if !validColor(color) {
			validationError(w, "color must be a hex color like #7dd3fc", "color")
			return
		}
	}
	initial := current.InitialBalance
	if in.InitialBalance != nil {
		initial = *in.InitialBalance
		if initial < -maxBalance || initial > maxBalance {
			validationError(w, "initial_balance is out of range", "initial_balance")
			return
		}
	}
	goal := current.GoalAmount
	if in.GoalAmount != nil {
		goal = *in.GoalAmount
		if goal < 0 || goal > maxBalance {
			validationError(w, "goal_amount is out of range", "goal_amount")
			return
		}
	}
	sortOrder := current.SortOrder
	if in.SortOrder != nil {
		sortOrder = *in.SortOrder
		if sortOrder < -1_000_000 || sortOrder > 1_000_000 {
			validationError(w, "sort_order is out of range", "sort_order")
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
		`UPDATE accounts SET name = ?, type = ?, institution = ?, color = ?, initial_balance = ?,
		 goal_amount = ?, archived = ?, sort_order = ? WHERE id = ?`,
		name, typ, institution, color, initial, goal, archivedInt, sortOrder, id)
	if err != nil {
		if isConstraint(err) {
			conflict(w, "an account with that name already exists")
			return
		}
		a.serverError(w, r, err)
		return
	}
	account, err := a.db.AccountByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "account.update", Entity: "accounts", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"account": account})
}

func (a *App) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid account id", "id")
		return
	}
	var count int
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM transactions WHERE account_id = ? OR to_account_id = ?`, id, id).Scan(&count); err != nil {
		a.serverError(w, r, err)
		return
	}
	if count > 0 {
		writeError(w, http.StatusConflict, "conflict", "account has transactions; archive it instead", "")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		if isConstraint(err) {
			conflict(w, "account is still in use")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		notFound(w, "account not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "account.delete", Entity: "accounts", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleAccountTransfer(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid account id", "id")
		return
	}
	var req struct {
		ToAccountID int64  `json:"to_account_id"`
		Amount      int64  `json:"amount"`
		Date        string `json:"date"`
		Note        string `json:"note"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if req.ToAccountID <= 0 {
		validationError(w, "to_account_id is required", "to_account_id")
		return
	}
	if req.ToAccountID == id {
		validationError(w, "source and destination accounts must differ", "to_account_id")
		return
	}
	if !validAmount(req.Amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	date, ok := parseDateStrict(req.Date)
	if !ok {
		validationError(w, "date must be YYYY-MM-DD", "date")
		return
	}
	note, ok := trimString(req.Note, 2000)
	if !ok {
		validationError(w, "note is too long", "note")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), id); err != nil {
		if isNoRows(err) {
			notFound(w, "account not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if _, err := a.db.AccountByID(r.Context(), req.ToAccountID); err != nil {
		if isNoRows(err) {
			validationError(w, "to_account_id does not exist", "to_account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO transactions (type, date, amount, account_id, to_account_id, note, merchant, source, created_at, updated_at)
		 VALUES ('transfer', ?, ?, ?, ?, ?, '', 'manual', ?, ?)`,
		date, req.Amount, id, req.ToAccountID, note, now, now)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	txID, _ := res.LastInsertId()
	transaction, err := a.db.TransactionByID(r.Context(), txID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "account.transfer", Entity: "transactions", EntityID: txID})
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": transaction})
}

func isConstraint(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "constraint failed") ||
		errors.Is(err, ErrConstraint)
}

var ErrConstraint = errors.New("constraint")
