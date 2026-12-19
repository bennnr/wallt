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

type transactionInput struct {
	Type         *string `json:"type"`
	Date         *string `json:"date"`
	Amount       *int64  `json:"amount"`
	AccountID    *int64  `json:"account_id"`
	ToAccountID  *int64  `json:"to_account_id"`
	CategoryID   *int64  `json:"category_id"`
	Note         *string `json:"note"`
	Merchant     *string `json:"merchant"`
	AttachmentID *int64  `json:"attachment_id"`
}

type txValues struct {
	Type         string
	Date         string
	Amount       int64
	AccountID    int64
	ToAccountID  *int64
	CategoryID   *int64
	Note         string
	Merchant     string
	AttachmentID *int64
}

func (a *App) buildTxValues(ctx context.Context, current *store.Transaction, in transactionInput) (txValues, string, string) {
	var v txValues
	if current != nil {
		v.Type = current.Type
		v.Date = current.Date
		v.Amount = current.Amount
		v.AccountID = current.AccountID
		v.ToAccountID = current.ToAccountID
		v.CategoryID = current.CategoryID
		v.Note = current.Note
		v.Merchant = current.Merchant
		v.AttachmentID = current.AttachmentID
	}
	if in.Type != nil {
		v.Type = strings.ToLower(strings.TrimSpace(*in.Type))
	}
	if !validTransactionType(v.Type) {
		return v, "type", "type must be expense, income, transfer, saving, or bill"
	}
	if in.Date != nil {
		v.Date = strings.TrimSpace(*in.Date)
	}
	date, ok := parseDateStrict(v.Date)
	if !ok {
		return v, "date", "date must be YYYY-MM-DD"
	}
	v.Date = date
	if in.Amount != nil {
		v.Amount = *in.Amount
	}
	if !validAmount(v.Amount) {
		return v, "amount", "amount must be > 0"
	}
	if in.AccountID != nil {
		v.AccountID = *in.AccountID
	}
	if v.AccountID <= 0 {
		return v, "account_id", "account_id is required"
	}
	if in.ToAccountID != nil {
		if *in.ToAccountID == 0 {
			v.ToAccountID = nil
		} else {
			id := *in.ToAccountID
			v.ToAccountID = &id
		}
	}
	if in.CategoryID != nil {
		if *in.CategoryID == 0 {
			v.CategoryID = nil
		} else {
			id := *in.CategoryID
			v.CategoryID = &id
		}
	}
	if in.Note != nil {
		note, ok := trimString(*in.Note, 2000)
		if !ok {
			return v, "note", "note is too long"
		}
		v.Note = note
	}
	if in.Merchant != nil {
		merchant, ok := trimString(*in.Merchant, 200)
		if !ok {
			return v, "merchant", "merchant is too long"
		}
		v.Merchant = merchant
	}
	if in.AttachmentID != nil {
		if *in.AttachmentID == 0 {
			v.AttachmentID = nil
		} else {
			id := *in.AttachmentID
			v.AttachmentID = &id
		}
	}

	switch v.Type {
	case "transfer":
		if v.ToAccountID == nil || *v.ToAccountID <= 0 {
			return v, "to_account_id", "to_account_id is required for a transfer"
		}
		if *v.ToAccountID == v.AccountID {
			return v, "to_account_id", "source and destination accounts must differ"
		}
		v.CategoryID = nil
	case "saving":
		if v.ToAccountID == nil || *v.ToAccountID <= 0 {
			var savingsID int64
			err := a.db.QueryRowContext(ctx,
				`SELECT id FROM accounts WHERE type = 'savings' AND archived = 0 ORDER BY sort_order, id LIMIT 1`).Scan(&savingsID)
			if err != nil {
				return v, "to_account_id", "to_account_id is required for a saving"
			}
			v.ToAccountID = &savingsID
		}
		if *v.ToAccountID == v.AccountID {
			return v, "to_account_id", "source and destination accounts must differ"
		}
	default:
		v.ToAccountID = nil
		if v.Type == "expense" && v.CategoryID == nil {
			return v, "category_id", "category_id is required"
		}
	}

	account, err := a.db.AccountByID(ctx, v.AccountID)
	if err != nil {
		if isNoRows(err) {
			return v, "account_id", "account_id does not exist"
		}
		return v, "", "unable to validate account"
	}
	if v.Type == "income" {
		categoryID, err := a.db.EnsureIncomeCategory(ctx, account.Name)
		if err != nil {
			return v, "", "unable to resolve income category"
		}
		v.CategoryID = &categoryID
	}
	if v.ToAccountID != nil {
		if _, err := a.db.AccountByID(ctx, *v.ToAccountID); err != nil {
			if isNoRows(err) {
				return v, "to_account_id", "to_account_id does not exist"
			}
			return v, "", "unable to validate account"
		}
	}
	if v.CategoryID != nil {
		if _, err := a.db.CategoryByID(ctx, *v.CategoryID); err != nil {
			if isNoRows(err) {
				return v, "category_id", "category_id does not exist"
			}
			return v, "", "unable to validate category"
		}
	}
	if v.AttachmentID != nil {
		if _, err := a.db.AttachmentByID(ctx, *v.AttachmentID); err != nil {
			if isNoRows(err) {
				return v, "attachment_id", "attachment_id does not exist"
			}
			return v, "", "unable to validate attachment"
		}
	}
	return v, "", ""
}

