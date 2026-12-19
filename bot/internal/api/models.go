package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type Error struct {
	StatusCode int
	Code       string
	Message    string
	Field      string
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("api error %d (%s): %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("api error %d: %s", e.StatusCode, e.Message)
}

func IsNotLinked(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusForbidden && apiErr.Code == "not_linked"
}

func IsImageUnreadable(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnprocessableEntity && apiErr.Code == "image_unreadable"
}

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  string `json:"role"`
}

type LinkResult struct {
	Linked bool  `json:"linked"`
	User   *User `json:"user"`
}

type LinkStatus struct {
	Linked bool  `json:"linked"`
	User   *User `json:"user"`
}

type Category struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	Archived    bool   `json:"archived"`
}

type Account struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Institution    string `json:"institution"`
	Color          string `json:"color"`
	InitialBalance int64  `json:"initial_balance"`
	Balance        int64  `json:"balance"`
	MonthIncome    int64  `json:"month_income"`
	MonthExpense   int64  `json:"month_expense"`
	MonthNet       int64  `json:"month_net"`
	GoalAmount     int64  `json:"goal_amount"`
	Archived       bool   `json:"archived"`
	SortOrder      int    `json:"sort_order"`
}

type DraftRow struct {
	ID            int64     `json:"id"`
	DraftID       int64     `json:"draft_id"`
	Date          string    `json:"date"`
	Description   string    `json:"description"`
	Amount        int64     `json:"amount"`
	Direction     string    `json:"direction"`
	CategoryID    *int64    `json:"category_id"`
	Category      *Category `json:"category"`
	AccountID     *int64    `json:"account_id"`
	AccountName   string    `json:"account_name"`
	Account       *Account  `json:"account"`
	Confidence    float64   `json:"confidence"`
	Selected      bool      `json:"selected"`
	TransactionID *int64    `json:"transaction_id"`
	SortOrder     int       `json:"sort_order"`
}

type Draft struct {
	ID         int64      `json:"id"`
	Source     string     `json:"source"`
	Status     string     `json:"status"`
	RawText    string     `json:"raw_text"`
	Confidence float64    `json:"confidence"`
	CreatedAt  string     `json:"created_at"`
	ApprovedAt *string    `json:"approved_at"`
	Rows       []DraftRow `json:"rows"`
}

type AskTurn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

type AskResult struct {
	Kind    string `json:"kind"`
	Answer  string `json:"answer"`
	UsedLLM bool   `json:"used_llm"`
}

func (r *AskResult) IsAnswer() bool {
	return r != nil && r.Kind == "answer" && strings.TrimSpace(r.Answer) != ""
}

type InterpretResult struct {
	Draft Draft  `json:"draft"`
	Reply string `json:"reply"`
}

type Transaction struct {
	ID       int64     `json:"id"`
	Date     string    `json:"date"`
	Amount   int64     `json:"amount"`
	Type     string    `json:"type"`
	Note     string    `json:"note"`
	Merchant string    `json:"merchant"`
	Category *Category `json:"category"`
	Account  *Account  `json:"account"`
}

type ApproveResult struct {
	Draft        Draft         `json:"draft"`
	Transactions []Transaction `json:"transactions"`
}

type Summary struct {
	Income        int64 `json:"income"`
	Expense       int64 `json:"expense"`
	Bills         int64 `json:"bills"`
	Saving        int64 `json:"saving"`
	Net           int64 `json:"net"`
	BudgetTotal   int64 `json:"budget_total"`
	SpentTotal    int64 `json:"spent_total"`
	Remaining     int64 `json:"remaining"`
	SafeToSpend   int64 `json:"safe_to_spend"`
	TotalBalance  int64 `json:"total_balance"`
	LiquidBalance int64 `json:"liquid_balance"`
}

type CategoryLine struct {
	CategoryID int64   `json:"category_id"`
	Name       string  `json:"name"`
	Group      string  `json:"group"`
	Color      string  `json:"color"`
	Budget     int64   `json:"budget"`
	Spent      int64   `json:"spent"`
	Remaining  int64   `json:"remaining"`
	Pct        float64 `json:"pct"`
}

type DayNote struct {
	Date string
	Note string
}

func (d *DayNote) UnmarshalJSON(raw []byte) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		d.Note = text
		return nil
	}
	var object struct {
		Date string `json:"date"`
		Note string `json:"note"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return err
	}
	d.Date = object.Date
	d.Note = object.Note
	return nil
}

type Today struct {
	Date         string        `json:"date"`
	Summary      Summary       `json:"summary"`
	Transactions []Transaction `json:"transactions"`
	DayNote      DayNote       `json:"day_note"`
}

type SummaryResponse struct {
	Month      string
	Summary    Summary
	Categories []CategoryLine
	Recent     []Transaction
}

func (s *SummaryResponse) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if nested, ok := fields["summary"]; ok {
		if err := json.Unmarshal(nested, &s.Summary); err != nil {
			return err
		}
	} else if err := json.Unmarshal(raw, &s.Summary); err != nil {
		return err
	}
	if value, ok := fields["month"]; ok {
		_ = json.Unmarshal(value, &s.Month)
	}
	if value, ok := fields["categories"]; ok {
		if err := json.Unmarshal(value, &s.Categories); err != nil {
			return err
		}
	}
	if value, ok := fields["recent"]; ok {
		if err := json.Unmarshal(value, &s.Recent); err != nil {
			return err
		}
	}
	return nil
}

type SetRowResult struct {
	Row DraftRow `json:"row"`
}
