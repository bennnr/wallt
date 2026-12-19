package api

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"wallt/server/internal/store"
)

const budgetAccountMetaKey = "budget_income_account_id"

func (a *App) budgetAccountID(ctx context.Context) int64 {
	if raw, err := a.db.Meta(ctx, budgetAccountMetaKey); err == nil {
		if id, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); parseErr == nil && id > 0 {
			if _, accountErr := a.db.AccountByID(ctx, id); accountErr == nil {
				return id
			}
		}
	}
	var id int64
	if err := a.db.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE lower(name) = 'utama' AND archived = 0 ORDER BY sort_order, id LIMIT 1`).Scan(&id); err == nil {
		return id
	}
	if err := a.db.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE archived = 0 ORDER BY sort_order, id LIMIT 1`).Scan(&id); err == nil {
		return id
	}
	return 0
}

func (a *App) budgetBasis(ctx context.Context, month string, override int64) (int64, int64) {
	accountID := override
	if accountID <= 0 {
		accountID = a.budgetAccountID(ctx)
	}
	var income int64
	if accountID > 0 {
		_ = a.db.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(amount), 0) FROM transactions
			 WHERE type = 'income' AND account_id = ? AND substr(date, 1, 7) = ?`,
			accountID, month).Scan(&income)
	}
	return accountID, income
}

func (a *App) handleGetBudgetBase(w http.ResponseWriter, r *http.Request) {
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = a.currentMonth()
	}
	month, ok := parseMonthStrict(month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
	}
	accountID, income := a.budgetBasis(r.Context(), month, 0)
	var accountName string
	if accountID > 0 {
		if account, err := a.db.AccountByID(r.Context(), accountID); err == nil {
			accountName = account.Name
		}
	}
	var totalIncome int64
	_ = a.db.QueryRowContext(r.Context(),
		`SELECT COALESCE(SUM(amount), 0) FROM transactions
		 WHERE type = 'income' AND substr(date, 1, 7) = ?`, month).Scan(&totalIncome)
	writeJSON(w, http.StatusOK, map[string]any{
		"month":        month,
		"account_id":   accountID,
		"account_name": accountName,
		"income":       income,
		"total_income": totalIncome,
	})
}

func (a *App) handleSetBudgetBase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int64 `json:"account_id"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if req.AccountID <= 0 {
		validationError(w, "account_id is required", "account_id")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), req.AccountID); err != nil {
		if isNoRows(err) {
			validationError(w, "account_id does not exist", "account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if err := a.db.SetMeta(r.Context(), budgetAccountMetaKey, strconv.FormatInt(req.AccountID, 10)); err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "budget.base", Entity: "settings", EntityID: req.AccountID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "account_id": req.AccountID})
}

func (a *App) handleListBudgets(w http.ResponseWriter, r *http.Request) {
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = a.currentMonth()
	}
	month, ok := parseMonthStrict(month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
	}
	var override int64
	if raw := strings.TrimSpace(r.URL.Query().Get("account_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			validationError(w, "account_id must be a positive integer", "account_id")
			return
		}
		override = id
	}
	_, basis := a.budgetBasis(r.Context(), month, override)
	budgets, err := a.db.ListBudgets(r.Context(), month, basis)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, budgets)
}

