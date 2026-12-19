package seed

import (
	_ "embed"
	"encoding/json"
)

//go:embed ledger.json
var ledgerJSON []byte

type MonthTotals struct {
	Expense int64 `json:"expense"`
	Income  int64 `json:"income"`
	Saving  int64 `json:"saving"`
	Bills   int64 `json:"bills"`
}

type Category struct {
	Name        string `json:"name"`
	Upper       string `json:"upper"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
}

type Account struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Institution    string `json:"institution"`
	Color          string `json:"color"`
	InitialBalance int64  `json:"initial_balance"`
	GoalAmount     int64  `json:"goal_amount"`
	SortOrder      int    `json:"sort_order"`
}

type Transaction struct {
	Date     string  `json:"date"`
	Type     string  `json:"type"`
	Category string  `json:"category"`
	Group    string  `json:"group"`
	Amount   int64   `json:"amount"`
	Note     *string `json:"note"`
	Source   string  `json:"source"`
}

type DayNote struct {
	Date string `json:"date"`
	Note string `json:"note"`
}

type Bill struct {
	Name       string `json:"name"`
	Amount     int64  `json:"amount"`
	Category   string `json:"category"`
	Group      string `json:"group"`
	DueDay     int    `json:"due_day"`
	Recurrence string `json:"recurrence"`
	Active     bool   `json:"active"`
}

type Ledger struct {
	Version      int                    `json:"version"`
	Source       string                 `json:"source"`
	GeneratedAt  string                 `json:"generated_at"`
	Months       map[string]MonthTotals `json:"months"`
	Categories   []Category             `json:"categories"`
	Accounts     []Account              `json:"accounts"`
	Transactions []Transaction          `json:"transactions"`
	DayNotes     []DayNote              `json:"day_notes"`
	Bills        []Bill                 `json:"bills"`
	Budgets      []json.RawMessage      `json:"budgets"`
}

func Data() []byte {
	return ledgerJSON
}

func Parse() (Ledger, error) {
	var l Ledger
	if err := json.Unmarshal(ledgerJSON, &l); err != nil {
		return Ledger{}, err
	}
	return l, nil
}
