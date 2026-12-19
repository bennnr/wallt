package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	seedpkg "wallt/server/internal/seed"
)

type SeedResult struct {
	Imported     bool `json:"imported"`
	Accounts     int  `json:"accounts"`
	Categories   int  `json:"categories"`
	Transactions int  `json:"transactions"`
	DayNotes     int  `json:"day_notes"`
	Bills        int  `json:"bills"`
	BillPayments int  `json:"bill_payments"`
}

func (d *DB) ImportSeed(ctx context.Context) (SeedResult, error) {
	var result SeedResult
	var count int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions`).Scan(&count); err != nil {
		return result, fmt.Errorf("count transactions: %w", err)
	}
	if count > 0 {
		return result, nil
	}

	ledger, err := seedpkg.Parse()
	if err != nil {
		return result, fmt.Errorf("parse embedded ledger: %w", err)
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return result, fmt.Errorf("begin seed transaction: %w", err)
	}
	defer tx.Rollback()

	now := time.Now().UTC().Format(time.RFC3339)
	accountIDs := map[string]int64{}
	for _, a := range ledger.Accounts {
		typ := strings.ToLower(strings.TrimSpace(a.Type))
		if typ == "" {
			typ = "bank"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO accounts (name, type, institution, color, initial_balance, goal_amount, archived, sort_order, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
			a.Name, typ, a.Institution, a.Color, a.InitialBalance, a.GoalAmount, a.SortOrder, now); err != nil {
			return result, fmt.Errorf("seed account %q: %w", a.Name, err)
		}
		id, err := accountID(ctx, tx, a.Name)
		if err != nil {
			return result, err
		}
		accountIDs[strings.ToLower(a.Name)] = id
		result.Accounts++
	}

	defaultAccount, err := defaultAccountID(ctx, tx)
	if err != nil {
		return result, err
	}
	if defaultAccount == 0 {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO accounts (name, type, color, archived, sort_order, created_at) VALUES ('Utama', 'bank', '#7dd3fc', 0, 1, ?)`, now)
		if err != nil {
			return result, fmt.Errorf("create fallback account: %w", err)
		}
		defaultAccount, _ = res.LastInsertId()
	}
	savingsAccount, err := firstAccountOfType(ctx, tx, "savings")
	if err != nil {
		return result, err
	}
	if savingsAccount == 0 {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO accounts (name, type, color, archived, sort_order, created_at) VALUES ('Tabungan', 'savings', '#86efac', 0, 3, ?)`, now)
		if err != nil {
			return result, fmt.Errorf("create savings account: %w", err)
		}
		savingsAccount, _ = res.LastInsertId()
	}

	categoryIDs := map[string]int64{}
	for _, c := range ledger.Categories {
		if c.Name == "" {
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(c.Kind))
		if kind == "" {
			kind = "expense"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
			 VALUES (?, ?, ?, ?, '', '', 0, ?)`,
			c.Name, kind, c.Group, c.Description, now); err != nil {
			return result, fmt.Errorf("seed category %q: %w", c.Name, err)
		}
		id, err := categoryID(ctx, tx, c.Name, kind)
		if err != nil {
			return result, err
		}
		categoryIDs[strings.ToLower(c.Name)] = id
		result.Categories++
	}

	ensureCategory := func(name, kind, group string) (int64, error) {
		key := strings.ToLower(strings.TrimSpace(name))
		if id, ok := categoryIDs[key]; ok {
			return id, nil
		}
		if name == "" {
			name = "Etc"
		}
		if kind == "" {
			kind = "expense"
		}
		if group == "" {
			group = "Other"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
			 VALUES (?, ?, ?, '', '', '', 0, ?)`, name, kind, group, now); err != nil {
			return 0, err
		}
		id, err := categoryID(ctx, tx, name, kind)
		if err != nil {
			return 0, err
		}
		categoryIDs[key] = id
		result.Categories++
		return id, nil
	}

	for _, b := range ledger.Bills {
		if _, err := ensureCategory(b.Category, "expense", "Bills"); err != nil {
			return result, fmt.Errorf("seed bill category %q: %w", b.Category, err)
		}
	}

	type billTxRow struct {
		id     int64
		date   string
		amount int64
	}
	billTxByCategory := map[int64][]billTxRow{}

	for i, t := range ledger.Transactions {
		if t.Amount <= 0 {
			return result, fmt.Errorf("seed transaction %d has non-positive amount", i)
		}
		kind := strings.ToLower(strings.TrimSpace(t.Type))
		if kind == "" {
			kind = "expense"
		}
		categoryID, err := ensureCategory(t.Category, kind, t.Group)
		if err != nil {
			return result, fmt.Errorf("seed transaction category %q: %w", t.Category, err)
		}
		txType := kind
		if strings.EqualFold(t.Group, "Bills") {
			txType = "bill"
		}
		accountID := defaultAccount
		var toAccountID *int64
		if txType == "saving" {
			to := savingsAccount
			toAccountID = &to
			if to == accountID {
				accountID = defaultAccount
			}
		}
		note := ""
		if t.Note != nil {
			note = *t.Note
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO transactions (type, date, amount, account_id, to_account_id, category_id, note, merchant, source, external_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, '', 'import', ?, ?, ?)`,
			txType, t.Date, t.Amount, accountID, toAccountID, categoryID, note, "seed:"+strconv.Itoa(i), now, now)
		if err != nil {
			return result, fmt.Errorf("seed transaction %d: %w", i, err)
		}
		id, _ := res.LastInsertId()
		result.Transactions++
		if txType == "bill" {
			billTxByCategory[categoryID] = append(billTxByCategory[categoryID], billTxRow{id: id, date: t.Date, amount: t.Amount})
		}
	}

	for _, n := range ledger.DayNotes {
		if n.Date == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO day_notes (date, note, updated_at) VALUES (?, ?, ?)
			 ON CONFLICT(date) DO UPDATE SET note = excluded.note, updated_at = excluded.updated_at`,
			n.Date, n.Note, now); err != nil {
			return result, fmt.Errorf("seed day note %q: %w", n.Date, err)
		}
		result.DayNotes++
	}

	billIDs := map[string]int64{}
	for _, b := range ledger.Bills {
		categoryID, err := ensureCategory(b.Category, "expense", "Bills")
		if err != nil {
			return result, err
		}
		var existing int64
		err = tx.QueryRowContext(ctx, `SELECT id FROM bills WHERE lower(name) = lower(?)`, b.Name).Scan(&existing)
		if err == sql.ErrNoRows {
			dueDay := b.DueDay
			if dueDay < 1 || dueDay > 31 {
				dueDay = 1
			}
			recurrence := b.Recurrence
			if recurrence == "" {
				recurrence = "monthly"
			}
			active := 0
			if b.Active {
				active = 1
			}
			res, err := tx.ExecContext(ctx,
				`INSERT INTO bills (name, amount, category_id, account_id, due_day, recurrence, active, notes, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, '', ?)`,
				b.Name, b.Amount, categoryID, defaultAccount, dueDay, recurrence, active, now)
			if err != nil {
				return result, fmt.Errorf("seed bill %q: %w", b.Name, err)
			}
			existing, _ = res.LastInsertId()
			result.Bills++
		} else if err != nil {
			return result, fmt.Errorf("find seed bill %q: %w", b.Name, err)
		}
		billIDs[strings.ToLower(b.Name)] = existing

		for _, t := range billTxByCategory[categoryID] {
			month := t.date
			if len(month) >= 7 {
				month = month[:7]
			}
			res, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO bill_payments (bill_id, month, amount, paid_at, transaction_id, created_at)
				 VALUES (?, ?, ?, ?, ?, ?)`,
				existing, month, t.amount, t.date, t.id, now)
			if err != nil {
				return result, fmt.Errorf("seed bill payment %q %s: %w", b.Name, month, err)
			}
			if n, _ := res.RowsAffected(); n > 0 {
				result.BillPayments++
			}
		}
	}

	batch := "seed-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO import_batches (batch_id, source, row_count, created_at) VALUES (?, 'seed', ?, ?)`,
		batch, result.Transactions, now); err != nil {
		return result, fmt.Errorf("record seed import: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO audit_log (user_id, action, entity, entity_id, detail, created_at)
		 VALUES (NULL, 'seed.import', 'transactions', 0, ?, ?)`,
		fmt.Sprintf("imported %d transactions from %s", result.Transactions, ledger.Source), now); err != nil {
		return result, fmt.Errorf("audit seed import: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return result, fmt.Errorf("commit seed import: %w", err)
	}
	result.Imported = true
	return result, nil
}

func accountID(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE lower(name) = lower(?)`, name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("find account %q: %w", name, err)
	}
	return id, nil
}

