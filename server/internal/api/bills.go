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

type billInput struct {
	Name       *string `json:"name"`
	Amount     *int64  `json:"amount"`
	CategoryID *int64  `json:"category_id"`
	AccountID  *int64  `json:"account_id"`
	DueDay     *int    `json:"due_day"`
	Recurrence *string `json:"recurrence"`
	Active     *bool   `json:"active"`
	Notes      *string `json:"notes"`
}

func (a *App) handleListBills(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	month := ""
	if values, ok := q["month"]; ok {
		month = strings.TrimSpace(values[0])
		if month == "" {
			month = a.currentMonth()
		}
		v, valid := parseMonthStrict(month)
		if !valid {
			validationError(w, "month must be YYYY-MM", "month")
			return
		}
		month = v
	}
	var accountID *int64
	if raw := strings.TrimSpace(q.Get("account_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			validationError(w, "account_id must be a positive integer", "account_id")
			return
		}
		accountID = &id
	}
	bills, err := a.db.ListBills(r.Context(), month, accountID, a.now())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, bills)
}

func (a *App) handleCreateBill(w http.ResponseWriter, r *http.Request) {
	var in billInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		validationError(w, "name is required", "name")
		return
	}
	name, ok := trimString(*in.Name, 100)
	if !ok || name == "" {
		validationError(w, "name must be between 1 and 100 characters", "name")
		return
	}
	amount := int64(0)
	if in.Amount != nil {
		amount = *in.Amount
	}
	if !validAmount(amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	var categoryID *int64
	if in.CategoryID != nil && *in.CategoryID > 0 {
		id := *in.CategoryID
		if _, err := a.db.CategoryByID(r.Context(), id); err != nil {
			if isNoRows(err) {
				validationError(w, "category_id does not exist", "category_id")
				return
			}
			a.serverError(w, r, err)
			return
		}
		categoryID = &id
	}
	var accountID *int64
	if in.AccountID != nil && *in.AccountID > 0 {
		id := *in.AccountID
		if _, err := a.db.AccountByID(r.Context(), id); err != nil {
			if isNoRows(err) {
				validationError(w, "account_id does not exist", "account_id")
				return
			}
			a.serverError(w, r, err)
			return
		}
		accountID = &id
	}
	dueDay := 1
	if in.DueDay != nil {
		dueDay = *in.DueDay
	}
	if dueDay < 1 || dueDay > 31 {
		validationError(w, "due_day must be between 1 and 31", "due_day")
		return
	}
	recurrence := "monthly"
	if in.Recurrence != nil {
		recurrence = strings.ToLower(strings.TrimSpace(*in.Recurrence))
	}
	if !validRecurrence(recurrence) {
		validationError(w, "recurrence must be monthly, weekly, yearly, or once", "recurrence")
		return
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	notes := ""
	if in.Notes != nil {
		notes, ok = trimString(*in.Notes, 500)
		if !ok {
			validationError(w, "notes is too long", "notes")
			return
		}
	}
	activeInt := 0
	if active {
		activeInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO bills (name, amount, category_id, account_id, due_day, recurrence, active, notes, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, amount, categoryID, accountID, dueDay, recurrence, activeInt, notes, now)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, _ := res.LastInsertId()
	bill, err := a.db.BillByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "bill.create", Entity: "bills", EntityID: id})
	writeJSON(w, http.StatusCreated, map[string]any{"bill": bill})
}

func (a *App) handleUpdateBill(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid bill id", "id")
		return
	}
	current, err := a.db.BillByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "bill not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	var in billInput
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
	amount := current.Amount
	if in.Amount != nil {
		amount = *in.Amount
	}
	if !validAmount(amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	categoryID := current.CategoryID
	if in.CategoryID != nil {
		if *in.CategoryID == 0 {
			categoryID = nil
		} else {
			v := *in.CategoryID
			if _, err := a.db.CategoryByID(r.Context(), v); err != nil {
				if isNoRows(err) {
					validationError(w, "category_id does not exist", "category_id")
					return
				}
				a.serverError(w, r, err)
				return
			}
			categoryID = &v
		}
	}
	accountID := current.AccountID
	if in.AccountID != nil {
		if *in.AccountID == 0 {
			accountID = nil
		} else {
			v := *in.AccountID
			if _, err := a.db.AccountByID(r.Context(), v); err != nil {
				if isNoRows(err) {
					validationError(w, "account_id does not exist", "account_id")
					return
				}
				a.serverError(w, r, err)
				return
			}
			accountID = &v
		}
	}
	dueDay := current.DueDay
	if in.DueDay != nil {
		dueDay = *in.DueDay
	}
	if dueDay < 1 || dueDay > 31 {
		validationError(w, "due_day must be between 1 and 31", "due_day")
		return
	}
	recurrence := current.Recurrence
	if in.Recurrence != nil {
		recurrence = strings.ToLower(strings.TrimSpace(*in.Recurrence))
	}
	if !validRecurrence(recurrence) {
		validationError(w, "recurrence must be monthly, weekly, yearly, or once", "recurrence")
		return
	}
	active := current.Active
	if in.Active != nil {
		active = *in.Active
	}
	notes := current.Notes
	if in.Notes != nil {
		notes, ok = trimString(*in.Notes, 500)
		if !ok {
			validationError(w, "notes is too long", "notes")
			return
		}
	}
	activeInt := 0
	if active {
		activeInt = 1
	}
	_, err = a.db.ExecContext(r.Context(),
		`UPDATE bills SET name = ?, amount = ?, category_id = ?, account_id = ?, due_day = ?,
		 recurrence = ?, active = ?, notes = ? WHERE id = ?`,
		name, amount, categoryID, accountID, dueDay, recurrence, activeInt, notes, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	bill, err := a.db.BillByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "bill.update", Entity: "bills", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"bill": bill})
}

