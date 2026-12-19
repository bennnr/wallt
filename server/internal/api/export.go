package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"wallt/server/internal/store"
)

type exportData struct {
	Version         int                    `json:"version"`
	ExportedAt      string                 `json:"exported_at"`
	Accounts        []store.Account        `json:"accounts"`
	Categories      []store.Category       `json:"categories"`
	Transactions    []store.Transaction    `json:"transactions"`
	DayNotes        []store.DayNote        `json:"day_notes"`
	Budgets         []store.Budget         `json:"budgets"`
	Bills           []store.Bill           `json:"bills"`
	AllocationRules []store.AllocationRule `json:"allocation_rules"`
	Drafts          []store.Draft          `json:"drafts"`
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	accounts, err := a.db.ListAccounts(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	categories, err := a.db.ListCategories(ctx, "", true)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	transactions, err := a.db.AllTransactions(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	notes, err := a.db.AllDayNotes(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	budgets, err := a.db.AllBudgets(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	bills, err := a.db.ListBills(ctx, "", nil, a.now())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	rules, err := a.db.ListAllocationRules(ctx)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	drafts, err := a.db.ListDrafts(ctx, "")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	data := exportData{
		Version:         1,
		ExportedAt:      time.Now().UTC().Format(time.RFC3339),
		Accounts:        accounts,
		Categories:      categories,
		Transactions:    transactions,
		DayNotes:        notes,
		Budgets:         budgets,
		Bills:           bills,
		AllocationRules: rules,
		Drafts:          drafts,
	}
	w.Header().Set("Content-Disposition", `attachment; filename="wallt-export-`+a.today()+`.json"`)
	writeJSON(w, http.StatusOK, data)
}

type importCounts struct {
	Accounts        int `json:"accounts"`
	Categories      int `json:"categories"`
	Transactions    int `json:"transactions"`
	DayNotes        int `json:"day_notes"`
	Budgets         int `json:"budgets"`
	Bills           int `json:"bills"`
	AllocationRules int `json:"allocation_rules"`
	Drafts          int `json:"drafts"`
	Skipped         int `json:"skipped"`
}

func (a *App) handleImport(w http.ResponseWriter, r *http.Request) {
	const maxBody = 64 << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || int64(len(body)) > maxBody {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "import body is too large", "")
			return
		}
		validationError(w, "could not read import body", "")
		return
	}
	if int64(len(body)) > maxBody {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "import body is too large", "")
		return
	}
	payload := body
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil && len(envelope.Data) > 0 && string(envelope.Data) != "null" {
		payload = envelope.Data
	}
	var data exportData
	if err := json.Unmarshal(payload, &data); err != nil {
		validationError(w, "invalid import data", "")
		return
	}
	if data.Accounts == nil && data.Categories == nil && data.Transactions == nil {
		validationError(w, "import data has no accounts, categories, or transactions", "data")
		return
	}
	counts, err := a.importData(r.Context(), data)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "data.import", Entity: "import_batches", Detail: strconv.Itoa(counts.Transactions)})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "imported": counts})
}

