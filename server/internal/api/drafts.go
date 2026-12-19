package api

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wallt/server/internal/llm"
	"wallt/server/internal/store"
	"wallt/server/internal/upload"
)

type serviceError struct {
	Status  int
	Code    string
	Message string
	Field   string
}

func (e *serviceError) Error() string { return e.Message }

func writeServiceError(w http.ResponseWriter, e *serviceError) {
	writeError(w, e.Status, e.Code, e.Message, e.Field)
}

var errImageUnreadable = errors.New("image unreadable")
var errNoTransactions = errors.New("no transactions")

type draftRowPatch struct {
	ID          int64   `json:"id"`
	Date        *string `json:"date"`
	Amount      *int64  `json:"amount"`
	Direction   *string `json:"direction"`
	CategoryID  *int64  `json:"category_id"`
	AccountID   *int64  `json:"account_id"`
	Description *string `json:"description"`
	Selected    *bool   `json:"selected"`
}

func (a *App) handleListDrafts(w http.ResponseWriter, r *http.Request) {
	status := "pending"
	if _, ok := r.URL.Query()["status"]; ok {
		status = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	}
	if status != "" {
		switch status {
		case "pending", "approved", "rejected", "rolled_back":
		default:
			validationError(w, "status must be pending, approved, rejected, or rolled_back", "status")
			return
		}
	}
	drafts, err := a.db.ListDrafts(r.Context(), status)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, drafts)
}

func (a *App) handleGetDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	draft, err := a.db.DraftByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "draft not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft})
}

