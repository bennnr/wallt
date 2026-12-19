package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"wallt/server/internal/ask"
	"wallt/server/internal/llm"
	"wallt/server/internal/store"
)

const (
	maxAskRunes        = 500
	maxAskInputRunes   = 1000
	maxAskHistoryTurns = 6
	maxAskTurnRunes    = 400
	askLLMTimeoutCap   = 20 * time.Second
	maxChronoGroups    = 40
)

type askRequest struct {
	Text    string     `json:"text"`
	History []ask.Turn `json:"history"`
	Force   bool       `json:"force"`
}

type askAnswer struct {
	Kind    string `json:"kind"`
	Answer  string `json:"answer"`
	UsedLLM bool   `json:"used_llm"`
}

func (a *App) handleBotAsk(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	a.serveAsk(w, r)
}

func (a *App) handleAsk(w http.ResponseWriter, r *http.Request) {
	a.serveAsk(w, r)
}

func (a *App) serveAsk(w http.ResponseWriter, r *http.Request) {
	var req askRequest
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large", "")
			return
		}
		validationError(w, err.Error(), "")
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		validationError(w, "text is required", "text")
		return
	}
	if utf8.RuneCountInString(text) > maxAskInputRunes {
		writeJSON(w, http.StatusOK, map[string]string{"kind": "not_question"})
		return
	}
	text = truncateRunes(text, maxAskRunes)
	history := sanitizeHistory(req.History)
	if !a.isQuestion(r.Context(), text, req.Force) {
		writeJSON(w, http.StatusOK, map[string]string{"kind": "not_question"})
		return
	}
	answer, usedLLM, err := a.answerQuestion(r.Context(), text, history)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, askAnswer{Kind: "answer", Answer: answer, UsedLLM: usedLLM})
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}

func sanitizeHistory(in []ask.Turn) []ask.Turn {
	out := make([]ask.Turn, 0, len(in))
	for _, turn := range in {
		role := strings.ToLower(strings.TrimSpace(turn.Role))
		if role != "user" && role != "assistant" {
			continue
		}
		text := strings.TrimSpace(turn.Text)
		if text == "" {
			continue
		}
		out = append(out, ask.Turn{Role: role, Text: truncateRunes(text, maxAskTurnRunes)})
	}
	if len(out) > maxAskHistoryTurns {
		out = out[len(out)-maxAskHistoryTurns:]
	}
	return out
}

func (a *App) llmContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := a.cfg.LLMTimeout
	if timeout <= 0 || timeout > askLLMTimeoutCap {
		timeout = askLLMTimeoutCap
	}
	return context.WithTimeout(ctx, timeout)
}

func (a *App) isQuestion(ctx context.Context, text string, force bool) bool {
	if force {
		return true
	}
	switch ask.Classify(text) {
	case ask.IntentQuestion:
		return true
	case ask.IntentTransaction:
		return false
	}
	if !a.llm.Enabled() {
		return false
	}
	llmCtx, cancel := a.llmContext(ctx)
	defer cancel()
	intent, err := a.llm.ClassifyIntent(llmCtx, text)
	if err != nil {
		a.logger.Warn("llm intent classification failed; treating as transaction input", "error", err)
		return false
	}
	return intent == "question"
}

func toChatTurns(history []ask.Turn) []llm.ChatTurn {
	out := make([]llm.ChatTurn, 0, len(history))
	for _, t := range history {
		out = append(out, llm.ChatTurn{Role: t.Role, Text: t.Text})
	}
	return out
}