func (a *App) importData(ctx context.Context, data exportData) (importCounts, error) {
	var counts importCounts
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return counts, err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)

	accountMap := map[int64]int64{}
	accountByName := map[string]int64{}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM accounts`)
	if err != nil {
		return counts, err
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return counts, err
		}
		accountByName[strings.ToLower(name)] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return counts, err
	}
	for _, acc := range data.Accounts {
		name := strings.TrimSpace(acc.Name)
		if name == "" {
			counts.Skipped++
			continue
		}
		if id, ok := accountByName[strings.ToLower(name)]; ok {
			accountMap[acc.ID] = id
			continue
		}
		typ := strings.ToLower(strings.TrimSpace(acc.Type))
		if !validAccountType(typ) {
			typ = "bank"
		}
		archived := 0
		if acc.Archived {
			archived = 1
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO accounts (name, type, institution, color, initial_balance, goal_amount, archived, sort_order, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			name, typ, acc.Institution, acc.Color, acc.InitialBalance, acc.GoalAmount, archived, acc.SortOrder, now)
		if err != nil {
			return counts, err
		}
		id, _ := res.LastInsertId()
		accountMap[acc.ID] = id
		accountByName[strings.ToLower(name)] = id
		counts.Accounts++
	}

	categoryMap := map[int64]int64{}
	categoryByName := map[string]int64{}
	categoryRows, err := tx.QueryContext(ctx, `SELECT id, name, kind FROM categories`)
	if err != nil {
		return counts, err
	}
	for categoryRows.Next() {
		var id int64
		var name, kind string
		if err := categoryRows.Scan(&id, &name, &kind); err != nil {
			categoryRows.Close()
			return counts, err
		}
		categoryByName[strings.ToLower(kind)+"|"+strings.ToLower(name)] = id
	}
	categoryRows.Close()
	if err := categoryRows.Err(); err != nil {
		return counts, err
	}
	ensureCategory := func(oldID int64, name, kind, group string) (int64, error) {
		if oldID != 0 {
			if id, ok := categoryMap[oldID]; ok {
				return id, nil
			}
		}
		name = strings.TrimSpace(name)
		kind = strings.ToLower(strings.TrimSpace(kind))
		if !validCategoryKind(kind) {
			kind = "expense"
		}
		if name == "" {
			name = "Etc"
		}
		key := strings.ToLower(kind) + "|" + strings.ToLower(name)
		if id, ok := categoryByName[key]; ok {
			if oldID != 0 {
				categoryMap[oldID] = id
			}
			return id, nil
		}
		if group == "" {
			group = "Other"
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
			 VALUES (?, ?, ?, '', '', '', 0, ?)`, name, kind, group, now)
		if err != nil {
			return 0, err
		}
		id, _ := res.LastInsertId()
		categoryByName[key] = id
		if oldID != 0 {
			categoryMap[oldID] = id
		}
		counts.Categories++
		return id, nil
	}
	for _, cat := range data.Categories {
		if _, err := ensureCategory(cat.ID, cat.Name, cat.Kind, cat.Group); err != nil {
			return counts, err
		}
	}

	for _, t := range data.Transactions {
		typ := strings.ToLower(strings.TrimSpace(t.Type))
		if !validTransactionType(typ) || !validAmount(t.Amount) {
			counts.Skipped++
			continue
		}
		date, ok := parseDateStrict(t.Date)
		if !ok {
			counts.Skipped++
			continue
		}
		accountID := accountMap[t.AccountID]
		if accountID == 0 && t.Account != nil {
			accountID = accountByName[strings.ToLower(t.Account.Name)]
		}
		if accountID == 0 {
			counts.Skipped++
			continue
		}
		var toAccountID *int64
		if t.ToAccountID != nil {
			if id := accountMap[*t.ToAccountID]; id != 0 {
				toAccountID = &id
			} else if t.ToAccount != nil {
				if id := accountByName[strings.ToLower(t.ToAccount.Name)]; id != 0 {
					toAccountID = &id
				}
			}
		}
		if (typ == "transfer" || typ == "saving") && toAccountID == nil {
			counts.Skipped++
			continue
		}
		var categoryID *int64
		if t.CategoryID != nil {
			if id := categoryMap[*t.CategoryID]; id != 0 {
				categoryID = &id
			}
		}
		if categoryID == nil && t.Category != nil {
			id, err := ensureCategory(0, t.Category.Name, t.Category.Kind, t.Category.Group)
			if err != nil {
				return counts, err
			}
			categoryID = &id
		}
		if t.ExternalID != "" {
			var exists int
			if err := tx.QueryRowContext(ctx, `SELECT 1 FROM transactions WHERE external_id = ? LIMIT 1`, t.ExternalID).Scan(&exists); err == nil {
				counts.Skipped++
				continue
			} else if err != sql.ErrNoRows {
				return counts, err
			}
		}
		external := any(nil)
		if t.ExternalID != "" {
			external = t.ExternalID
		}
		source := t.Source
		if source == "" {
			source = "import"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO transactions (type, date, amount, account_id, to_account_id, category_id, note, merchant, source, external_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			typ, date, t.Amount, accountID, toAccountID, categoryID, t.Note, t.Merchant, source, external, now, now); err != nil {
			return counts, err
		}
		counts.Transactions++
	}

	for _, note := range data.DayNotes {
		date, ok := parseDateStrict(note.Date)
		if !ok {
			counts.Skipped++
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO day_notes (date, note, updated_at) VALUES (?, ?, ?)
			 ON CONFLICT(date) DO UPDATE SET note = excluded.note, updated_at = excluded.updated_at`,
			date, note.Note, now); err != nil {
			return counts, err
		}
		counts.DayNotes++
	}

	for _, budget := range data.Budgets {
		month, ok := parseMonthStrict(budget.Month)
		if !ok || budget.Amount < 0 {
			counts.Skipped++
			continue
		}
		categoryID := categoryMap[budget.CategoryID]
		if categoryID == 0 {
			counts.Skipped++
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO budgets (month, category_id, amount, created_at) VALUES (?, ?, ?, ?)
			 ON CONFLICT(month, category_id) DO UPDATE SET amount = excluded.amount`,
			month, categoryID, budget.Amount, now); err != nil {
			return counts, err
		}
		counts.Budgets++
	}

	for _, bill := range data.Bills {
		name := strings.TrimSpace(bill.Name)
		if name == "" || !validAmount(bill.Amount) {
			counts.Skipped++
			continue
		}
		var exists int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM bills WHERE lower(name) = lower(?) LIMIT 1`, name).Scan(&exists)
		if err == nil {
			counts.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return counts, err
		}
		var categoryID *int64
		if bill.CategoryID != nil {
			if id := categoryMap[*bill.CategoryID]; id != 0 {
				categoryID = &id
			}
		}
		var accountID *int64
		if bill.AccountID != nil {
			if id := accountMap[*bill.AccountID]; id != 0 {
				accountID = &id
			}
		}
		active := 0
		if bill.Active {
			active = 1
		}
		dueDay := bill.DueDay
		if dueDay < 1 || dueDay > 31 {
			dueDay = 1
		}
		recurrence := bill.Recurrence
		if !validRecurrence(recurrence) {
			recurrence = "monthly"
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bills (name, amount, category_id, account_id, due_day, recurrence, active, notes, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			name, bill.Amount, categoryID, accountID, dueDay, recurrence, active, bill.Notes, now); err != nil {
			return counts, err
		}
		counts.Bills++
	}

	for _, rule := range data.AllocationRules {
		name := strings.TrimSpace(rule.Name)
		if name == "" || (rule.Kind != "percent" && rule.Kind != "fixed") || rule.Value < 0 {
			counts.Skipped++
			continue
		}
		var exists int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM allocation_rules WHERE lower(name) = lower(?) LIMIT 1`, name).Scan(&exists)
		if err == nil {
			counts.Skipped++
			continue
		}
		if err != sql.ErrNoRows {
			return counts, err
		}
		target := accountMap[rule.TargetAccountID]
		if target == 0 {
			counts.Skipped++
			continue
		}
		active := 0
		if rule.Active {
			active = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO allocation_rules (name, kind, value, target_account_id, priority, active, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			name, rule.Kind, rule.Value, target, rule.Priority, active, now); err != nil {
			return counts, err
		}
		counts.AllocationRules++
	}

	for _, draft := range data.Drafts {
		if draft.Status != "" && draft.Status != "pending" {
			counts.Skipped++
			continue
		}
		confidence := draft.Confidence
		if confidence < 0 {
			confidence = 0
		}
		if confidence > 1 {
			confidence = 1
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO drafts (source, status, raw_text, confidence, attachment_id, created_at) VALUES (?, 'pending', ?, ?, NULL, ?)`,
			draft.Source, draft.RawText, confidence, now)
		if err != nil {
			return counts, err
		}
		draftID, _ := res.LastInsertId()
		rowCount := 0
		for i, row := range draft.Rows {
			date, ok := parseDateStrict(row.Date)
			if !ok || row.Amount < 0 || row.Amount > maxAmount {
				continue
			}
			direction := row.Direction
			if !validDirection(direction) {
				direction = "out"
			}
			var categoryID *int64
			if row.CategoryID != nil {
				if id := categoryMap[*row.CategoryID]; id != 0 {
					categoryID = &id
				}
			}
			if categoryID == nil && row.Category != nil {
				id, err := ensureCategory(0, row.Category.Name, row.Category.Kind, row.Category.Group)
				if err != nil {
					return counts, err
				}
				categoryID = &id
			}
			if categoryID == nil {
				id, err := ensureCategory(0, "Etc", "expense", "Other")
				if err != nil {
					return counts, err
				}
				categoryID = &id
			}
			var accountID *int64
			if row.AccountID != nil {
				if id := accountMap[*row.AccountID]; id != 0 {
					accountID = &id
				}
			}
			selected := 1
			if !row.Selected {
				selected = 0
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO draft_rows (draft_id, date, description, amount, direction, category_id, account_id, confidence, selected, sort_order)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				draftID, date, row.Description, row.Amount, direction, categoryID, accountID, row.Confidence, selected, i); err != nil {
				return counts, err
			}
			rowCount++
		}
		if rowCount == 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM drafts WHERE id = ?`, draftID); err != nil {
				return counts, err
			}
			counts.Skipped++
			continue
		}
		counts.Drafts++
	}

	batch := "import-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO import_batches (batch_id, source, row_count, created_at) VALUES (?, 'json', ?, ?)`,
		batch, counts.Transactions, now); err != nil {
		return counts, err
	}
	if err := tx.Commit(); err != nil {
		return counts, err
	}
	return counts, nil
}