func (a *App) handleCreateDraft(w http.ResponseWriter, r *http.Request) {
	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		a.createDraftMultipart(w, r)
		return
	}
	var req struct {
		Text         string `json:"text"`
		AttachmentID *int64 `json:"attachment_id"`
		Source       string `json:"source"`
		Caption      string `json:"caption"`
	}
	if err := a.decodeJSON(w, r, &req, 1<<20); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	source := strings.TrimSpace(req.Source)
	text := strings.TrimSpace(req.Text)
	if text == "" {
		text = strings.TrimSpace(req.Caption)
	}
	var attachmentID *int64
	var rows []llm.Row
	rawText := text
	if req.AttachmentID != nil && *req.AttachmentID > 0 {
		attachment, err := a.db.AttachmentByID(r.Context(), *req.AttachmentID)
		if err != nil {
			if isNoRows(err) {
				validationError(w, "attachment_id does not exist", "attachment_id")
				return
			}
			a.serverError(w, r, err)
			return
		}
		attachmentID = &attachment.ID
		if text == "" {
			data, err := a.attachmentBytes(attachment)
			if err != nil {
				a.serverError(w, r, err)
				return
			}
			rows, rawText, err = a.rowsFromImage(r.Context(), data, attachment.MIME, "", "")
			if err != nil {
				a.writeInterpretError(w, err)
				return
			}
			if source == "" {
				source = "web:image"
			}
		} else {
			var err error
			rows, err = a.rowsFromText(r.Context(), text)
			if err != nil {
				a.writeInterpretError(w, err)
				return
			}
			if source == "" {
				source = "web:text"
			}
		}
	} else {
		if text == "" {
			validationError(w, "text or attachment_id is required", "text")
			return
		}
		var err error
		rows, err = a.rowsFromText(r.Context(), text)
		if err != nil {
			a.writeInterpretError(w, err)
			return
		}
		if source == "" {
			source = "web:text"
		}
	}
	if source == "" {
		source = "web"
	}
	draft, err := a.createDraft(r.Context(), source, rawText, attachmentID, rows)
	if err != nil {
		a.writeServiceOrServer(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.create", Entity: "drafts", EntityID: draft.ID})
	writeJSON(w, http.StatusCreated, map[string]any{"draft": draft})
}

func (a *App) createDraftMultipart(w http.ResponseWriter, r *http.Request) {
	file, header, err := a.multipartFile(w, r)
	if err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "file must be 10 MB or smaller", "file")
			return
		}
		validationError(w, err.Error(), "file")
		return
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	data, err := readLimited(file, upload.MaxSize)
	if err != nil {
		if errors.Is(err, upload.ErrTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "file must be 10 MB or smaller", "file")
			return
		}
		a.serverError(w, r, err)
		return
	}
	mime, _, ok := upload.Detect(data)
	if !ok {
		writeError(w, http.StatusUnprocessableEntity, "unsupported_file_type", "unsupported file type", "file")
		return
	}
	caption := strings.TrimSpace(r.FormValue("caption"))
	declaredMIME := header.ContentType
	rows, rawText, err := a.rowsFromImage(r.Context(), data, mime, "", caption)
	if err != nil {
		a.writeInterpretError(w, err)
		return
	}
	attachment, err := a.saveAttachmentBytes(r.Context(), header.Filename, data, declaredMIME)
	if err != nil {
		if errors.Is(err, upload.ErrUnsupportedType) || errors.Is(err, upload.ErrMIMEConflict) {
			writeError(w, http.StatusUnprocessableEntity, "unsupported_file_type", err.Error(), "file")
			return
		}
		a.serverError(w, r, err)
		return
	}
	attachmentID := attachment.ID
	draft, err := a.createDraft(r.Context(), "web:image", rawText, &attachmentID, rows)
	if err != nil {
		_ = a.deleteAttachment(r.Context(), attachment.ID)
		a.writeServiceOrServer(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.create", Entity: "drafts", EntityID: draft.ID, Detail: "multipart"})
	writeJSON(w, http.StatusCreated, map[string]any{"draft": draft})
}

func (a *App) rowsFromText(ctx context.Context, text string) ([]llm.Row, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errNoTransactions
	}
	if a.llm.Enabled() {
		cats, _ := a.db.ListCategories(ctx, "", false)
		names := make([]string, 0, len(cats))
		for _, c := range cats {
			names = append(names, c.Name)
		}
		content, err := a.llm.ExtractTransactions(ctx, text, a.today(), names)
		if err == nil {
			rows, parseErr := llm.ParseLLMTransactions(content, a.now())
			if parseErr == nil && len(rows) > 0 {
				return rows, nil
			}
			a.logger.Warn("llm transaction json invalid; using rule fallback", "error", parseErr)
		} else {
			a.logger.Warn("llm text extraction failed; using rule fallback", "error", err)
		}
	}
	rows := llm.ParseIndonesian(text, a.now())
	if len(rows) == 0 {
		return nil, errNoTransactions
	}
	return rows, nil
}

func (a *App) rowsFromImage(ctx context.Context, data []byte, mime, ocrText, caption string) ([]llm.Row, string, error) {
	if len(data) == 0 {
		return nil, "", errImageUnreadable
	}
	text := strings.TrimSpace(ocrText)
	if a.llm.VisionEnabled() && strings.HasPrefix(mime, "image/") {
		ocr, err := a.llm.ExtractText(ctx, data, mime, a.today())
		if err == nil && strings.TrimSpace(ocr) != "" {
			text = strings.TrimSpace(ocr)
		} else if err != nil {
			a.logger.Warn("llm vision extraction failed", "error", err)
		}
	}
	if text == "" {
		text = strings.TrimSpace(caption)
	}
	if text == "" {
		return nil, "", errImageUnreadable
	}
	rows, err := a.rowsFromText(ctx, text)
	if err != nil {
		return nil, text, err
	}
	return rows, text, nil
}

