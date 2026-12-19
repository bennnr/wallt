package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type reviewCategory struct {
	ID     int64            `json:"category_id"`
	Name   string           `json:"name"`
	Group  string           `json:"group"`
	Color  string           `json:"color"`
	Total  int64            `json:"total"`
	Months map[string]int64 `json:"months"`
}

type reviewMonth struct {
	Month            string              `json:"month"`
	Label            string              `json:"label"`
	Income           int64               `json:"income"`
	Expense          int64               `json:"expense"`
	Bills            int64               `json:"bills"`
	Saving           int64               `json:"saving"`
	Net              int64               `json:"net"`
	Outflow          int64               `json:"outflow"`
	SavingsRate      float64             `json:"savings_rate"`
	BudgetTotal      int64               `json:"budget_total"`
	SpentTotal       int64               `json:"spent_total"`
	TransactionCnt   int64               `json:"transaction_count"`
	BillsPaid        int                 `json:"bills_paid"`
	BillsOutstanding int                 `json:"bills_outstanding"`
	Groups           map[string]int64    `json:"groups"`
	TopCategory      string              `json:"top_category"`
	TopAmount        int64               `json:"top_amount"`
	Categories       []dashboardCategory `json:"categories"`
}

type reviewTotals struct {
	Income         int64   `json:"income"`
	Expense        int64   `json:"expense"`
	Bills          int64   `json:"bills"`
	Saving         int64   `json:"saving"`
	Net            int64   `json:"net"`
	Outflow        int64   `json:"outflow"`
	AverageNet     int64   `json:"average_net"`
	AverageOutflow int64   `json:"average_outflow"`
	SavingsRate    float64 `json:"savings_rate"`
	Months         int     `json:"months"`
	SurplusMonths  int     `json:"surplus_months"`
	DeficitMonths  int     `json:"deficit_months"`
	BestMonth      string  `json:"best_month"`
	BestNet        int64   `json:"best_net"`
	WorstMonth     string  `json:"worst_month"`
	WorstNet       int64   `json:"worst_net"`
}

type reviewResponse struct {
	Year       string           `json:"year"`
	Months     []reviewMonth    `json:"months"`
	Totals     reviewTotals     `json:"totals"`
	Categories []reviewCategory `json:"categories"`
	Insights   []string         `json:"insights"`
}