func (a *App) answerQuestion(ctx context.Context, text string, history []ask.Turn) (string, bool, error) {
	categories, err := a.db.ListCategories(ctx, "", false)
	if err != nil {
		return "", false, err
	}
	accounts, err := a.db.ListAccounts(ctx)
	if err != nil {
		return "", false, err
	}
	actx := ask.Context{Today: a.now(), Categories: uniqueCategoryNames(categories), Accounts: activeAccountNames(accounts)}

	plan, llmHealthy := a.planQuestion(ctx, text, history, actx)
	facts, err := a.computeFacts(ctx, plan, actx, categories, accounts)
	if err != nil {
		return "", false, err
	}
	if llmHealthy && !ask.RowsAnswer(plan.Metric) {
		llmCtx, cancel := a.llmContext(ctx)
		answer, err := a.llm.PhraseAnswer(llmCtx, text, facts, toChatTurns(history))
		cancel()
		if err == nil {
			a.logger.Info("ask answered", "metric", plan.Metric, "type", plan.Type, "used_llm", true)
			return answer, true, nil
		}
		a.logger.Warn("llm answer failed; using template", "error", err)
	}
	a.logger.Info("ask answered", "metric", plan.Metric, "type", plan.Type, "used_llm", false)
	return ask.TemplateAnswer(facts), false, nil
}

func (a *App) planQuestion(ctx context.Context, text string, history []ask.Turn, actx ask.Context) (ask.Plan, bool) {
	if !a.llm.Enabled() {
		return ask.RulePlan(text, history, actx), false
	}
	llmCtx, cancel := a.llmContext(ctx)
	defer cancel()
	content, err := a.llm.PlanQuestion(llmCtx, llm.PlanRequest{
		Question:   text,
		History:    toChatTurns(history),
		Calendar:   askCalendar(actx.Today),
		Timezone:   a.cfg.Location.String(),
		Categories: actx.Categories,
		Accounts:   actx.Accounts,
	})
	if err != nil {
		a.logger.Warn("llm plan failed; using rule planner", "error", err)
		return ask.RulePlan(text, history, actx), false
	}
	obj, err := llm.ExtractJSONObject(content)
	if err == nil {
		var plan ask.Plan
		if plan, err = ask.ParsePlan([]byte(obj)); err == nil {
			plan = ask.AnchorDates(plan, text, history, actx)
			if plan, err = plan.Normalize(actx); err == nil {
				return plan, true
			}
		}
	}
	a.logger.Warn("llm plan invalid; using rule planner", "error", err)
	return ask.RulePlan(text, history, actx), true
}

func askCalendar(now time.Time) map[string]string {
	span := func(r ask.DateRange) string { return r.FromString() + ".." + r.ToString() }
	days := func(r ask.DateRange) string {
		parts := make([]string, 0, 7)
		for d := r.From; !d.After(r.To); d = d.AddDate(0, 0, 1) {
			parts = append(parts, ask.WeekdayName(d)+" "+d.Format(ask.DateLayout))
		}
		return strings.Join(parts, ", ")
	}
	week := ask.WeekOf(now)
	lastWeek := ask.PreviousPeriod(week)
	month := ask.MonthOf(now)
	return map[string]string{
		"today":          now.Format("2006-01-02") + " (" + ask.WeekdayName(now) + "/" + now.Weekday().String() + ")",
		"yesterday":      now.AddDate(0, 0, -1).Format(ask.DateLayout),
		"this_week":      span(week),
		"this_week_days": days(week),
		"last_week":      span(lastWeek),
		"last_week_days": days(lastWeek),
		"this_month":     span(month),
		"last_month":     span(ask.PreviousPeriod(month)),
		"this_year":      span(ask.YearOf(now)),
		"last_year":      span(ask.YearOf(now.AddDate(-1, 0, 0))),
	}
}

func uniqueCategoryNames(categories []store.Category) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(categories))
	for _, c := range categories {
		key := strings.ToLower(c.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c.Name)
	}
	return out
}

func activeAccountNames(accounts []store.Account) []string {
	out := make([]string, 0, len(accounts))
	for _, acc := range accounts {
		if !acc.Archived {
			out = append(out, acc.Name)
		}
	}
	return out
}

func txTypesFor(typ string) []string {
	switch typ {
	case ask.TypeExpense:
		return []string{"expense", "bill"}
	case ask.TypeIncome:
		return []string{"income"}
	case ask.TypeSaving:
		return []string{"saving"}
	case ask.TypeBill:
		return []string{"bill"}
	default:
		return nil
	}
}