func (a *App) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := store.TransactionFilter{}
	if from := strings.TrimSpace(q.Get("from")); from != "" {
		v, ok := parseDateStrict(from)
		if !ok {
			validationError(w, "from must be YYYY-MM-DD", "from")
			return
		}
		filter.From = v
	}
	if to := strings.TrimSpace(q.Get("to")); to != "" {
		v, ok := parseDateStrict(to)
		if !ok {
			validationError(w, "to must be YYYY-MM-DD", "to")
			return
		}
		filter.To = v
	}
	if filter.From != "" && filter.To != "" && filter.From > filter.To {
		validationError(w, "from must not be after to", "from")
		return
	}
	if typ := strings.ToLower(strings.TrimSpace(q.Get("type"))); typ != "" {
		if !validTransactionType(typ) {
			validationError(w, "invalid type filter", "type")
			return
		}
		filter.Type = typ
	}
	if raw := strings.TrimSpace(q.Get("category_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			validationError(w, "category_id must be a positive integer", "category_id")
			return
		}
		filter.CategoryID = &id
	}
	if raw := strings.TrimSpace(q.Get("account_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			validationError(w, "account_id must be a positive integer", "account_id")
			return
		}
		filter.AccountID = &id
	}
	if search := strings.TrimSpace(q.Get("q")); search != "" {
		if len(search) > 100 {
			validationError(w, "q is too long", "q")
			return
		}
		filter.Query = search
	}
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			validationError(w, "limit must be between 1 and 200", "limit")
			return
		}
		limit = n
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			validationError(w, "offset must be >= 0", "offset")
			return
		}
		offset = n
	}
	filter.Limit = limit
	filter.Offset = offset
	items, total, err := a.db.ListTransactions(r.Context(), filter)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}

func (a *App) handleCreateTransaction(w http.ResponseWriter, r *http.Request) {
	var in transactionInput
	if err := a.decodeJSON(w, r, &in, 128<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	v, field, msg := a.buildTxValues(r.Context(), nil, in)
	if field != "" {
		if msg == "unable to validate account" || msg == "unable to validate category" || msg == "unable to validate attachment" {
			a.serverError(w, r, sql.ErrNoRows)
			return
		}
		validationError(w, msg, field)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO transactions (type, date, amount, account_id, to_account_id, category_id, note, merchant, attachment_id, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'manual', ?, ?)`,
		v.Type, v.Date, v.Amount, v.AccountID, v.ToAccountID, v.CategoryID, v.Note, v.Merchant, v.AttachmentID, now, now)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, _ := res.LastInsertId()
	transaction, err := a.db.TransactionByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "transaction.create", Entity: "transactions", EntityID: id})
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": transaction})
}

func (a *App) handleGetTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid transaction id", "id")
		return
	}
	transaction, err := a.db.TransactionByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "transaction not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transaction": transaction})
}

func (a *App) handleUpdateTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid transaction id", "id")
		return
	}
	current, err := a.db.TransactionByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "transaction not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	var in transactionInput
	if err := a.decodeJSON(w, r, &in, 128<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	v, field, msg := a.buildTxValues(r.Context(), &current, in)
	if field != "" {
		if msg == "unable to validate account" || msg == "unable to validate category" || msg == "unable to validate attachment" {
			a.serverError(w, r, sql.ErrNoRows)
			return
		}
		validationError(w, msg, field)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = a.db.ExecContext(r.Context(),
		`UPDATE transactions SET type = ?, date = ?, amount = ?, account_id = ?, to_account_id = ?,
		 category_id = ?, note = ?, merchant = ?, attachment_id = ?, updated_at = ? WHERE id = ?`,
		v.Type, v.Date, v.Amount, v.AccountID, v.ToAccountID, v.CategoryID, v.Note, v.Merchant, v.AttachmentID, now, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	transaction, err := a.db.TransactionByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "transaction.update", Entity: "transactions", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"transaction": transaction})
}

func (a *App) handleDeleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid transaction id", "id")
		return
	}
	n, err := a.deleteTransactionRows(r.Context(), []int64{id})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n == 0 {
		notFound(w, "transaction not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "transaction.delete", Entity: "transactions", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": n})
}

func (a *App) handleBulkDeleteTransactions(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("ids"))
	if raw == "" {
		validationError(w, "ids query parameter is required", "ids")
		return
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 500 {
		validationError(w, "at most 500 ids may be deleted at once", "ids")
		return
	}
	ids := make([]int64, 0, len(parts))
	seen := map[int64]bool{}
	for _, p := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil || id <= 0 {
			validationError(w, "ids must be a comma-separated list of positive integers", "ids")
			return
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		validationError(w, "ids is required", "ids")
		return
	}
	n, err := a.deleteTransactionRows(r.Context(), ids)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "transaction.bulk_delete", Entity: "transactions", Detail: strconv.Itoa(n)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": n})
}

func (a *App) deleteTransactionRows(ctx context.Context, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id)
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM bill_payments WHERE transaction_id IN (`+placeholders+`)`, args...); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(n), nil
}