func (a *App) handleBackup(w http.ResponseWriter, r *http.Request) {
	tmp, err := os.CreateTemp("", "wallt-backup-*.db")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	tmpPath := tmp.Name()
	tmp.Close()
	_ = os.Remove(tmpPath)
	defer os.Remove(tmpPath)
	if _, err := a.db.ExecContext(r.Context(), `VACUUM INTO ?`, tmpPath); err != nil {
		a.serverError(w, r, err)
		return
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		a.serverError(w, r, err)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_ = a.db.SetMeta(r.Context(), "last_backup_at", now)
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	w.Header().Set("Content-Disposition", `attachment; filename="wallt-backup-`+a.now().Format("20060102-150405")+`.db"`)
	http.ServeContent(w, r, filepath.Base(tmpPath), info.ModTime(), f)
	f.Close()
}

func (a *App) handleStats(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	transactions, err := a.db.Count(ctx, "transactions")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	accounts, err := a.db.Count(ctx, "accounts")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	categories, err := a.db.Count(ctx, "categories")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var dbBytes int64
	if info, err := os.Stat(a.db.Path); err == nil {
		dbBytes = info.Size()
	}
	lastBackup, err := a.db.Meta(ctx, "last_backup_at")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transactions":   transactions,
		"accounts":       accounts,
		"categories":     categories,
		"db_bytes":       dbBytes,
		"last_backup_at": lastBackup,
	})
}
