package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type TxQuery struct {
	From        string
	To          string
	Types       []string
	CategoryIDs []int64
	AccountID   *int64
	Query       string
	MinAmount   int64
	MaxAmount   int64
}

type TypeTotals struct {
	Income        int64
	Expense       int64
	Bills         int64
	Saving        int64
	Transfer      int64
	IncomeCount   int64
	ExpenseCount  int64
	BillsCount    int64
	SavingCount   int64
	TransferCount int64
}

func (t TypeTotals) Spending() int64 { return t.Expense + t.Bills }

func (t TypeTotals) Count() int64 {
	return t.IncomeCount + t.ExpenseCount + t.BillsCount + t.SavingCount + t.TransferCount
}

func (t TypeTotals) Net() int64 { return t.Income - t.Expense - t.Bills - t.Saving }

type TxStats struct {
	Count int64
	Sum   int64
	Max   int64
	Min   int64
}

type TxGroup struct {
	Key    string
	Label  string
	Amount int64
	Count  int64
}

type TxBrief struct {
	ID       int64
	Date     string
	Type     string
	Amount   int64
	Category string
	Account  string
	Note     string
	Merchant string
}

var validTxTypes = map[string]bool{"income": true, "expense": true, "bill": true, "saving": true, "transfer": true}

func (q TxQuery) where(withTypes bool) (string, []any, error) {
	where := []string{"1=1"}
	args := make([]any, 0, 10)
	if q.From != "" {
		where = append(where, "t.date >= ?")
		args = append(args, q.From)
	}
	if q.To != "" {
		where = append(where, "t.date <= ?")
		args = append(args, q.To)
	}
	if withTypes && len(q.Types) > 0 {
		marks := make([]string, 0, len(q.Types))
		for _, typ := range q.Types {
			if !validTxTypes[typ] {
				return "", nil, fmt.Errorf("unsupported transaction type %q", typ)
			}
			marks = append(marks, "?")
			args = append(args, typ)
		}
		where = append(where, "t.type IN ("+strings.Join(marks, ",")+")")
	}
	if len(q.CategoryIDs) > 0 {
		marks := make([]string, 0, len(q.CategoryIDs))
		for _, id := range q.CategoryIDs {
			marks = append(marks, "?")
			args = append(args, id)
		}
		where = append(where, "t.category_id IN ("+strings.Join(marks, ",")+")")
	}
	if q.AccountID != nil {
		where = append(where, "(t.account_id = ? OR t.to_account_id = ?)")
		args = append(args, *q.AccountID, *q.AccountID)
	}
	if s := strings.TrimSpace(q.Query); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		where = append(where, "(lower(t.note) LIKE ? OR lower(t.merchant) LIKE ? OR lower(COALESCE(c.name, '')) LIKE ?)")
		args = append(args, like, like, like)
	}
	if q.MinAmount > 0 {
		where = append(where, "t.amount >= ?")
		args = append(args, q.MinAmount)
	}
	if q.MaxAmount > 0 {
		where = append(where, "t.amount <= ?")
		args = append(args, q.MaxAmount)
	}
	return ` FROM transactions t LEFT JOIN categories c ON c.id = t.category_id LEFT JOIN accounts a ON a.id = t.account_id WHERE ` +
		strings.Join(where, " AND "), args, nil
}

