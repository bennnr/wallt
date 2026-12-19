package api

import (
	"net/http"
	"strings"
	"time"

	"wallt/server/internal/store"
)

type allocationInput struct {
	Name            *string `json:"name"`
	Kind            *string `json:"kind"`
	Value           *int64  `json:"value"`
	TargetAccountID *int64  `json:"target_account_id"`
	Priority        *int    `json:"priority"`
	Active          *bool   `json:"active"`
}

type allocationLine struct {
	RuleID            int64  `json:"rule_id"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	Value             int64  `json:"value"`
	TargetAccountID   int64  `json:"target_account_id"`
	TargetAccountName string `json:"target_account_name"`
	Amount            int64  `json:"amount"`
}

func (a *App) handleListAllocations(w http.ResponseWriter, r *http.Request) {
	rules, err := a.db.ListAllocationRules(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (a *App) handleCreateAllocation(w http.ResponseWriter, r *http.Request) {
	var in allocationInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		validationError(w, "name is required", "name")
		return
	}
	name, ok := trimString(*in.Name, 100)
	if !ok || name == "" {
		validationError(w, "name must be between 1 and 100 characters", "name")
		return
	}
	kind := ""
	if in.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*in.Kind))
	}
	if kind != "percent" && kind != "fixed" {
		validationError(w, "kind must be percent or fixed", "kind")
		return
	}
	value := int64(0)
	if in.Value != nil {
		value = *in.Value
	}
	if kind == "percent" {
		if value < 0 || value > 10000 {
			validationError(w, "percent value must be basis points between 0 and 10000", "value")
			return
		}
	} else if value < 0 || value > maxAmount {
		validationError(w, "fixed value is out of range", "value")
		return
	}
	if in.TargetAccountID == nil || *in.TargetAccountID <= 0 {
		validationError(w, "target_account_id is required", "target_account_id")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), *in.TargetAccountID); err != nil {
		if isNoRows(err) {
			validationError(w, "target_account_id does not exist", "target_account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	priority := 0
	if in.Priority != nil {
		priority = *in.Priority
		if priority < -1_000_000 || priority > 1_000_000 {
			validationError(w, "priority is out of range", "priority")
			return
		}
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	activeInt := 0
	if active {
		activeInt = 1
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO allocation_rules (name, kind, value, target_account_id, priority, active, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		name, kind, value, *in.TargetAccountID, priority, activeInt, now)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	id, _ := res.LastInsertId()
	rule, err := a.db.AllocationRuleByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "allocation.create", Entity: "allocation_rules", EntityID: id})
	writeJSON(w, http.StatusCreated, map[string]any{"rule": rule})
}

func (a *App) handleUpdateAllocation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid allocation id", "id")
		return
	}
	current, err := a.db.AllocationRuleByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "allocation rule not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	var in allocationInput
	if err := a.decodeJSON(w, r, &in, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	name := current.Name
	if in.Name != nil {
		name, ok = trimString(*in.Name, 100)
		if !ok || name == "" {
			validationError(w, "name must be between 1 and 100 characters", "name")
			return
		}
	}
	kind := current.Kind
	if in.Kind != nil {
		kind = strings.ToLower(strings.TrimSpace(*in.Kind))
	}
	if kind != "percent" && kind != "fixed" {
		validationError(w, "kind must be percent or fixed", "kind")
		return
	}
	value := current.Value
	if in.Value != nil {
		value = *in.Value
	}
	if kind == "percent" {
		if value < 0 || value > 10000 {
			validationError(w, "percent value must be basis points between 0 and 10000", "value")
			return
		}
	} else if value < 0 || value > maxAmount {
		validationError(w, "fixed value is out of range", "value")
		return
	}
	target := current.TargetAccountID
	if in.TargetAccountID != nil {
		target = *in.TargetAccountID
	}
	if target <= 0 {
		validationError(w, "target_account_id is required", "target_account_id")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), target); err != nil {
		if isNoRows(err) {
			validationError(w, "target_account_id does not exist", "target_account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	priority := current.Priority
	if in.Priority != nil {
		priority = *in.Priority
		if priority < -1_000_000 || priority > 1_000_000 {
			validationError(w, "priority is out of range", "priority")
			return
		}
	}
	active := current.Active
	if in.Active != nil {
		active = *in.Active
	}
	activeInt := 0
	if active {
		activeInt = 1
	}
	_, err = a.db.ExecContext(r.Context(),
		`UPDATE allocation_rules SET name = ?, kind = ?, value = ?, target_account_id = ?, priority = ?, active = ? WHERE id = ?`,
		name, kind, value, target, priority, activeInt, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	rule, err := a.db.AllocationRuleByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "allocation.update", Entity: "allocation_rules", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (a *App) handleDeleteAllocation(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid allocation id", "id")
		return
	}
	res, err := a.db.ExecContext(r.Context(), `DELETE FROM allocation_rules WHERE id = ?`, id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		notFound(w, "allocation rule not found")
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "allocation.delete", Entity: "allocation_rules", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func computeAllocation(amount int64, rules []store.AllocationRule) ([]allocationLine, int64) {
	remaining := amount
	lines := make([]allocationLine, 0, len(rules))
	for _, rule := range rules {
		var alloc int64
		if rule.Kind == "percent" {
			alloc = amount * rule.Value / 10000
		} else {
			alloc = rule.Value
		}
		if alloc <= 0 {
			continue
		}
		if alloc > remaining {
			alloc = remaining
		}
		if alloc <= 0 {
			break
		}
		remaining -= alloc
		lines = append(lines, allocationLine{
			RuleID:            rule.ID,
			Name:              rule.Name,
			Kind:              rule.Kind,
			Value:             rule.Value,
			TargetAccountID:   rule.TargetAccountID,
			TargetAccountName: rule.TargetAccountName,
			Amount:            alloc,
		})
	}
	return lines, remaining
}

func (a *App) handlePreviewAllocation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount    int64 `json:"amount"`
		AccountID int64 `json:"account_id"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if !validAmount(req.Amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	if req.AccountID <= 0 {
		validationError(w, "account_id is required", "account_id")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), req.AccountID); err != nil {
		if isNoRows(err) {
			validationError(w, "account_id does not exist", "account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	rules, err := a.db.ListAllocationRules(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	active := make([]store.AllocationRule, 0, len(rules))
	for _, rule := range rules {
		if rule.Active {
			active = append(active, rule)
		}
	}
	lines, unallocated := computeAllocation(req.Amount, active)
	writeJSON(w, http.StatusOK, map[string]any{
		"amount":      req.Amount,
		"lines":       lines,
		"unallocated": unallocated,
	})
}

func (a *App) handleApplyAllocation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount    int64   `json:"amount"`
		AccountID int64   `json:"account_id"`
		Date      string  `json:"date"`
		RuleIDs   []int64 `json:"rule_ids"`
	}
	if err := a.decodeJSON(w, r, &req, 128<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if !validAmount(req.Amount) {
		validationError(w, "amount must be > 0", "amount")
		return
	}
	if req.AccountID <= 0 {
		validationError(w, "account_id is required", "account_id")
		return
	}
	if _, err := a.db.AccountByID(r.Context(), req.AccountID); err != nil {
		if isNoRows(err) {
			validationError(w, "account_id does not exist", "account_id")
			return
		}
		a.serverError(w, r, err)
		return
	}
	date := strings.TrimSpace(req.Date)
	if date == "" {
		date = a.today()
	}
	date, ok := parseDateStrict(date)
	if !ok {
		validationError(w, "date must be YYYY-MM-DD", "date")
		return
	}
	rules, err := a.db.ListAllocationRules(r.Context())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	selected := map[int64]bool{}
	for _, id := range req.RuleIDs {
		if id <= 0 {
			validationError(w, "rule_ids must contain positive integers", "rule_ids")
			return
		}
		selected[id] = true
	}
	filtered := make([]store.AllocationRule, 0, len(rules))
	for _, rule := range rules {
		if len(selected) > 0 {
			if selected[rule.ID] {
				filtered = append(filtered, rule)
			}
			continue
		}
		if rule.Active {
			filtered = append(filtered, rule)
		}
	}
	if len(selected) > 0 && len(filtered) != len(selected) {
		validationError(w, "one or more rule_ids do not exist", "rule_ids")
		return
	}
	for _, rule := range filtered {
		if rule.TargetAccountID == req.AccountID {
			validationError(w, "allocation target must differ from the source account", "account_id")
			return
		}
	}
	lines, _ := computeAllocation(req.Amount, filtered)
	if len(lines) == 0 {
		validationError(w, "no allocation lines to apply", "amount")
		return
	}
	batchID := randomID("alloc_")
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer tx.Rollback()
	ids := make([]int64, 0, len(lines))
	for _, line := range lines {
		res, err := tx.ExecContext(r.Context(),
			`INSERT INTO transactions (type, date, amount, account_id, to_account_id, note, merchant, source, batch_id, created_at, updated_at)
			 VALUES ('transfer', ?, ?, ?, ?, ?, '', 'allocation', ?, ?, ?)`,
			date, line.Amount, req.AccountID, line.TargetAccountID, line.Name, batchID, now, now)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		id, _ := res.LastInsertId()
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		a.serverError(w, r, err)
		return
	}
	transactions := make([]store.Transaction, 0, len(ids))
	for _, id := range ids {
		t, err := a.db.TransactionByID(r.Context(), id)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		transactions = append(transactions, t)
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "allocation.apply", Entity: "transactions", Detail: batchID})
	writeJSON(w, http.StatusCreated, map[string]any{"transactions": transactions})
}
