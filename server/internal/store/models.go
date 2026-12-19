package store

type User struct {
	ID        int64  `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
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

type AttachmentView struct {
	ID           int64  `json:"id"`
	URL          string `json:"url"`
	MIME         string `json:"mime"`
	OriginalName string `json:"original_name"`
}

type Attachment struct {
	ID           int64  `json:"id"`
	StoredName   string `json:"stored_name"`
	OriginalName string `json:"original_name"`
	MIME         string `json:"mime"`
	Size         int64  `json:"size"`
	CreatedAt    string `json:"created_at"`
}

func (a Attachment) View() AttachmentView {
	return AttachmentView{
		ID:           a.ID,
		URL:          "/uploads/" + a.StoredName,
		MIME:         a.MIME,
		OriginalName: a.OriginalName,
	}
}

type Transaction struct {
	ID           int64           `json:"id"`
	Type         string          `json:"type"`
	Date         string          `json:"date"`
	Amount       int64           `json:"amount"`
	AccountID    int64           `json:"account_id"`
	ToAccountID  *int64          `json:"to_account_id"`
	CategoryID   *int64          `json:"category_id"`
	Note         string          `json:"note"`
	Merchant     string          `json:"merchant"`
	AttachmentID *int64          `json:"attachment_id"`
	Source       string          `json:"source"`
	ExternalID   string          `json:"external_id,omitempty"`
	BatchID      *string         `json:"batch_id"`
	CreatedAt    string          `json:"created_at"`
	UpdatedAt    string          `json:"updated_at"`
	Account      *Account        `json:"account"`
	ToAccount    *Account        `json:"to_account"`
	Category     *Category       `json:"category"`
	Attachment   *AttachmentView `json:"attachment"`
}

type DayNote struct {
	Date string `json:"date"`
	Note string `json:"note"`
}

type Budget struct {
	ID         int64  `json:"id"`
	Month      string `json:"month"`
	CategoryID int64  `json:"category_id"`
	Amount     int64  `json:"amount"`
	PercentBP  int64  `json:"percent_bp"`
	Spent      int64  `json:"spent"`
}

type Bill struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	Amount        int64   `json:"amount"`
	CategoryID    *int64  `json:"category_id"`
	AccountID     *int64  `json:"account_id"`
	DueDay        int     `json:"due_day"`
	Recurrence    string  `json:"recurrence"`
	Active        bool    `json:"active"`
	Notes         string  `json:"notes"`
	CreatedAt     string  `json:"created_at"`
	Status        string  `json:"status,omitempty"`
	PaidAt        *string `json:"paid_at"`
	TransactionID *int64  `json:"transaction_id"`
}

type BootstrapBill struct {
	Name       string
	Amount     int64
	Category   string
	Group      string
	DueDay     int
	Recurrence string
	Active     bool
}

type AllocationRule struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	Value             int64  `json:"value"`
	TargetAccountID   int64  `json:"target_account_id"`
	Priority          int    `json:"priority"`
	Active            bool   `json:"active"`
	TargetAccountName string `json:"target_account_name,omitempty"`
}

type Draft struct {
	ID           int64           `json:"id"`
	Source       string          `json:"source"`
	Status       string          `json:"status"`
	RawText      string          `json:"raw_text"`
	Confidence   float64         `json:"confidence"`
	AttachmentID *int64          `json:"attachment_id"`
	Attachment   *AttachmentView `json:"attachment"`
	CreatedAt    string          `json:"created_at"`
	ApprovedAt   *string         `json:"approved_at"`
	BatchID      *string         `json:"batch_id"`
	Rows         []DraftRow      `json:"rows"`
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
	AccountName   string    `json:"account_name,omitempty"`
	Confidence    float64   `json:"confidence"`
	Selected      bool      `json:"selected"`
	TransactionID *int64    `json:"transaction_id"`
	SortOrder     int       `json:"sort_order"`
}

type TelegramLink struct {
	ID             int64  `json:"id"`
	TelegramUserID int64  `json:"telegram_user_id"`
	ChatID         int64  `json:"chat_id,omitempty"`
	Username       string `json:"username"`
	CreatedAt      string `json:"created_at"`
}

type AuditEntry struct {
	Action   string
	Entity   string
	EntityID int64
	Detail   string
}