func (d *DB) TypeTotals(ctx context.Context, q TxQuery) (TypeTotals, error) {
	base, args, err := q.where(false)
	if err != nil {
		return TypeTotals{}, err
	}
	var out TypeTotals
	err = d.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN t.type = 'income' THEN t.amount END), 0),
		COALESCE(SUM(CASE WHEN t.type = 'expense' THEN t.amount END), 0),
		COALESCE(SUM(CASE WHEN t.type = 'bill' THEN t.amount END), 0),
		COALESCE(SUM(CASE WHEN t.type = 'saving' THEN t.amount END), 0),
		COALESCE(SUM(CASE WHEN t.type = 'transfer' THEN t.amount END), 0),
		COUNT(CASE WHEN t.type = 'income' THEN 1 END),
		COUNT(CASE WHEN t.type = 'expense' THEN 1 END),
		COUNT(CASE WHEN t.type = 'bill' THEN 1 END),
		COUNT(CASE WHEN t.type = 'saving' THEN 1 END),
		COUNT(CASE WHEN t.type = 'transfer' THEN 1 END)`+base, args...).
		Scan(&out.Income, &out.Expense, &out.Bills, &out.Saving, &out.Transfer,
			&out.IncomeCount, &out.ExpenseCount, &out.BillsCount, &out.SavingCount, &out.TransferCount)
	return out, err
}

func (d *DB) TransactionStats(ctx context.Context, q TxQuery) (TxStats, error) {
	base, args, err := q.where(true)
	if err != nil {
		return TxStats{}, err
	}
	var out TxStats
	err = d.QueryRowContext(ctx,
		`SELECT COUNT(*), COALESCE(SUM(t.amount), 0), COALESCE(MAX(t.amount), 0), COALESCE(MIN(t.amount), 0)`+base, args...).
		Scan(&out.Count, &out.Sum, &out.Max, &out.Min)
	return out, err
}

func (d *DB) GroupTransactions(ctx context.Context, q TxQuery, groupBy, order string, limit int) ([]TxGroup, error) {
	base, args, err := q.where(true)
	if err != nil {
		return nil, err
	}
	var key, label string
	switch groupBy {
	case "category":
		key = "COALESCE(CAST(t.category_id AS TEXT), '')"
		label = "COALESCE(MAX(c.name), 'Tanpa kategori')"
	case "account":
		key = "CAST(t.account_id AS TEXT)"
		label = "COALESCE(MAX(a.name), '')"
	case "day":
		key = "t.date"
		label = "t.date"
	case "week":
		key = "date(t.date, '-' || ((CAST(strftime('%w', t.date) AS INTEGER) + 6) % 7) || ' days')"
		label = key
	case "month":
		key = "substr(t.date, 1, 7)"
		label = key
	case "type":
		key = "t.type"
		label = "t.type"
	default:
		return nil, fmt.Errorf("unsupported group %q", groupBy)
	}
	orderBy := "SUM(t.amount) DESC, grp_key"
	switch order {
	case "amount_asc":
		orderBy = "SUM(t.amount) ASC, grp_key"
	case "key_asc":
		orderBy = "grp_key ASC"
	case "key_desc":
		orderBy = "grp_key DESC"
	}
	if limit <= 0 || limit > 400 {
		limit = 400
	}
	query := `SELECT ` + key + ` AS grp_key, ` + label + `, SUM(t.amount), COUNT(*)` + base +
		` GROUP BY grp_key ORDER BY ` + orderBy + ` LIMIT ?`
	rows, err := d.QueryContext(ctx, query, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TxGroup, 0)
	for rows.Next() {
		var g TxGroup
		var labelValue sql.NullString
		if err := rows.Scan(&g.Key, &labelValue, &g.Amount, &g.Count); err != nil {
			return nil, err
		}
		g.Label = labelValue.String
		out = append(out, g)
	}
	return out, rows.Err()
}

func (d *DB) TransactionBriefs(ctx context.Context, q TxQuery, order string, limit int) ([]TxBrief, error) {
	base, args, err := q.where(true)
	if err != nil {
		return nil, err
	}
	orderBy := "t.date DESC, t.id DESC"
	switch order {
	case "amount_desc":
		orderBy = "t.amount DESC, t.date DESC, t.id DESC"
	case "amount_asc":
		orderBy = "t.amount ASC, t.date DESC, t.id DESC"
	}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	rows, err := d.QueryContext(ctx,
		`SELECT t.id, t.date, t.type, t.amount, COALESCE(c.name, ''), COALESCE(a.name, ''), t.note, t.merchant`+
			base+` ORDER BY `+orderBy+` LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TxBrief, 0)
	for rows.Next() {
		var b TxBrief
		if err := rows.Scan(&b.ID, &b.Date, &b.Type, &b.Amount, &b.Category, &b.Account, &b.Note, &b.Merchant); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