func categoryID(ctx context.Context, tx *sql.Tx, name, kind string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE kind = ? AND lower(name) = lower(?) ORDER BY archived, id LIMIT 1`,
		kind, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = tx.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE lower(name) = lower(?) ORDER BY archived, id LIMIT 1`,
		name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("find category %q: %w", name, err)
	}
	return id, nil
}

func defaultAccountID(ctx context.Context, tx *sql.Tx) (int64, error) {
	for _, q := range []string{
		`SELECT id FROM accounts WHERE lower(name) = 'utama' ORDER BY id LIMIT 1`,
		`SELECT id FROM accounts WHERE archived = 0 AND type IN ('bank', 'ewallet', 'cash') ORDER BY sort_order, id LIMIT 1`,
		`SELECT id FROM accounts ORDER BY id LIMIT 1`,
	} {
		var id int64
		err := tx.QueryRowContext(ctx, q).Scan(&id)
		if err == nil {
			return id, nil
		}
		if err != sql.ErrNoRows {
			return 0, fmt.Errorf("find default account: %w", err)
		}
	}
	return 0, nil
}

func firstAccountOfType(ctx context.Context, tx *sql.Tx, typ string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM accounts WHERE type = ? ORDER BY sort_order, id LIMIT 1`, typ).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("find %s account: %w", typ, err)
	}
	return id, nil
}