func (a *App) createDraft(ctx context.Context, source, rawText string, attachmentID *int64, rows []llm.Row) (store.Draft, error) {
	if len(rows) == 0 {
		return store.Draft{}, &serviceError{Status: http.StatusUnprocessableEntity, Code: "no_transactions", Message: "no transactions could be extracted"}
	}
	type preparedRow struct {
		date        string
		description string
		amount      int64
		direction   string
		categoryID  int64
		accountID   *int64
		confidence  float64
		sortOrder   int
	}
	prepared := make([]preparedRow, 0, len(rows))
	totalConfidence := 0.0
	for i, row := range rows {
		if row.Amount <= 0 || row.Amount > maxAmount {
			continue
		}
		direction := strings.ToLower(strings.TrimSpace(row.Direction))
		if direction != "in" {
			direction = "out"
		}
		date, ok := parseDateStrict(row.Date)
		if !ok {
			date = a.today()
		}
		categoryID, err := a.resolveCategoryID(ctx, row.Category, direction)
		if err != nil {
			return store.Draft{}, err
		}
		var accountID *int64
		confidence := row.Confidence
		if confidence < 0 {
			confidence = 0
		}
		if confidence > 1 {
			confidence = 1
		}
		prepared = append(prepared, preparedRow{
			date:        date,
			description: cleanDraftDescription(row.Description),
			amount:      row.Amount,
			direction:   direction,
			categoryID:  categoryID,
			accountID:   accountID,
			confidence:  confidence,
			sortOrder:   i,
		})
		totalConfidence += confidence
	}
	if len(prepared) == 0 {
		return store.Draft{}, &serviceError{Status: http.StatusUnprocessableEntity, Code: "no_transactions", Message: "no valid transactions could be extracted"}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Draft{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO drafts (source, status, raw_text, confidence, attachment_id, created_at) VALUES (?, 'pending', ?, 0, ?, ?)`,
		source, rawText, attachmentID, now)
	if err != nil {
		return store.Draft{}, err
	}
	draftID, _ := res.LastInsertId()
	for _, row := range prepared {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO draft_rows (draft_id, date, description, amount, direction, category_id, account_id, confidence, selected, sort_order)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?)`,
			draftID, row.date, row.description, row.amount, row.direction, row.categoryID, row.accountID, row.confidence, row.sortOrder); err != nil {
			return store.Draft{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE drafts SET confidence = ? WHERE id = ?`, totalConfidence/float64(len(prepared)), draftID); err != nil {
		return store.Draft{}, err
	}
	if err := tx.Commit(); err != nil {
		return store.Draft{}, err
	}
	return a.db.DraftByID(ctx, draftID)
}

func cleanDraftDescription(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Tanpa keterangan"
	}
	if len([]rune(s)) > 500 {
		s = string([]rune(s)[:500])
	}
	return s
}

func (a *App) resolveCategoryID(ctx context.Context, name, direction string) (int64, error) {
	name = strings.TrimSpace(name)
	preferred := "expense"
	if direction == "in" {
		preferred = "income"
	}
	if name != "" {
		var id int64
		err := a.db.QueryRowContext(ctx,
			`SELECT id FROM categories WHERE lower(name) = lower(?)
			 ORDER BY CASE WHEN kind = ? THEN 0 ELSE 1 END, archived, id LIMIT 1`, name, preferred).Scan(&id)
		if err == nil {
			return id, nil
		}
		if err != sql.ErrNoRows {
			return 0, err
		}
	}
	var fallback int64
	err := a.db.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE lower(name) = 'etc' ORDER BY archived, id LIMIT 1`).Scan(&fallback)
	if err == nil {
		return fallback, nil
	}
	if err != sql.ErrNoRows {
		return 0, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO categories (name, kind, group_name, description, icon, color, archived, created_at)
		 VALUES ('Etc', 'expense', 'Other', 'Yang tidak tertulis di atas', '', '', 0, ?)`, now); err != nil {
		return 0, err
	}
	if err := a.db.QueryRowContext(ctx,
		`SELECT id FROM categories WHERE lower(name) = 'etc' ORDER BY archived, id LIMIT 1`).Scan(&fallback); err != nil {
		return 0, err
	}
	return fallback, nil
}

func (a *App) handlePatchDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	draft, err := a.db.DraftByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "draft not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if draft.Status != "pending" {
		writeError(w, http.StatusConflict, "conflict", "only pending drafts can be edited", "")
		return
	}
	var req struct {
		Rows []draftRowPatch `json:"rows"`
	}
	if err := a.decodeJSON(w, r, &req, 1<<20); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	if len(req.Rows) > 200 {
		validationError(w, "at most 200 rows may be updated at once", "rows")
		return
	}
	field, msg, err := a.updateDraftRows(r.Context(), id, req.Rows)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if field != "" {
		validationError(w, msg, field)
		return
	}
	draft, err = a.db.DraftByID(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.update", Entity: "drafts", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft})
}

func (a *App) updateDraftRows(ctx context.Context, draftID int64, patches []draftRowPatch) (string, string, error) {
	if len(patches) == 0 {
		return "", "", nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	for _, p := range patches {
		if p.ID <= 0 {
			return "rows", "row id is required", nil
		}
		var date, description, direction string
		var amount int64
		var selected int
		var categoryID, accountID sql.NullInt64
		err := tx.QueryRowContext(ctx,
			`SELECT date, description, amount, direction, category_id, account_id, selected
			 FROM draft_rows WHERE id = ? AND draft_id = ?`, p.ID, draftID).
			Scan(&date, &description, &amount, &direction, &categoryID, &accountID, &selected)
		if err == sql.ErrNoRows {
			return "rows", "draft row not found", nil
		}
		if err != nil {
			return "", "", err
		}
		if p.Date != nil {
			v, ok := parseDateStrict(*p.Date)
			if !ok {
				return "rows", "row date must be YYYY-MM-DD", nil
			}
			date = v
		}
		if p.Amount != nil {
			if *p.Amount < 0 || *p.Amount > maxAmount {
				return "rows", "row amount is out of range", nil
			}
			amount = *p.Amount
		}
		if p.Direction != nil {
			direction = strings.ToLower(strings.TrimSpace(*p.Direction))
			if !validDirection(direction) {
				return "rows", "row direction must be in or out", nil
			}
		}
		if p.CategoryID != nil {
			if *p.CategoryID == 0 {
				categoryID = sql.NullInt64{}
			} else {
				if _, err := a.db.CategoryByID(ctx, *p.CategoryID); err != nil {
					if isNoRows(err) {
						return "rows", "category_id does not exist", nil
					}
					return "", "", err
				}
				categoryID = sql.NullInt64{Int64: *p.CategoryID, Valid: true}
			}
		}
		if p.AccountID != nil {
			if *p.AccountID == 0 {
				accountID = sql.NullInt64{}
			} else {
				if _, err := a.db.AccountByID(ctx, *p.AccountID); err != nil {
					if isNoRows(err) {
						return "rows", "account_id does not exist", nil
					}
					return "", "", err
				}
				accountID = sql.NullInt64{Int64: *p.AccountID, Valid: true}
			}
		}
		if p.Description != nil {
			description = cleanDraftDescription(*p.Description)
		}
		if p.Selected != nil {
			if *p.Selected {
				selected = 1
			} else {
				selected = 0
			}
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE draft_rows SET date = ?, description = ?, amount = ?, direction = ?, category_id = ?, account_id = ?, selected = ?
			 WHERE id = ? AND draft_id = ?`,
			date, description, amount, direction, categoryID, accountID, selected, p.ID, draftID); err != nil {
			return "", "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return "", "", nil
}

func (a *App) handleApproveDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	var req struct {
		RowIDs    []int64 `json:"row_ids"`
		AccountID *int64  `json:"account_id"`
	}
	if r.ContentLength > 0 {
		if err := a.decodeJSON(w, r, &req, 128<<10); err != nil {
			validationError(w, err.Error(), "")
			return
		}
	}
	user, _ := userFrom(r.Context())
	draft, transactions, svcErr := a.approveDraft(r.Context(), id, req.RowIDs, req.AccountID)
	if svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.approve", Entity: "drafts", EntityID: id, Detail: valueOrEmpty(draft.BatchID)})
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft, "transactions": transactions})
}

func valueOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (a *App) approveDraft(ctx context.Context, draftID int64, rowIDs []int64, accountID *int64) (store.Draft, []store.Transaction, *serviceError) {
	draft, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		if isNoRows(err) {
			return store.Draft{}, nil, &serviceError{Status: http.StatusNotFound, Code: "not_found", Message: "draft not found"}
		}
		return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if draft.Status != "pending" {
		return store.Draft{}, nil, &serviceError{Status: http.StatusConflict, Code: "conflict", Message: "only pending drafts can be approved"}
	}
	if accountID != nil && *accountID > 0 {
		if _, err := a.db.AccountByID(ctx, *accountID); err != nil {
			return store.Draft{}, nil, &serviceError{Status: http.StatusBadRequest, Code: "validation_error", Message: "account_id does not exist", Field: "account_id"}
		}
	}
	selected := make([]store.DraftRow, 0, len(draft.Rows))
	if len(rowIDs) > 0 {
		wanted := map[int64]bool{}
		for _, id := range rowIDs {
			wanted[id] = true
		}
		for _, row := range draft.Rows {
			if wanted[row.ID] {
				selected = append(selected, row)
				delete(wanted, row.ID)
			}
		}
		if len(wanted) > 0 {
			return store.Draft{}, nil, &serviceError{Status: http.StatusBadRequest, Code: "validation_error", Message: "one or more row_ids do not belong to this draft", Field: "row_ids"}
		}
	} else {
		for _, row := range draft.Rows {
			if row.Selected {
				selected = append(selected, row)
			}
		}
	}
	if len(selected) == 0 {
		return store.Draft{}, nil, &serviceError{Status: http.StatusUnprocessableEntity, Code: "no_rows_selected", Message: "no draft rows selected"}
	}
	for _, row := range selected {
		if row.Amount <= 0 || row.Amount > maxAmount {
			return store.Draft{}, nil, &serviceError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: "every selected row needs amount > 0", Field: "amount"}
		}
		if _, ok := parseDateStrict(row.Date); !ok {
			return store.Draft{}, nil, &serviceError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: "every selected row needs a valid date", Field: "date"}
		}
		if row.CategoryID == nil {
			return store.Draft{}, nil, &serviceError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: "every selected row needs a category", Field: "category_id"}
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	batchID := randomID("batch_")
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	defer tx.Rollback()
	ids := make([]int64, 0, len(selected))
	for _, row := range selected {
		account := int64(0)
		if accountID != nil && *accountID > 0 {
			account = *accountID
		} else if row.AccountID != nil {
			account = *row.AccountID
		}
		if account <= 0 {
			return store.Draft{}, nil, &serviceError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: "an account is required to approve a draft", Field: "account_id"}
		}
		txType := "expense"
		if row.Direction == "in" {
			txType = "income"
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO transactions (type, date, amount, account_id, category_id, note, merchant, source, batch_id, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, '', 'draft', ?, ?, ?)`,
			txType, row.Date, row.Amount, account, row.CategoryID, row.Description, batchID, now, now)
		if err != nil {
			return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
		}
		txID, _ := res.LastInsertId()
		ids = append(ids, txID)
		if _, err := tx.ExecContext(ctx, `UPDATE draft_rows SET transaction_id = ? WHERE id = ?`, txID, row.ID); err != nil {
			return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
		}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE drafts SET status = 'approved', approved_at = ?, batch_id = ? WHERE id = ?`, now, batchID, draftID); err != nil {
		return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if err := tx.Commit(); err != nil {
		return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	updated, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	transactions := make([]store.Transaction, 0, len(ids))
	for _, id := range ids {
		t, err := a.db.TransactionByID(ctx, id)
		if err != nil {
			return store.Draft{}, nil, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
		}
		transactions = append(transactions, t)
	}
	return updated, transactions, nil
}

func (a *App) handleRejectDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	draft, svcErr := a.rejectDraft(r.Context(), id)
	if svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.reject", Entity: "drafts", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft})
}