func (a *App) computeFacts(ctx context.Context, p ask.Plan, actx ask.Context, categories []store.Category, accounts []store.Account) (ask.Facts, error) {
	today := ask.StartOfDay(actx.Today)
	loc := today.Location()
	from, _ := ask.ParseDate(p.From, loc)
	to, _ := ask.ParseDate(p.To, loc)
	main := ask.DateRange{From: from, To: to}

	f := ask.Facts{
		Today:  today.Format(ask.DateLayout),
		Metric: p.Metric,
		Type:   p.Type,
		Period: &ask.Period{From: p.From, To: p.To, Label: ask.DescribePeriod(p.From, p.To, today), Days: main.Days()},
	}
	q := store.TxQuery{From: p.From, To: p.To, Types: txTypesFor(p.Type), Query: p.Q, MinAmount: p.MinAmount, MaxAmount: p.MaxAmount}
	if p.Category != "" {
		for _, c := range categories {
			if strings.EqualFold(c.Name, p.Category) {
				q.CategoryIDs = append(q.CategoryIDs, c.ID)
			}
		}
	}
	var accountID *int64
	if p.Account != "" {
		for _, acc := range accounts {
			if strings.EqualFold(acc.Name, p.Account) {
				id := acc.ID
				accountID = &id
				break
			}
		}
	}
	q.AccountID = accountID
	if p.Category != "" || p.Account != "" || p.Q != "" || p.MinAmount > 0 || p.MaxAmount > 0 {
		f.Filters = &ask.Filters{Category: p.Category, Account: p.Account, Search: p.Q, MinAmount: ask.Money(p.MinAmount), MaxAmount: ask.Money(p.MaxAmount)}
	}

	var err error
	switch p.Metric {
	case ask.MetricSum:
		if p.Type == ask.TypeAll {
			totals, err := a.periodTotals(ctx, q)
			if err != nil {
				return f, err
			}
			f.Totals = &totals
			spendQ := q
			spendQ.Types = txTypesFor(ask.TypeExpense)
			if f.Groups, err = a.groups(ctx, spendQ, ask.GroupCategory, "amount_desc", 3, 0); err != nil {
				return f, err
			}
			break
		}
		f.Result, err = a.result(ctx, q, p.Type)
	case ask.MetricCount:
		f.Result, err = a.result(ctx, q, p.Type)
	case ask.MetricAveragePerDay:
		end := main.To
		if !main.From.After(today) && end.After(today) {
			end = today
		}
		avgQ := q
		avgQ.To = end.Format(ask.DateLayout)
		if f.Result, err = a.result(ctx, avgQ, p.Type); err != nil {
			return f, err
		}
		days := ask.DateRange{From: main.From, To: end}.Days()
		if days < 1 {
			days = 1
		}
		f.Average = &ask.Average{PerDay: ask.Money(roundDiv(int64(f.Result.Total), int64(days))), Days: days}
	case ask.MetricAveragePerTransaction:
		if f.Result, err = a.result(ctx, q, p.Type); err != nil {
			return f, err
		}
		f.Average = &ask.Average{PerTransaction: ask.Money(roundDiv(int64(f.Result.Total), f.Result.Count))}
	case ask.MetricMax, ask.MetricMin:
		if f.Result, err = a.result(ctx, q, p.Type); err != nil {
			return f, err
		}
		order := "amount_desc"
		if p.Metric == ask.MetricMin {
			order = "amount_asc"
		}
		if p.GroupBy != ask.GroupNone {
			f.GroupBy = p.GroupBy
			f.Groups, err = a.groups(ctx, q, p.GroupBy, order, p.Limit, int64(f.Result.Total))
			break
		}
		f.Transactions, err = a.briefs(ctx, q, order, p.Limit)
	case ask.MetricList:
		if f.Result, err = a.result(ctx, q, p.Type); err != nil {
			return f, err
		}
		if p.Type == ask.TypeAll {
			totals, err := a.periodTotals(ctx, q)
			if err != nil {
				return f, err
			}
			f.Totals = &totals
		}
		f.Transactions, err = a.briefs(ctx, q, "date_desc", p.Limit)
	case ask.MetricBreakdown:
		if f.Result, err = a.result(ctx, q, p.Type); err != nil {
			return f, err
		}
		f.GroupBy = p.GroupBy
		if p.GroupBy == ask.GroupCategory || p.GroupBy == ask.GroupAccount {
			f.Groups, err = a.groups(ctx, q, p.GroupBy, "amount_desc", p.Limit, int64(f.Result.Total))
			break
		}
		f.Groups, err = a.groups(ctx, q, p.GroupBy, "key_desc", maxChronoGroups, int64(f.Result.Total))
		for i, j := 0, len(f.Groups)-1; i < j; i, j = i+1, j-1 {
			f.Groups[i], f.Groups[j] = f.Groups[j], f.Groups[i]
		}
	case ask.MetricCompare:
		f.Compare, err = a.compare(ctx, q, p, today)
	case ask.MetricBalance:
		f.Balances = balancesFact(accounts, accountID)
	case ask.MetricBills:
		f.Bills, err = a.billsFact(ctx, p.From[:7], accountID)
	case ask.MetricBudgets:
		f.Budgets, err = a.budgetsFact(ctx, p.From[:7], p.Category)
	case ask.MetricSafeToSpend:
		f.SafeToSpend, err = a.safeToSpendFact(ctx, p.From[:7], accountID, today)
	}
	if err != nil {
		return f, err
	}
	if f.Baseline, err = a.baseline(ctx, today); err != nil {
		return f, err
	}
	return f, nil
}

