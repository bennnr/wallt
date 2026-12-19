package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const accountFlowSelect = `SELECT a.id, a.name, a.type, a.institution, a.color, a.initial_balance,
	a.initial_balance
	+ COALESCE((SELECT SUM(CASE
		WHEN t.type = 'income' THEN t.amount
		WHEN t.type IN ('expense', 'bill', 'transfer', 'saving') THEN -t.amount
		ELSE 0 END) FROM transactions t WHERE t.account_id = a.id), 0)
	+ COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.to_account_id = a.id AND t.type IN ('transfer', 'saving')), 0) AS balance,
	a.goal_amount, a.archived, a.sort_order,
	COALESCE((SELECT SUM(t.amount) FROM transactions t
		WHERE t.account_id = a.id AND t.type = 'income' AND substr(t.date, 1, 7) = ?), 0) AS month_income,
	COALESCE((SELECT SUM(t.amount) FROM transactions t
		WHERE t.account_id = a.id AND t.type IN ('expense', 'bill') AND substr(t.date, 1, 7) = ?), 0) AS month_expense
	FROM accounts a`

func (d *DB) ListAccountsFlow(ctx context.Context, month string) ([]Account, error) {
	rows, err := d.QueryContext(ctx, accountFlowSelect+` ORDER BY a.archived, a.sort_order, a.id`, month, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		var a Account
		var archived int
		if err := rows.Scan(&a.ID, &a.Name, &a.Type, &a.Institution, &a.Color, &a.InitialBalance,
			&a.Balance, &a.GoalAmount, &archived, &a.SortOrder, &a.MonthIncome, &a.MonthExpense); err != nil {
			return nil, err
		}
		a.Archived = archived == 1
		a.MonthNet = a.MonthIncome - a.MonthExpense
		out = append(out, a)
	}
	return out, rows.Err()
}

const accountSelect = `SELECT a.id, a.name, a.type, a.institution, a.color, a.initial_balance,
	a.initial_balance
	+ COALESCE((SELECT SUM(CASE
		WHEN t.type = 'income' THEN t.amount
		WHEN t.type IN ('expense', 'bill', 'transfer', 'saving') THEN -t.amount
		ELSE 0 END) FROM transactions t WHERE t.account_id = a.id), 0)
	+ COALESCE((SELECT SUM(t.amount) FROM transactions t WHERE t.to_account_id = a.id AND t.type IN ('transfer', 'saving')), 0) AS balance,
	a.goal_amount, a.archived, a.sort_order
	FROM accounts a`

func scanAccount(scanner interface{ Scan(...any) error }) (Account, error) {
	var a Account
	var archived int
	err := scanner.Scan(&a.ID, &a.Name, &a.Type, &a.Institution, &a.Color, &a.InitialBalance,
		&a.Balance, &a.GoalAmount, &archived, &a.SortOrder)
	a.Archived = archived == 1
	return a, err
}