func (a *App) handleDeleteBill(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid bill id", "id")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM bills WHERE id = ?`, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		notFound(w, "bill not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "bill.delete", Entity: "bills", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handlePayBill(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid bill id", "id")
		return
	}
	var req struct {
		Month     string `json:"month"`
		Date      string `json:"date"`
		AccountID int64  `json:"account_id"`
		Amount    int64  `json:"amount"`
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
	bill, err := a.db.BillByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "bill not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	amount := bill.Amount
	if req.Amount > 0 {
		amount = req.Amount
	}
	if !validAmount(amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	accountID := int64(0)
	if req.AccountID > 0 {
		if _, err := a.db.AccountByID(r.Context(), req.AccountID); err != nil {
			if isNoRows(err) {
				validationError(w, "account_id does not exist", "account_id")
				return
			}
			a.serverError(w, r, err)
			return
		}
		accountID = req.AccountID
	} else if bill.AccountID != nil {
		accountID = *bill.AccountID
	} else {
		accountID, err = a.defaultAccountID(r.Context())
		if err != nil {
			validationError(w, "account_id is required", "account_id")
			return
		}
	}
	date := strings.TrimSpace(req.Date)
	if date == "" {
		date = dateForMonthDay(month, bill.DueDay)
	} else {
		date, ok = parseDateStrict(date)
		if !ok {
			validationError(w, "date must be YYYY-MM-DD", "date")
			return
		}
		if len(date) < 7 || date[:7] != month {
			validationError(w, "date must fall inside month", "date")
			return
		}
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()

	var existingID, existingTx sql.NullInt64
	var existingPaid string
	var existingAmount int64
	err = tx.QueryRowContext(r.Context(),
		`SELECT id, amount, paid_at, transaction_id FROM bill_payments WHERE bill_id = ? AND month = ?`, id, month).
		Scan(&existingID, &existingAmount, &existingPaid, &existingTx)
	if err == nil {
		transaction := store.Transaction{}
		if existingTx.Valid {
			transaction, err = a.db.TransactionByID(r.Context(), existingTx.Int64)
			if err != nil && !isNoRows(err) {
				a.serverError(w, r, err)
				return
			}
		}
		paidAt := existingPaid
		bill.Status = "paid"
		bill.PaidAt = &paidAt
		if existingTx.Valid {
			v := existingTx.Int64
			bill.TransactionID = &v
		}
		_ = tx.Commit()
		writeJSON(w, http.StatusOK, map[string]any{"transaction": transaction, "bill": bill})
		return
	}
	if err != sql.ErrNoRows {
		a.serverError(w, r, err)
		return
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(r.Context(),
		`INSERT INTO transactions (type, date, amount, account_id, category_id, note, merchant, source, created_at, updated_at)
		 VALUES ('bill', ?, ?, ?, ?, ?, '', 'bill', ?, ?)`,
		date, amount, accountID, bill.CategoryID, bill.Name+" "+month, now, now)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	txID, _ := res.LastInsertId()
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO bill_payments (bill_id, month, amount, paid_at, transaction_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, month, amount, date, txID, now); err != nil {
		a.serverError(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	transaction, err := a.db.TransactionByID(r.Context(), txID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	bill.Status = "paid"
	bill.PaidAt = &date
	bill.TransactionID = &txID
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "bill.pay", Entity: "bills", EntityID: id, Detail: month})
	writeJSON(w, http.StatusCreated, map[string]any{"transaction": transaction, "bill": bill})
}

func (a *App) handleUnpayBill(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid bill id", "id")
		return
	}
	var req struct {
		Month string `json:"month"`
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
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	var transactionID sql.NullInt64
	err = tx.QueryRowContext(r.Context(),
		`SELECT transaction_id FROM bill_payments WHERE bill_id = ? AND month = ?`, id, month).Scan(&transactionID)
	if err == sql.ErrNoRows {
		_ = tx.Commit()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM bill_payments WHERE bill_id = ? AND month = ?`, id, month); err != nil {
		a.serverError(w, r, err)
		return
	}
	if transactionID.Valid {
		if _, err := tx.ExecContext(r.Context(),
			`DELETE FROM transactions WHERE id = ? AND (batch_id IS NULL OR batch_id = '')`, transactionID.Int64); err != nil {
			a.serverError(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "bill.unpay", Entity: "bills", EntityID: id, Detail: month})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) defaultAccountID(ctx context.Context) (int64, error) {
	var id int64
	err := a.db.QueryRowContext(ctx,
		`SELECT id FROM accounts WHERE archived = 0 AND type IN ('bank','ewallet','cash') ORDER BY sort_order, id LIMIT 1`).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = a.db.QueryRowContext(ctx, `SELECT id FROM accounts WHERE archived = 0 ORDER BY sort_order, id LIMIT 1`).Scan(&id)
	return id, err
}

func dateForMonthDay(month string, day int) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return time.Now().Format("2006-01-02")
	}
	last := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day < 1 {
		day = 1
	}
	if day > last {
		day = last
	}
	return time.Date(t.Year(), t.Month(), day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}