func roundDiv(total, n int64) int64 {
	if n <= 0 {
		return 0
	}
	if total < 0 {
		return -((-total + n/2) / n)
	}
	return (total + n/2) / n
}

func (a *App) result(ctx context.Context, q store.TxQuery, typ string) (*ask.Result, error) {
	stats, err := a.db.TransactionStats(ctx, q)
	if err != nil {
		return nil, err
	}
	r := &ask.Result{Total: ask.Money(stats.Sum), Count: stats.Count}
	if typ == ask.TypeExpense {
		totals, err := a.db.TypeTotals(ctx, q)
		if err != nil {
			return nil, err
		}
		r.Split = &ask.Split{
			DailyExpense:      ask.Money(totals.Expense),
			DailyExpenseCount: totals.ExpenseCount,
			Bills:             ask.Money(totals.Bills),
			BillsCount:        totals.BillsCount,
		}
	}
	return r, nil
}

func (a *App) periodTotals(ctx context.Context, q store.TxQuery) (ask.PeriodTotals, error) {
	t, err := a.db.TypeTotals(ctx, q)
	if err != nil {
		return ask.PeriodTotals{}, err
	}
	return ask.PeriodTotals{
		From:     q.From,
		To:       q.To,
		Income:   ask.Money(t.Income),
		Spending: ask.Money(t.Spending()),
		Expense:  ask.Money(t.Expense),
		Bills:    ask.Money(t.Bills),
		Saving:   ask.Money(t.Saving),
		Net:      ask.Money(t.Net()),
		Count:    t.Count(),
	}, nil
}

func (a *App) groups(ctx context.Context, q store.TxQuery, groupBy, order string, limit int, total int64) ([]ask.Group, error) {
	rows, err := a.db.GroupTransactions(ctx, q, groupBy, order, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ask.Group, 0, len(rows))
	for _, g := range rows {
		label := g.Label
		if groupBy == ask.GroupDay || groupBy == ask.GroupWeek || groupBy == ask.GroupMonth {
			label = ask.GroupLabel(groupBy, g.Key)
		}
		out = append(out, ask.Group{Key: g.Key, Label: label, Amount: ask.Money(g.Amount), Count: g.Count, Share: ask.Pct(g.Amount, total)})
	}
	return out, nil
}