func (a *App) handleReview(w http.ResponseWriter, r *http.Request) {
	year := strings.TrimSpace(r.URL.Query().Get("year"))
	if year == "" {
		year = time.Now().In(a.cfg.Location).Format("2006")
	}
	if len(year) != 4 {
		validationError(w, "year must be YYYY", "year")
		return
	}
	if _, err := strconv.Atoi(year); err != nil {
		validationError(w, "year must be YYYY", "year")
		return
	}
	rows, err := a.db.QueryContext(r.Context(),
		`SELECT DISTINCT substr(date, 1, 7) FROM transactions
		 WHERE date >= ? AND date <= ? ORDER BY 1`, year+"-01-01", year+"-12-31")
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	var months []string
	for rows.Next() {
		var month string
		if err := rows.Scan(&month); err != nil {
			rows.Close()
			a.serverError(w, r, err)
			return
		}
		months = append(months, month)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		a.serverError(w, r, err)
		return
	}
	// Include a month that only has budgets configured.
	budgetRows, err := a.db.QueryContext(r.Context(),
		`SELECT DISTINCT month FROM budgets WHERE month >= ? AND month <= ?`, year+"-01", year+"-12")
	if err == nil {
		seen := map[string]bool{}
		for _, month := range months {
			seen[month] = true
		}
		for budgetRows.Next() {
			var month string
			if budgetRows.Scan(&month) == nil && !seen[month] {
				months = append(months, month)
				seen[month] = true
			}
		}
		budgetRows.Close()
	}
	sort.Strings(months)
	if len(months) > 24 {
		months = months[len(months)-24:]
	}

	resp := reviewResponse{
		Year:       year,
		Months:     make([]reviewMonth, 0, len(months)),
		Categories: []reviewCategory{},
		Insights:   []string{},
	}
	categoryTotals := map[string]*reviewCategory{}
	for _, month := range months {
		dashboard, err := a.buildDashboard(r, month, nil)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		var transactionCount int64
		_ = a.db.QueryRowContext(r.Context(),
			`SELECT COUNT(*) FROM transactions WHERE substr(date, 1, 7) = ?`, month).Scan(&transactionCount)
		groups := map[string]int64{}
		var topCategory string
		var topAmount int64
		for _, category := range dashboard.Categories {
			if category.Spent <= 0 {
				continue
			}
			group := category.Group
			if group == "" {
				group = "Other"
			}
			groups[group] += category.Spent
			if category.Spent > topAmount {
				topAmount = category.Spent
				topCategory = category.Name
			}
			entry := categoryTotals[category.Name]
			if entry == nil {
				entry = &reviewCategory{
					ID:     category.CategoryID,
					Name:   category.Name,
					Group:  group,
					Color:  category.Color,
					Months: map[string]int64{},
				}
				categoryTotals[category.Name] = entry
			}
			entry.Total += category.Spent
			entry.Months[month] += category.Spent
		}
		billsPaid := 0
		billsOutstanding := 0
		for _, bill := range dashboard.Bills {
			if bill.Status == "paid" {
				billsPaid++
			} else {
				billsOutstanding++
			}
		}
		net := dashboard.Summary.Net
		outflow := dashboard.Summary.Expense + dashboard.Summary.Bills + dashboard.Summary.Saving
		savingsRate := 0.0
		if dashboard.Summary.Income > 0 {
			savingsRate = float64(dashboard.Summary.Saving) / float64(dashboard.Summary.Income) * 100
		}
		monthTime, _ := time.ParseInLocation("2006-01", month, a.cfg.Location)
		resp.Months = append(resp.Months, reviewMonth{
			Month:            month,
			Label:            monthTime.Format("January 2006"),
			Income:           dashboard.Summary.Income,
			Expense:          dashboard.Summary.Expense,
			Bills:            dashboard.Summary.Bills,
			Saving:           dashboard.Summary.Saving,
			Net:              net,
			Outflow:          outflow,
			SavingsRate:      savingsRate,
			BudgetTotal:      dashboard.Summary.BudgetTotal,
			SpentTotal:       dashboard.Summary.SpentTotal,
			TransactionCnt:   transactionCount,
			BillsPaid:        billsPaid,
			BillsOutstanding: billsOutstanding,
			Groups:           groups,
			TopCategory:      topCategory,
			TopAmount:        topAmount,
			Categories:       dashboard.Categories,
		})
		resp.Totals.Income += dashboard.Summary.Income
		resp.Totals.Expense += dashboard.Summary.Expense
		resp.Totals.Bills += dashboard.Summary.Bills
		resp.Totals.Saving += dashboard.Summary.Saving
		resp.Totals.Net += net
		resp.Totals.Outflow += outflow
		if net >= 0 {
			resp.Totals.SurplusMonths++
		} else {
			resp.Totals.DeficitMonths++
		}
		if resp.Totals.BestMonth == "" || net > resp.Totals.BestNet {
			resp.Totals.BestMonth = month
			resp.Totals.BestNet = net
		}
		if resp.Totals.WorstMonth == "" || net < resp.Totals.WorstNet {
			resp.Totals.WorstMonth = month
			resp.Totals.WorstNet = net
		}
	}
	resp.Totals.Months = len(resp.Months)
	if resp.Totals.Months > 0 {
		resp.Totals.AverageNet = resp.Totals.Net / int64(resp.Totals.Months)
		resp.Totals.AverageOutflow = resp.Totals.Outflow / int64(resp.Totals.Months)
	}
	if resp.Totals.Income > 0 {
		resp.Totals.SavingsRate = float64(resp.Totals.Saving) / float64(resp.Totals.Income) * 100
	}
	for _, category := range categoryTotals {
		resp.Categories = append(resp.Categories, *category)
	}
	sort.Slice(resp.Categories, func(i, j int) bool { return resp.Categories[i].Total > resp.Categories[j].Total })

	if len(resp.Months) > 0 {
		resp.Insights = append(resp.Insights,
			fmt.Sprintf("Rata-rata arus kas %d bulan: %s.", len(resp.Months), formatRupiahID(resp.Totals.AverageNet)),
			fmt.Sprintf("Bulan surplus %d, defisit %d.", resp.Totals.SurplusMonths, resp.Totals.DeficitMonths),
			fmt.Sprintf("Savings rate periode ini %.1f%%.", resp.Totals.SavingsRate),
		)
		if resp.Totals.BestMonth != "" {
			resp.Insights = append(resp.Insights,
				fmt.Sprintf("Bulan terbaik %s (%s), terendah %s (%s).",
					monthLabelID(resp.Totals.BestMonth), formatRupiahID(resp.Totals.BestNet),
					monthLabelID(resp.Totals.WorstMonth), formatRupiahID(resp.Totals.WorstNet)))
		}
		if len(resp.Categories) > 0 {
			resp.Insights = append(resp.Insights,
				fmt.Sprintf("Kategori terbesar: %s (%s).", resp.Categories[0].Name, formatRupiahID(resp.Categories[0].Total)))
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func formatRupiahID(amount int64) string {
	if amount < 0 {
		return "-Rp " + formatRupiah(-amount)
	}
	return "Rp " + formatRupiah(amount)
}

func monthLabelID(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	return t.Format("January 2006")
}