func (a *App) rejectDraft(ctx context.Context, draftID int64) (store.Draft, *serviceError) {
	draft, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		if isNoRows(err) {
			return store.Draft{}, &serviceError{Status: http.StatusNotFound, Code: "not_found", Message: "draft not found"}
		}
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if draft.Status == "approved" {
		return store.Draft{}, &serviceError{Status: http.StatusConflict, Code: "conflict", Message: "approved drafts must be rolled back, not rejected"}
	}
	if draft.Status != "rejected" {
		if _, err := a.db.ExecContext(ctx, `UPDATE drafts SET status = 'rejected' WHERE id = ?`, draftID); err != nil {
			return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
		}
	}
	updated, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	return updated, nil
}

func (a *App) handleRollbackDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	draft, svcErr := a.rollbackDraft(r.Context(), id)
	if svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "draft.rollback", Entity: "drafts", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft})
}

func (a *App) rollbackDraft(ctx context.Context, draftID int64) (store.Draft, *serviceError) {
	draft, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		if isNoRows(err) {
			return store.Draft{}, &serviceError{Status: http.StatusNotFound, Code: "not_found", Message: "draft not found"}
		}
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if draft.Status != "approved" || draft.BatchID == nil || *draft.BatchID == "" {
		return store.Draft{}, &serviceError{Status: http.StatusConflict, Code: "conflict", Message: "only an approved draft with a batch can be rolled back"}
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM transactions WHERE batch_id = ?`, *draft.BatchID); err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE draft_rows SET transaction_id = NULL WHERE draft_id = ?`, draftID); err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE drafts SET status = 'rolled_back', approved_at = NULL WHERE id = ?`, draftID); err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	if err := tx.Commit(); err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	updated, err := a.db.DraftByID(ctx, draftID)
	if err != nil {
		return store.Draft{}, &serviceError{Status: http.StatusInternalServerError, Code: "internal_error", Message: "internal server error"}
	}
	return updated, nil
}

func (a *App) writeInterpretError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errImageUnreadable):
		writeError(w, http.StatusUnprocessableEntity, "image_unreadable", "image could not be read", "image")
	case errors.Is(err, errNoTransactions):
		writeError(w, http.StatusUnprocessableEntity, "no_transactions", "no transactions could be extracted", "text")
	default:
		var svc *serviceError
		if errors.As(err, &svc) {
			writeServiceError(w, svc)
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error", "")
	}
}

func (a *App) writeServiceOrServer(w http.ResponseWriter, r *http.Request, err error) {
	var svc *serviceError
	if errors.As(err, &svc) {
		writeServiceError(w, svc)
		return
	}
	a.serverError(w, r, err)
}

func (a *App) attachmentBytes(attachment store.Attachment) ([]byte, error) {
	if !upload.ValidStoredName(attachment.StoredName) {
		return nil, errors.New("invalid stored attachment name")
	}
	return os.ReadFile(filepath.Join(a.cfg.UploadDir, attachment.StoredName))
}

func (a *App) deleteAttachment(ctx context.Context, id int64) error {
	attachment, err := a.db.AttachmentByID(ctx, id)
	if err != nil {
		if isNoRows(err) {
			return nil
		}
		return err
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		return err
	}
	return upload.Remove(a.cfg.UploadDir, attachment.StoredName)
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, upload.ErrTooLarge
	}
	return data, nil
}

func decodeImageBase64(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); strings.HasPrefix(s, "data:") && i >= 0 {
		s = s[i+1:]
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if data2, err2 := base64.RawStdEncoding.DecodeString(s); err2 == nil {
			return data2, nil
		}
		return nil, err
	}
	if int64(len(data)) > upload.MaxSize {
		return nil, upload.ErrTooLarge
	}
	return data, nil
}

func draftReply(draft store.Draft) string {
	total := int64(0)
	for _, row := range draft.Rows {
		total += row.Amount
	}
	return fmt.Sprintf("Draft #%d: %d transaksi terdeteksi (Rp %s). Tinjau lalu setujui.", draft.ID, len(draft.Rows), formatRupiah(total))
}