func (a *App) handleUpsertBudget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Month      string `json:"month"`
		CategoryID int64  `json:"category_id"`
		Amount     int64  `json:"amount"`
		PercentBP  int64  `json:"percent_bp"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	month, ok := parseMonthStrict(req.Month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
	}
	if req.CategoryID <= 0 {
		validationError(w, "category_id is required", "category_id")
		return
	}
	if req.Amount < 0 || req.Amount > maxBalance {
		validationError(w, "amount must be >= 0", "amount")
		return
	}
	if req.PercentBP < 0 || req.PercentBP > 10000 {
		validationError(w, "percent_bp must be between 0 and 10000", "percent_bp")
		return
	}
	if req.Amount == 0 && req.PercentBP == 0 {
		validationError(w, "amount or percent_bp must be greater than zero", "amount")
		return
	}
	if _, err := a.db.CategoryByID(r.Context(), req.CategoryID); err != nil {
		if isNoRows(err) {
			validationError(w, "category_id does not exist", "category_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	budget, err := a.upsertBudget(r.Context(), month, req.CategoryID, req.Amount, req.PercentBP)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "budget.upsert", Entity: "budgets", EntityID: budget.ID})
	writeJSON(w, http.StatusOK, map[string]any{"budget": budget})
}

func (a *App) handleBulkUpsertBudgets(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Month string `json:"month"`
		Items []struct {
			CategoryID int64 `json:"category_id"`
			Amount     int64 `json:"amount"`
			PercentBP  int64 `json:"percent_bp"`
		} `json:"items"`
	}
	if err := a.decodeJSON(w, r, &req, 1<<20); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	month, ok := parseMonthStrict(req.Month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
	}
	if len(req.Items) > 500 {
		validationError(w, "at most 500 budget items may be written at once", "items")
		return
	}
	seen := map[int64]bool{}
	for _, item := range req.Items {
		if item.CategoryID <= 0 {
			validationError(w, "category_id is required", "items")
			return
		}
		if item.Amount < 0 || item.Amount > maxBalance {
			validationError(w, "amount must be >= 0", "items")
			return
		}
		if item.PercentBP < 0 || item.PercentBP > 10000 {
			validationError(w, "percent_bp must be between 0 and 10000", "items")
			return
		}
		if item.Amount == 0 && item.PercentBP == 0 {
			validationError(w, "amount or percent_bp must be greater than zero", "items")
			return
		}
		if seen[item.CategoryID] {
			validationError(w, "duplicate category_id in items", "items")
			return
		}
		seen[item.CategoryID] = true
		if _, err := a.db.CategoryByID(r.Context(), item.CategoryID); err != nil {
			if isNoRows(err) {
				validationError(w, "category_id does not exist", "items")
				return
			}
			a.serverError(w, r, err)
			return
		}
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, item := range req.Items {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO budgets (month, category_id, amount, percent_bp, created_at) VALUES (?, ?, ?, ?, ?)
			 ON CONFLICT(month, category_id) DO UPDATE SET amount = excluded.amount, percent_bp = excluded.percent_bp`,
			month, item.CategoryID, item.Amount, item.PercentBP, now); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	_, basis := a.budgetBasis(r.Context(), month, 0)
	budgets, err := a.db.ListBudgets(r.Context(), month, basis)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "budget.bulk_upsert", Entity: "budgets", Detail: month})
	writeJSON(w, http.StatusOK, map[string]any{"budgets": budgets})
}

func (a *App) handleDeleteBudget(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid budget id", "id")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM budgets WHERE id = ?`, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		notFound(w, "budget not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "budget.delete", Entity: "budgets", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": n})
}

func (a *App) upsertBudget(ctx context.Context, month string, categoryID, amount, percentBP int64) (store.Budget, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.ExecContext(ctx,
		`INSERT INTO budgets (month, category_id, amount, percent_bp, created_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(month, category_id) DO UPDATE SET amount = excluded.amount, percent_bp = excluded.percent_bp`,
		month, categoryID, amount, percentBP, now); err != nil {
		return store.Budget{}, err
	}
	_, basis := a.budgetBasis(ctx, month, 0)
	var b store.Budget
	err := a.db.QueryRowContext(ctx,
		`SELECT b.id, b.month, b.category_id, b.amount, b.percent_bp,
		 COALESCE((SELECT SUM(t.amount) FROM transactions t
		   WHERE t.category_id = b.category_id AND t.type IN ('expense','bill') AND substr(t.date,1,7) = b.month), 0)
		 FROM budgets b WHERE b.month = ? AND b.category_id = ?`, month, categoryID).
		Scan(&b.ID, &b.Month, &b.CategoryID, &b.Amount, &b.PercentBP, &b.Spent)
	if err == sql.ErrNoRows {
		return store.Budget{}, err
	}
	if b.PercentBP > 0 {
		b.Amount = (basis*b.PercentBP + 5000) / 10000
	}
	return b, err
}
