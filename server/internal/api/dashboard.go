package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"wallt/server/internal/store"
)

type dashboardSummary struct {
	Income      int64 `json:"income"`
	Expense     int64 `json:"expense"`
	Bills       int64 `json:"bills"`
	Saving      int64 `json:"saving"`
	Net         int64 `json:"net"`
	BudgetTotal int64 `json:"budget_total"`
	SpentTotal  int64 `json:"spent_total"`
	Remaining   int64 `json:"remaining"`
	SafeToSpend int64 `json:"safe_to_spend"`
}

type dashboardCategory struct {
	CategoryID int64  `json:"category_id"`
	Name       string `json:"name"`
	Group      string `json:"group"`
	Color      string `json:"color"`
	Budget     int64  `json:"budget"`
	Spent      int64  `json:"spent"`
	Remaining  int64  `json:"remaining"`
	Pct        int64  `json:"pct"`
}

type dashboardDaily struct {
	Date    string `json:"date"`
	Expense int64  `json:"expense"`
	Income  int64  `json:"income"`
}

type dashboardWeekly struct {
	Week      int    `json:"week"`
	Label     string `json:"label"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Expense   int64  `json:"expense"`
}

type dashboardResponse struct {
	Month      string              `json:"month"`
	Summary    dashboardSummary    `json:"summary"`
	Categories []dashboardCategory `json:"categories"`
	Daily      []dashboardDaily    `json:"daily"`
	Weekly     []dashboardWeekly   `json:"weekly"`
	Accounts   []store.Account     `json:"accounts"`
	Bills      []store.Bill        `json:"bills"`
	Recent     []store.Transaction `json:"recent"`
	Insights   []string            `json:"insights"`
}

func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	month := strings.TrimSpace(q.Get("month"))
	if month == "" {
		month = a.currentMonth()
	}
	month, ok := parseMonthStrict(month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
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
	data, err := a.buildDashboard(r, month, accountID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (a *App) buildDashboard(r *http.Request, month string, accountID *int64) (dashboardResponse, error) {
	return a.dashboardData(r.Context(), month, accountID)
}

func (a *App) dashboardData(ctx context.Context, month string, accountID *int64) (dashboardResponse, error) {
	start, end := monthBounds(month, a.cfg.Location)
	accountClause := ""
	accountArgs := []any{}
	if accountID != nil {
		accountClause = ` AND (account_id = ? OR to_account_id = ?)`
		accountArgs = append(accountArgs, *accountID, *accountID)
	}

	resp := dashboardResponse{
		Month:      month,
		Categories: []dashboardCategory{},
		Daily:      []dashboardDaily{},
		Weekly:     []dashboardWeekly{},
		Accounts:   []store.Account{},
		Bills:      []store.Bill{},
		Recent:     []store.Transaction{},
		Insights:   []string{},
	}

	args := []any{start, end}
	args = append(args, accountArgs...)
	err := a.db.QueryRowContext(ctx,
		`SELECT
		 COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'bill' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'saving' THEN amount ELSE 0 END), 0)
		 FROM transactions WHERE date >= ? AND date <= ?`+accountClause, args...).
		Scan(&resp.Summary.Income, &resp.Summary.Expense, &resp.Summary.Bills, &resp.Summary.Saving)
	if err != nil {
		return resp, err
	}

	accounts, err := a.db.ListAccountsFlow(ctx, month)
	if err != nil {
		return resp, err
	}
	resp.Accounts = accounts

	_, budgetBasis := a.budgetBasis(ctx, month, 0)
	budgets, err := a.db.ListBudgets(ctx, month, budgetBasis)
	if err != nil {
		return resp, err
	}
	budgetByCategory := map[int64]int64{}
	for _, b := range budgets {
		budgetByCategory[b.CategoryID] = b.Amount
		resp.Summary.BudgetTotal += b.Amount
	}

	spentByCategory := map[int64]int64{}
	spendArgs := []any{start, end}
	spendArgs = append(spendArgs, accountArgs...)
	rows, err := a.db.QueryContext(ctx,
		`SELECT category_id, SUM(amount) FROM transactions
		 WHERE date >= ? AND date <= ? AND type IN ('expense','bill') AND category_id IS NOT NULL`+accountClause+
			` GROUP BY category_id`, spendArgs...)
	if err != nil {
		return resp, err
	}
	for rows.Next() {
		var categoryID, amount int64
		if err := rows.Scan(&categoryID, &amount); err != nil {
			rows.Close()
			return resp, err
		}
		spentByCategory[categoryID] = amount
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return resp, err
	}

	categoryMap, err := categoryMapForDashboard(ctx, a, "")
	if err != nil {
		return resp, err
	}
	categoryIDs := map[int64]bool{}
	for id := range budgetByCategory {
		categoryIDs[id] = true
	}
	for id, amount := range spentByCategory {
		if amount > 0 {
			categoryIDs[id] = true
		}
	}
	for id := range categoryIDs {
		budget := budgetByCategory[id]
		spent := spentByCategory[id]
		cat, exists := categoryMap[id]
		if !exists {
			continue
		}
		pct := int64(0)
		if budget > 0 {
			pct = spent * 100 / budget
			resp.Summary.SpentTotal += spent
		}
		resp.Categories = append(resp.Categories, dashboardCategory{
			CategoryID: id,
			Name:       cat.Name,
			Group:      cat.Group,
			Color:      cat.Color,
			Budget:     budget,
			Spent:      spent,
			Remaining:  budget - spent,
			Pct:        pct,
		})
	}
	sort.Slice(resp.Categories, func(i, j int) bool {
		if resp.Categories[i].Group != resp.Categories[j].Group {
			return resp.Categories[i].Group < resp.Categories[j].Group
		}
		return resp.Categories[i].Name < resp.Categories[j].Name
	})
	resp.Summary.Remaining = resp.Summary.BudgetTotal - resp.Summary.SpentTotal

	bills, err := a.db.ListBills(ctx, month, accountID, a.now())
	if err != nil {
		return resp, err
	}
	unpaidBills := int64(0)
	for _, bill := range bills {
		if !bill.Active {
			continue
		}
		resp.Bills = append(resp.Bills, bill)
		if bill.Status != "paid" {
			unpaidBills += bill.Amount
		}
	}

	allocRules, err := a.db.ListAllocationRules(ctx)
	if err != nil {
		return resp, err
	}
	activeRules := make([]store.AllocationRule, 0, len(allocRules))
	for _, rule := range allocRules {
		if rule.Active {
			activeRules = append(activeRules, rule)
		}
	}
	savingLines, _ := computeAllocation(resp.Summary.Income, activeRules)
	var savingsTarget int64
	for _, line := range savingLines {
		savingsTarget += line.Amount
	}

	dailyRows, err := a.db.QueryContext(ctx,
		`SELECT date,
		 COALESCE(SUM(CASE WHEN type IN ('expense','bill') THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0)
		 FROM transactions WHERE date >= ? AND date <= ?`+accountClause+` GROUP BY date ORDER BY date`,
		args...)
	if err != nil {
		return resp, err
	}
	dailyMap := map[string][2]int64{}
	for dailyRows.Next() {
		var date string
		var expense, income int64
		if err := dailyRows.Scan(&date, &expense, &income); err != nil {
			dailyRows.Close()
			return resp, err
		}
		dailyMap[date] = [2]int64{expense, income}
	}
	dailyRows.Close()
	if err := dailyRows.Err(); err != nil {
		return resp, err
	}
	monthTime, _ := time.ParseInLocation("2006-01", month, a.cfg.Location)
	lastDay := time.Date(monthTime.Year(), monthTime.Month()+1, 0, 0, 0, 0, 0, a.cfg.Location).Day()
	for day := 1; day <= lastDay; day++ {
		date := time.Date(monthTime.Year(), monthTime.Month(), day, 0, 0, 0, 0, a.cfg.Location).Format("2006-01-02")
		vals := dailyMap[date]
		resp.Daily = append(resp.Daily, dashboardDaily{Date: date, Expense: vals[0], Income: vals[1]})
	}
	weekDefs := []struct{ start, end int }{{1, 7}, {8, 14}, {15, 21}, {22, 28}, {29, lastDay}}
	for i, w := range weekDefs {
		if w.start > lastDay {
			break
		}
		if w.end > lastDay {
			w.end = lastDay
		}
		var expense int64
		for _, d := range resp.Daily {
			day, _ := strconv.Atoi(d.Date[8:10])
			if day >= w.start && day <= w.end {
				expense += d.Expense
			}
		}
		resp.Weekly = append(resp.Weekly, dashboardWeekly{
			Week:      i + 1,
			Label:     fmt.Sprintf("%d-%d", w.start, w.end),
			StartDate: time.Date(monthTime.Year(), monthTime.Month(), w.start, 0, 0, 0, 0, a.cfg.Location).Format("2006-01-02"),
			EndDate:   time.Date(monthTime.Year(), monthTime.Month(), w.end, 0, 0, 0, 0, a.cfg.Location).Format("2006-01-02"),
			Expense:   expense,
		})
	}

	recent, _, err := a.db.ListTransactions(ctx, store.TransactionFilter{
		From: start, To: end, AccountID: accountID, Limit: 10,
	})
	if err != nil {
		return resp, err
	}
	resp.Recent = recent

	resp.Summary.Net = resp.Summary.Income - resp.Summary.Expense - resp.Summary.Bills - resp.Summary.Saving
	resp.Summary.SafeToSpend = resp.Summary.Income - unpaidBills - savingsTarget -
		resp.Summary.Expense - resp.Summary.Bills - resp.Summary.Saving

	for _, cat := range resp.Categories {
		if cat.Budget > 0 && cat.Pct >= 80 {
			resp.Insights = append(resp.Insights, fmt.Sprintf("%s sudah %d%% dari budget", cat.Name, cat.Pct))
		}
	}
	if len(resp.Categories) == 0 && resp.Summary.Expense == 0 {
		resp.Insights = append(resp.Insights, "Belum ada pengeluaran bulan ini")
	}
	unpaidCount := 0
	for _, bill := range resp.Bills {
		if bill.Status != "paid" {
			unpaidCount++
		}
	}
	if unpaidCount > 0 {
		resp.Insights = append(resp.Insights, fmt.Sprintf("%d tagihan belum dibayar", unpaidCount))
	}
	if resp.Summary.SafeToSpend > 0 {
		resp.Insights = append(resp.Insights, fmt.Sprintf("Aman dibelanjakan: Rp %s", formatRupiah(resp.Summary.SafeToSpend)))
	}
	return resp, nil
}

func monthBounds(month string, loc *time.Location) (string, string) {
	t, _ := time.ParseInLocation("2006-01", month, loc)
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, -1)
	return start.Format("2006-01-02"), end.Format("2006-01-02")
}

func categoryMapForDashboard(ctx context.Context, a *App, kind string) (map[int64]store.Category, error) {
	cats, err := a.db.ListCategories(ctx, kind, true)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]store.Category, len(cats))
	for _, c := range cats {
		out[c.ID] = c
	}
	return out, nil
}

func formatRupiah(v int64) string {
	negative := v < 0
	if negative {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := strings.Join(parts, ".")
	if negative {
		out = "-" + out
	}
	return out
}