func (a *App) briefs(ctx context.Context, q store.TxQuery, order string, limit int) ([]ask.Tx, error) {
	rows, err := a.db.TransactionBriefs(ctx, q, order, limit)
	if err != nil {
		return nil, err
	}
	out := make([]ask.Tx, 0, len(rows))
	for _, t := range rows {
		out = append(out, ask.Tx{
			Date:     t.Date,
			Type:     t.Type,
			Amount:   ask.Money(t.Amount),
			Category: t.Category,
			Account:  t.Account,
			Note:     truncateRunes(strings.TrimSpace(t.Note), 80),
			Merchant: truncateRunes(strings.TrimSpace(t.Merchant), 40),
		})
	}
	return out, nil
}

func (a *App) periodResult(ctx context.Context, q store.TxQuery, typ string, r ask.DateRange, today time.Time) (ask.PeriodResult, error) {
	q.From, q.To = r.FromString(), r.ToString()
	res, err := a.result(ctx, q, typ)
	if err != nil {
		return ask.PeriodResult{}, err
	}
	return ask.PeriodResult{
		From:  q.From,
		To:    q.To,
		Label: ask.DescribePeriod(q.From, q.To, today),
		Total: res.Total,
		Count: res.Count,
		Split: res.Split,
	}, nil
}

func (a *App) compare(ctx context.Context, q store.TxQuery, p ask.Plan, today time.Time) (*ask.Comparison, error) {
	loc := today.Location()
	from, _ := ask.ParseDate(p.From, loc)
	to, _ := ask.ParseDate(p.To, loc)
	cFrom, _ := ask.ParseDate(p.CompareFrom, loc)
	cTo, _ := ask.ParseDate(p.CompareTo, loc)
	current := ask.DateRange{From: from, To: to}
	previous := ask.DateRange{From: cFrom, To: cTo}

	cur, err := a.periodResult(ctx, q, p.Type, current, today)
	if err != nil {
		return nil, err
	}
	prev, err := a.periodResult(ctx, q, p.Type, previous, today)
	if err != nil {
		return nil, err
	}
	c := &ask.Comparison{
		Current:    cur,
		Previous:   prev,
		Difference: cur.Total - prev.Total,
		ChangePct:  ask.ChangePct(int64(cur.Total), int64(prev.Total)),
	}
	if !from.After(today) && to.After(today) && previous.To.Before(from) {
		c.CurrentInProgress = true
		elapsed := ask.DateRange{From: from, To: today}.Days()
		end := cFrom.AddDate(0, 0, elapsed-1)
		if end.After(cTo) {
			end = cTo
		}
		toDate, err := a.periodResult(ctx, q, p.Type, ask.DateRange{From: cFrom, To: end}, today)
		if err != nil {
			return nil, err
		}
		c.PreviousToDate = &toDate
	}
	return c, nil
}

func balancesFact(accounts []store.Account, accountID *int64) *ask.Balances {
	out := &ask.Balances{Accounts: []ask.AccountBalance{}}
	for _, acc := range accounts {
		if acc.Archived || (accountID != nil && acc.ID != *accountID) {
			continue
		}
		out.Accounts = append(out.Accounts, ask.AccountBalance{Name: acc.Name, Type: acc.Type, Balance: ask.Money(acc.Balance)})
		out.Total += ask.Money(acc.Balance)
	}
	return out
}

var billStatusRank = map[string]int{"overdue": 0, "due": 1, "unpaid": 2, "paid": 3}

func (a *App) billsFact(ctx context.Context, month string, accountID *int64) (*ask.Bills, error) {
	bills, err := a.db.ListBills(ctx, month, accountID, a.now())
	if err != nil {
		return nil, err
	}
	out := &ask.Bills{Month: month, Items: []ask.BillItem{}}
	for _, b := range bills {
		if !b.Active {
			continue
		}
		out.Active++
		out.Total += ask.Money(b.Amount)
		switch b.Status {
		case "paid":
			out.PaidCount++
			out.PaidTotal += ask.Money(b.Amount)
		case "overdue":
			out.OverdueCount++
			fallthrough
		default:
			out.UnpaidCount++
			out.UnpaidTotal += ask.Money(b.Amount)
		}
		out.Items = append(out.Items, ask.BillItem{Name: b.Name, Amount: ask.Money(b.Amount), DueDay: b.DueDay, Status: b.Status})
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		if billStatusRank[out.Items[i].Status] != billStatusRank[out.Items[j].Status] {
			return billStatusRank[out.Items[i].Status] < billStatusRank[out.Items[j].Status]
		}
		return out.Items[i].DueDay < out.Items[j].DueDay
	})
	if len(out.Items) > ask.MaxLimit {
		out.Items = out.Items[:ask.MaxLimit]
	}
	return out, nil
}