func (d *DB) ListAccounts(ctx context.Context) ([]Account, error) {
	rows, err := d.QueryContext(ctx, accountSelect+` ORDER BY a.archived, a.sort_order, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (d *DB) AccountByID(ctx context.Context, id int64) (Account, error) {
	return scanAccount(d.QueryRowContext(ctx, accountSelect+` WHERE a.id = ?`, id))
}

func accountMap(ctx context.Context, d *DB) (map[int64]Account, []Account, error) {
	accounts, err := d.ListAccounts(ctx)
	if err != nil {
		return nil, nil, err
	}
	m := make(map[int64]Account, len(accounts))
	for _, a := range accounts {
		m[a.ID] = a
	}
	return m, accounts, nil
}

func (d *DB) EnsureIncomeCategory(ctx context.Context, accountName string) (int64, error) {
	name := strings.TrimSpace(accountName)
	if name == "" {
		name = "Pemasukan"
	}
	var id int64
	err := d.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE kind = 'income' AND lower(name) = lower(?) AND archived = 0 ORDER BY id LIMIT 1`,
		name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := d.ExecContext(ctx,
		`INSERT INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
		 VALUES (?, 'income', 'Income', ?, 'wallet', '#6ee7b7', 0, ?)`,
		name, "Pemasukan akun "+name, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ListCategories(ctx context.Context, kind string, includeArchived bool) ([]Category, error) {
	q := `SELECT id, name, kind, group_name, description, icon, color, archived FROM categories WHERE 1=1`
	args := make([]any, 0, 2)
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	if !includeArchived {
		q += ` AND archived = 0`
	}
	q += ` ORDER BY kind, group_name, name, id`
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Category, 0)
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanCategory(scanner interface{ Scan(...any) error }) (Category, error) {
	var c Category
	var archived int
	err := scanner.Scan(&c.ID, &c.Name, &c.Kind, &c.Group, &c.Description, &c.Icon, &c.Color, &archived)
	c.Archived = archived == 1
	return c, err
}

func (d *DB) CategoryByID(ctx context.Context, id int64) (Category, error) {
	return scanCategory(d.QueryRowContext(ctx,
		`SELECT id, name, kind, group_name, description, icon, color, archived FROM categories WHERE id = ?`, id))
}

func categoryMap(ctx context.Context, d *DB) (map[int64]Category, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, name, kind, group_name, description, icon, color, archived FROM categories`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		out[c.ID] = c
	}
	return out, rows.Err()
}

func (d *DB) AttachmentByID(ctx context.Context, id int64) (Attachment, error) {
	var a Attachment
	err := d.QueryRowContext(ctx,
		`SELECT id, stored_name, original_name, mime, size, created_at FROM attachments WHERE id = ?`, id).
		Scan(&a.ID, &a.StoredName, &a.OriginalName, &a.MIME, &a.Size, &a.CreatedAt)
	return a, err
}

func (d *DB) AttachmentByName(ctx context.Context, name string) (Attachment, error) {
	var a Attachment
	err := d.QueryRowContext(ctx,
		`SELECT id, stored_name, original_name, mime, size, created_at FROM attachments WHERE stored_name = ?`, name).
		Scan(&a.ID, &a.StoredName, &a.OriginalName, &a.MIME, &a.Size, &a.CreatedAt)
	return a, err
}

func attachmentMap(ctx context.Context, d *DB) (map[int64]AttachmentView, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, stored_name, original_name, mime, size, created_at FROM attachments`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]AttachmentView{}
	for rows.Next() {
		var a Attachment
		if err := rows.Scan(&a.ID, &a.StoredName, &a.OriginalName, &a.MIME, &a.Size, &a.CreatedAt); err != nil {
			return nil, err
		}
		out[a.ID] = a.View()
	}
	return out, rows.Err()
}

type TransactionFilter struct {
	From       string
	To         string
	Type       string
	CategoryID *int64
	AccountID  *int64
	Query      string
	Limit      int
	Offset     int
}

func (d *DB) ListTransactions(ctx context.Context, f TransactionFilter) ([]Transaction, int64, error) {
	where := []string{"1=1"}
	args := make([]any, 0, 8)
	if f.From != "" {
		where = append(where, "t.date >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "t.date <= ?")
		args = append(args, f.To)
	}
	if f.Type != "" {
		where = append(where, "t.type = ?")
		args = append(args, f.Type)
	}
	if f.CategoryID != nil {
		where = append(where, "t.category_id = ?")
		args = append(args, *f.CategoryID)
	}
	if f.AccountID != nil {
		where = append(where, "(t.account_id = ? OR t.to_account_id = ?)")
		args = append(args, *f.AccountID, *f.AccountID)
	}
	if f.Query != "" {
		where = append(where, "(lower(COALESCE(t.note,'')) LIKE ? OR lower(COALESCE(t.merchant,'')) LIKE ? OR lower(COALESCE(c.name,'')) LIKE ?)")
		like := "%" + strings.ToLower(f.Query) + "%"
		args = append(args, like, like, like)
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	base := ` FROM transactions t LEFT JOIN categories c ON c.id = t.category_id WHERE ` + strings.Join(where, " AND ")
	var total int64
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*)`+base, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	q := `SELECT t.id, t.type, t.date, t.amount, t.account_id, t.to_account_id, t.category_id,
		t.note, t.merchant, t.attachment_id, t.source, t.external_id, t.batch_id, t.created_at, t.updated_at` +
		base + ` ORDER BY t.date DESC, t.id DESC LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	accounts, _, err := accountMap(ctx, d)
	if err != nil {
		return nil, 0, err
	}
	categories, err := categoryMap(ctx, d)
	if err != nil {
		return nil, 0, err
	}
	attachments, err := attachmentMap(ctx, d)
	if err != nil {
		return nil, 0, err
	}

	out := make([]Transaction, 0)
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, 0, err
		}
		hydrateTransaction(&t, accounts, categories, attachments)
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func (d *DB) AllTransactions(ctx context.Context) ([]Transaction, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT t.id, t.type, t.date, t.amount, t.account_id, t.to_account_id, t.category_id,
			t.note, t.merchant, t.attachment_id, t.source, t.external_id, t.batch_id, t.created_at, t.updated_at
		 FROM transactions t ORDER BY t.date, t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts, _, err := accountMap(ctx, d)
	if err != nil {
		return nil, err
	}
	categories, err := categoryMap(ctx, d)
	if err != nil {
		return nil, err
	}
	attachments, err := attachmentMap(ctx, d)
	if err != nil {
		return nil, err
	}
	out := make([]Transaction, 0)
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		hydrateTransaction(&t, accounts, categories, attachments)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (d *DB) AllDayNotes(ctx context.Context) ([]DayNote, error) {
	rows, err := d.QueryContext(ctx, `SELECT date, note FROM day_notes ORDER BY date`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DayNote, 0)
	for rows.Next() {
		var n DayNote
		if err := rows.Scan(&n.Date, &n.Note); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (d *DB) AllBudgets(ctx context.Context) ([]Budget, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT b.id, b.month, b.category_id, b.amount, b.percent_bp,
		 COALESCE((SELECT SUM(t.amount) FROM transactions t
		   WHERE t.category_id = b.category_id AND t.type IN ('expense','bill') AND substr(t.date,1,7) = b.month), 0)
		 FROM budgets b ORDER BY b.month, b.category_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Budget, 0)
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.ID, &b.Month, &b.CategoryID, &b.Amount, &b.PercentBP, &b.Spent); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (d *DB) TransactionByID(ctx context.Context, id int64) (Transaction, error) {
	row := d.QueryRowContext(ctx,
		`SELECT t.id, t.type, t.date, t.amount, t.account_id, t.to_account_id, t.category_id,
			t.note, t.merchant, t.attachment_id, t.source, t.external_id, t.batch_id, t.created_at, t.updated_at
		 FROM transactions t WHERE t.id = ?`, id)
	t, err := scanTransaction(row)
	if err != nil {
		return Transaction{}, err
	}
	accounts, _, err := accountMap(ctx, d)
	if err != nil {
		return Transaction{}, err
	}
	categories, err := categoryMap(ctx, d)
	if err != nil {
		return Transaction{}, err
	}
	attachments, err := attachmentMap(ctx, d)
	if err != nil {
		return Transaction{}, err
	}
	hydrateTransaction(&t, accounts, categories, attachments)
	return t, nil
}

func scanTransaction(scanner interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	var toAccount, category, attachment sql.NullInt64
	var external, batch sql.NullString
	err := scanner.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.AccountID, &toAccount, &category,
		&t.Note, &t.Merchant, &attachment, &t.Source, &external, &batch, &t.CreatedAt, &t.UpdatedAt)
	if toAccount.Valid {
		v := toAccount.Int64
		t.ToAccountID = &v
	}
	if category.Valid {
		v := category.Int64
		t.CategoryID = &v
	}
	if attachment.Valid {
		v := attachment.Int64
		t.AttachmentID = &v
	}
	if external.Valid {
		t.ExternalID = external.String
	}
	if batch.Valid {
		v := batch.String
		t.BatchID = &v
	}
	return t, err
}

func hydrateTransaction(t *Transaction, accounts map[int64]Account, categories map[int64]Category, attachments map[int64]AttachmentView) {
	if a, ok := accounts[t.AccountID]; ok {
		cp := a
		t.Account = &cp
	}
	if t.ToAccountID != nil {
		if a, ok := accounts[*t.ToAccountID]; ok {
			cp := a
			t.ToAccount = &cp
		}
	}
	if t.CategoryID != nil {
		if c, ok := categories[*t.CategoryID]; ok {
			cp := c
			t.Category = &cp
		}
	}
	if t.AttachmentID != nil {
		if a, ok := attachments[*t.AttachmentID]; ok {
			cp := a
			t.Attachment = &cp
		}
	}
}

func (d *DB) ListDrafts(ctx context.Context, status string) ([]Draft, error) {
	q := `SELECT id, source, status, raw_text, confidence, attachment_id, created_at, approved_at, batch_id FROM drafts`
	args := []any{}
	if status != "" {
		q += ` WHERE status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY id DESC`
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	categories, err := categoryMap(ctx, d)
	if err != nil {
		return nil, err
	}
	attachments, err := attachmentMap(ctx, d)
	if err != nil {
		return nil, err
	}
	out := make([]Draft, 0)
	for rows.Next() {
		dr, err := scanDraft(rows, attachments)
		if err != nil {
			return nil, err
		}
		dr.Rows, err = d.draftRows(ctx, dr.ID, categories)
		if err != nil {
			return nil, err
		}
		out = append(out, dr)
	}
	return out, rows.Err()
}

func (d *DB) DraftByID(ctx context.Context, id int64) (Draft, error) {
	attachments, err := attachmentMap(ctx, d)
	if err != nil {
		return Draft{}, err
	}
	row := d.QueryRowContext(ctx,
		`SELECT id, source, status, raw_text, confidence, attachment_id, created_at, approved_at, batch_id FROM drafts WHERE id = ?`, id)
	dr, err := scanDraft(row, attachments)
	if err != nil {
		return Draft{}, err
	}
	categories, err := categoryMap(ctx, d)
	if err != nil {
		return Draft{}, err
	}
	dr.Rows, err = d.draftRows(ctx, dr.ID, categories)
	if err != nil {
		return Draft{}, err
	}
	return dr, nil
}

func scanDraft(scanner interface{ Scan(...any) error }, attachments map[int64]AttachmentView) (Draft, error) {
	var dr Draft
	var attachment sql.NullInt64
	var approved, batch sql.NullString
	err := scanner.Scan(&dr.ID, &dr.Source, &dr.Status, &dr.RawText, &dr.Confidence, &attachment,
		&dr.CreatedAt, &approved, &batch)
	if err != nil {
		return dr, err
	}
	dr.Rows = []DraftRow{}
	if attachment.Valid {
		v := attachment.Int64
		dr.AttachmentID = &v
		if a, ok := attachments[v]; ok {
			cp := a
			dr.Attachment = &cp
		}
	}
	if approved.Valid {
		v := approved.String
		dr.ApprovedAt = &v
	}
	if batch.Valid {
		v := batch.String
		dr.BatchID = &v
	}
	return dr, nil
}

func (d *DB) draftRows(ctx context.Context, draftID int64, categories map[int64]Category) ([]DraftRow, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT r.id, r.draft_id, r.date, r.description, r.amount, r.direction, r.category_id, r.account_id,
		        r.confidence, r.selected, r.transaction_id, r.sort_order, COALESCE(a.name, '')
		 FROM draft_rows r LEFT JOIN accounts a ON a.id = r.account_id
		 WHERE r.draft_id = ? ORDER BY r.sort_order, r.id`, draftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DraftRow, 0)
	for rows.Next() {
		var r DraftRow
		var category, account, transaction sql.NullInt64
		var selected int
		if err := rows.Scan(&r.ID, &r.DraftID, &r.Date, &r.Description, &r.Amount, &r.Direction,
			&category, &account, &r.Confidence, &selected, &transaction, &r.SortOrder, &r.AccountName); err != nil {
			return nil, err
		}
		r.Selected = selected == 1
		if category.Valid {
			v := category.Int64
			r.CategoryID = &v
			if c, ok := categories[v]; ok {
				cp := c
				r.Category = &cp
			}
		}
		if account.Valid {
			v := account.Int64
			r.AccountID = &v
		}
		if transaction.Valid {
			v := transaction.Int64
			r.TransactionID = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) ListBills(ctx context.Context, month string, accountID *int64, today time.Time) ([]Bill, error) {
	args := []any{}
	payJoin := ""
	paymentColumns := ", NULL, NULL"
	if month != "" {
		payJoin = ` LEFT JOIN bill_payments p ON p.bill_id = b.id AND p.month = ?`
		args = append(args, month)
		paymentColumns = ", p.paid_at, p.transaction_id"
	}
	q := `SELECT b.id, b.name, b.amount, b.category_id, b.account_id, b.due_day, b.recurrence, b.active, b.notes, b.created_at` +
		paymentColumns + ` FROM bills b` + payJoin + ` WHERE 1=1`
	if accountID != nil {
		q += ` AND b.account_id = ?`
		args = append(args, *accountID)
	}
	q += ` ORDER BY b.due_day, b.name, b.id`
	rows, err := d.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Bill, 0)
	currentMonth := today.Format("2006-01")
	for rows.Next() {
		var b Bill
		var category, account, transaction sql.NullInt64
		var active int
		var paid sql.NullString
		if err := rows.Scan(&b.ID, &b.Name, &b.Amount, &category, &account, &b.DueDay, &b.Recurrence,
			&active, &b.Notes, &b.CreatedAt, &paid, &transaction); err != nil {
			return nil, err
		}
		b.Active = active == 1
		if category.Valid {
			v := category.Int64
			b.CategoryID = &v
		}
		if account.Valid {
			v := account.Int64
			b.AccountID = &v
		}
		if paid.Valid {
			v := paid.String
			b.PaidAt = &v
		}
		if transaction.Valid {
			v := transaction.Int64
			b.TransactionID = &v
		}
		if month != "" {
			b.Status = billStatus(month, currentMonth, b.DueDay, today.Day(), paid.Valid)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func billStatus(month, currentMonth string, dueDay, todayDay int, paid bool) string {
	if paid {
		return "paid"
	}
	if month < currentMonth {
		return "overdue"
	}
	if month > currentMonth {
		return "unpaid"
	}
	if todayDay > dueDay {
		return "overdue"
	}
	return "due"
}

func (d *DB) BillByID(ctx context.Context, id int64) (Bill, error) {
	var b Bill
	var category, account sql.NullInt64
	var active int
	err := d.QueryRowContext(ctx,
		`SELECT id, name, amount, category_id, account_id, due_day, recurrence, active, notes, created_at
		 FROM bills WHERE id = ?`, id).
		Scan(&b.ID, &b.Name, &b.Amount, &category, &account, &b.DueDay, &b.Recurrence, &active, &b.Notes, &b.CreatedAt)
	if err != nil {
		return b, err
	}
	b.Active = active == 1
	if category.Valid {
		v := category.Int64
		b.CategoryID = &v
	}
	if account.Valid {
		v := account.Int64
		b.AccountID = &v
	}
	var paid sql.NullString
	var transaction sql.NullInt64
	err = d.QueryRowContext(ctx,
		`SELECT paid_at, transaction_id FROM bill_payments WHERE bill_id = ? ORDER BY month DESC LIMIT 1`, id).
		Scan(&paid, &transaction)
	if err == nil {
		if paid.Valid {
			v := paid.String
			b.PaidAt = &v
		}
		if transaction.Valid {
			v := transaction.Int64
			b.TransactionID = &v
		}
	} else if err != sql.ErrNoRows {
		return b, err
	}
	return b, nil
}

func (d *DB) ListBudgets(ctx context.Context, month string, basis int64) ([]Budget, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT b.id, b.month, b.category_id, b.amount, b.percent_bp,
		 COALESCE((SELECT SUM(t.amount) FROM transactions t
		   WHERE t.category_id = b.category_id AND t.type IN ('expense','bill') AND substr(t.date,1,7) = b.month), 0)
		 FROM budgets b WHERE b.month = ? ORDER BY b.category_id`, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Budget, 0)
	for rows.Next() {
		var b Budget
		if err := rows.Scan(&b.ID, &b.Month, &b.CategoryID, &b.Amount, &b.PercentBP, &b.Spent); err != nil {
			return nil, err
		}
		if b.PercentBP > 0 {
			b.Amount = (basis*b.PercentBP + 5000) / 10000
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (d *DB) ListAllocationRules(ctx context.Context) ([]AllocationRule, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT r.id, r.name, r.kind, r.value, r.target_account_id, r.priority, r.active, COALESCE(a.name,'')
		 FROM allocation_rules r LEFT JOIN accounts a ON a.id = r.target_account_id
		 ORDER BY r.priority, r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AllocationRule, 0)
	for rows.Next() {
		var r AllocationRule
		var active int
		if err := rows.Scan(&r.ID, &r.Name, &r.Kind, &r.Value, &r.TargetAccountID, &r.Priority, &active, &r.TargetAccountName); err != nil {
			return nil, err
		}
		r.Active = active == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) AllocationRuleByID(ctx context.Context, id int64) (AllocationRule, error) {
	var r AllocationRule
	var active int
	err := d.QueryRowContext(ctx,
		`SELECT r.id, r.name, r.kind, r.value, r.target_account_id, r.priority, r.active, COALESCE(a.name,'')
		 FROM allocation_rules r LEFT JOIN accounts a ON a.id = r.target_account_id WHERE r.id = ?`, id).
		Scan(&r.ID, &r.Name, &r.Kind, &r.Value, &r.TargetAccountID, &r.Priority, &active, &r.TargetAccountName)
	r.Active = active == 1
	return r, err
}

func (d *DB) ListTelegramLinks(ctx context.Context) ([]TelegramLink, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT id, telegram_user_id, chat_id, username, created_at FROM telegram_links ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TelegramLink, 0)
	for rows.Next() {
		var l TelegramLink
		if err := rows.Scan(&l.ID, &l.TelegramUserID, &l.ChatID, &l.Username, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (d *DB) TelegramOwner(ctx context.Context, telegramUserID int64) (int64, error) {
	var id int64
	err := d.QueryRowContext(ctx,
		`SELECT user_id FROM telegram_links WHERE telegram_user_id = ?`, telegramUserID).Scan(&id)
	return id, err
}

func (d *DB) ImportBatchCount(ctx context.Context) (int64, error) {
	var n int64
	err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM import_batches`).Scan(&n)
	return n, err
}

func (d *DB) Count(ctx context.Context, table string) (int64, error) {
	switch table {
	case "transactions", "accounts", "categories", "drafts", "bills", "attachments":
	default:
		return 0, fmt.Errorf("unsupported table")
	}
	var n int64
	err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table).Scan(&n)
	return n, err
}
