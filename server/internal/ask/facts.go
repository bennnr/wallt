package ask

import (
	"strconv"
	"strings"
)

type Money int64

func (m Money) String() string {
	v := int64(m)
	negative := v < 0
	var u uint64
	if negative {
		u = uint64(-(v + 1)) + 1
	} else {
		u = uint64(v)
	}
	digits := strconv.FormatUint(u, 10)
	var b strings.Builder
	if negative {
		b.WriteByte('-')
	}
	b.WriteString("Rp")
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(d)
	}
	return b.String()
}

func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Quote(m.String())), nil
}

type Facts struct {
	Today        string        `json:"today"`
	Metric       string        `json:"metric"`
	Type         string        `json:"type"`
	Period       *Period       `json:"period,omitempty"`
	Filters      *Filters      `json:"filters,omitempty"`
	Result       *Result       `json:"result,omitempty"`
	Totals       *PeriodTotals `json:"totals,omitempty"`
	Average      *Average      `json:"average,omitempty"`
	Transactions []Tx          `json:"transactions,omitempty"`
	GroupBy      string        `json:"group_by,omitempty"`
	Groups       []Group       `json:"groups,omitempty"`
	Compare      *Comparison   `json:"compare,omitempty"`
	Balances     *Balances     `json:"balances,omitempty"`
	Bills        *Bills        `json:"bills,omitempty"`
	Budgets      *Budgets      `json:"budgets,omitempty"`
	SafeToSpend  *SafeToSpend  `json:"safe_to_spend,omitempty"`
	Baseline     Baseline      `json:"baseline"`
}

type Period struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Days  int    `json:"days"`
}

type Filters struct {
	Category  string `json:"category,omitempty"`
	Account   string `json:"account,omitempty"`
	Search    string `json:"search,omitempty"`
	MinAmount Money  `json:"min_amount,omitempty"`
	MaxAmount Money  `json:"max_amount,omitempty"`
}

type Split struct {
	DailyExpense      Money `json:"daily_expense"`
	DailyExpenseCount int64 `json:"daily_expense_count"`
	Bills             Money `json:"bills"`
	BillsCount        int64 `json:"bills_count"`
}

type Result struct {
	Total Money  `json:"total"`
	Count int64  `json:"count"`
	Split *Split `json:"split,omitempty"`
}

type PeriodTotals struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Income   Money  `json:"income"`
	Spending Money  `json:"spending"`
	Expense  Money  `json:"daily_expense"`
	Bills    Money  `json:"bills"`
	Saving   Money  `json:"saving"`
	Net      Money  `json:"net"`
	Count    int64  `json:"transactions"`
}

type Average struct {
	PerDay         Money `json:"per_day,omitempty"`
	Days           int   `json:"days,omitempty"`
	PerTransaction Money `json:"per_transaction,omitempty"`
}

type Tx struct {
	Date     string `json:"date"`
	Type     string `json:"type"`
	Amount   Money  `json:"amount"`
	Category string `json:"category,omitempty"`
	Account  string `json:"account,omitempty"`
	Note     string `json:"note,omitempty"`
	Merchant string `json:"merchant,omitempty"`
}

type Group struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Amount Money  `json:"amount"`
	Count  int64  `json:"count"`
	Share  int64  `json:"share_pct"`
}

type PeriodResult struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
	Total Money  `json:"total"`
	Count int64  `json:"count"`
	Split *Split `json:"split,omitempty"`
}

type Comparison struct {
	Current           PeriodResult  `json:"current"`
	Previous          PeriodResult  `json:"previous"`
	Difference        Money         `json:"difference"`
	ChangePct         *int64        `json:"change_pct,omitempty"`
	CurrentInProgress bool          `json:"current_in_progress,omitempty"`
	PreviousToDate    *PeriodResult `json:"previous_same_point,omitempty"`
}

type AccountBalance struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Balance Money  `json:"balance"`
}

type Balances struct {
	Total    Money            `json:"total"`
	Accounts []AccountBalance `json:"accounts"`
}

type BillItem struct {
	Name   string `json:"name"`
	Amount Money  `json:"amount"`
	DueDay int    `json:"due_day"`
	Status string `json:"status"`
}

type Bills struct {
	Month        string     `json:"month"`
	Active       int        `json:"active_count"`
	Total        Money      `json:"total"`
	PaidCount    int        `json:"paid_count"`
	PaidTotal    Money      `json:"paid_total"`
	UnpaidCount  int        `json:"unpaid_count"`
	UnpaidTotal  Money      `json:"unpaid_total"`
	OverdueCount int        `json:"overdue_count"`
	Items        []BillItem `json:"items"`
}

type BudgetItem struct {
	Category  string `json:"category"`
	Budget    Money  `json:"budget"`
	Spent     Money  `json:"spent"`
	Remaining Money  `json:"remaining"`
	Pct       int64  `json:"used_pct"`
}

type Budgets struct {
	Month     string       `json:"month"`
	Budget    Money        `json:"total_budget"`
	Spent     Money        `json:"total_spent"`
	Remaining Money        `json:"remaining"`
	Items     []BudgetItem `json:"items"`
}

type SafeToSpend struct {
	Month            string `json:"month"`
	Income           Money  `json:"income"`
	Spending         Money  `json:"spending"`
	DailyExpense     Money  `json:"daily_expense"`
	BillsPaid        Money  `json:"bills_paid"`
	Saving           Money  `json:"saving"`
	Remaining        Money  `json:"remaining_this_month"`
	UnpaidBills      Money  `json:"unpaid_bills"`
	UnpaidBillsCount int    `json:"unpaid_bills_count"`
	SavingsTarget    Money  `json:"savings_target"`
	SafeToSpend      Money  `json:"safe_to_spend"`
	DaysLeft         int    `json:"days_left,omitempty"`
	SafePerDay       Money  `json:"safe_per_day,omitempty"`
	BudgetTotal      Money  `json:"budget_total,omitempty"`
	BudgetSpent      Money  `json:"budget_spent,omitempty"`
	BudgetRemaining  Money  `json:"budget_remaining,omitempty"`
}

type Baseline struct {
	Today     PeriodTotals `json:"today"`
	ThisWeek  PeriodTotals `json:"this_week"`
	ThisMonth PeriodTotals `json:"this_month"`
}

func Pct(part, whole int64) int64 {
	if whole == 0 {
		return 0
	}
	return (part*100 + whole/2) / whole
}

func ChangePct(current, previous int64) *int64 {
	if previous == 0 {
		return nil
	}
	diff := current - previous
	var v int64
	if diff >= 0 {
		v = (diff*100 + previous/2) / previous
	} else {
		v = -((-diff*100 + previous/2) / previous)
	}
	return &v
}