func (a *App) budgetsFact(ctx context.Context, month, category string) (*ask.Budgets, error) {
	_, basis := a.budgetBasis(ctx, month, 0)
	budgets, err := a.db.ListBudgets(ctx, month, basis)
	if err != nil {
		return nil, err
	}
	names, err := categoryMapForDashboard(ctx, a, "")
	if err != nil {
		return nil, err
	}
	out := &ask.Budgets{Month: month, Items: []ask.BudgetItem{}}
	for _, b := range budgets {
		name := names[b.CategoryID].Name
		if category != "" && !strings.EqualFold(name, category) {
			continue
		}
		if b.Amount == 0 && b.Spent == 0 {
			continue
		}
		out.Budget += ask.Money(b.Amount)
		out.Spent += ask.Money(b.Spent)
		out.Items = append(out.Items, ask.BudgetItem{
			Category:  name,
			Budget:    ask.Money(b.Amount),
			Spent:     ask.Money(b.Spent),
			Remaining: ask.Money(b.Amount - b.Spent),
			Pct:       ask.Pct(b.Spent, b.Amount),
		})
	}
	out.Remaining = out.Budget - out.Spent
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Pct > out.Items[j].Pct })
	if len(out.Items) > ask.MaxLimit {
		out.Items = out.Items[:ask.MaxLimit]
	}
	return out, nil
}

func (a *App) safeToSpendFact(ctx context.Context, month string, accountID *int64, today time.Time) (*ask.SafeToSpend, error) {
	dash, err := a.dashboardData(ctx, month, accountID)
	if err != nil {
		return nil, err
	}
	s := dash.Summary
	var unpaid int64
	unpaidCount := 0
	for _, bill := range dash.Bills {
		if bill.Status != "paid" {
			unpaid += bill.Amount
			unpaidCount++
		}
	}
	out := &ask.SafeToSpend{
		Month:            month,
		Income:           ask.Money(s.Income),
		Spending:         ask.Money(s.Expense + s.Bills),
		DailyExpense:     ask.Money(s.Expense),
		BillsPaid:        ask.Money(s.Bills),
		Saving:           ask.Money(s.Saving),
		Remaining:        ask.Money(s.Net),
		UnpaidBills:      ask.Money(unpaid),
		UnpaidBillsCount: unpaidCount,
		SavingsTarget:    ask.Money(s.Net - unpaid - s.SafeToSpend),
		SafeToSpend:      ask.Money(s.SafeToSpend),
		BudgetTotal:      ask.Money(s.BudgetTotal),
		BudgetSpent:      ask.Money(s.SpentTotal),
		BudgetRemaining:  ask.Money(s.Remaining),
	}
	if month == today.Format("2006-01") {
		out.DaysLeft = ask.MonthOf(today).To.Day() - today.Day() + 1
		if s.SafeToSpend > 0 {
			out.SafePerDay = ask.Money(roundDiv(s.SafeToSpend, int64(out.DaysLeft)))
		}
	}
	return out, nil
}

func (a *App) baseline(ctx context.Context, today time.Time) (ask.Baseline, error) {
	var b ask.Baseline
	var err error
	day := ask.DayOf(today)
	week := ask.WeekOf(today)
	month := ask.MonthOf(today)
	if b.Today, err = a.periodTotals(ctx, store.TxQuery{From: day.FromString(), To: day.ToString()}); err != nil {
		return b, err
	}
	if b.ThisWeek, err = a.periodTotals(ctx, store.TxQuery{From: week.FromString(), To: week.ToString()}); err != nil {
		return b, err
	}
	b.ThisMonth, err = a.periodTotals(ctx, store.TxQuery{From: month.FromString(), To: month.ToString()})
	return b, err
}
