package api

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"wallt/server/internal/store"
	"wallt/server/internal/upload"
)

func (a *App) handleBotListDrafts(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	status := "pending"
	if _, ok := r.URL.Query()["status"]; ok {
		status = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	}
	if status != "" {
		switch status {
		case "pending", "approved", "rejected", "rolled_back":
		default:
			validationError(w, "invalid status", "status")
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

func (a *App) handleBotApproveDraft(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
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
	draft, transactions, svcErr := a.approveDraft(r.Context(), id, req.RowIDs, req.AccountID)
	if svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft, "transactions": transactions})
}

func (a *App) handleBotRejectDraft(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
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
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft})
}

func (a *App) handleBotPatchRow(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	draftID, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid draft id", "id")
		return
	}
	rowID, ok := parseID(r, "rowId")
	if !ok {
		validationError(w, "invalid row id", "rowId")
		return
	}
	var patch draftRowPatch
	if err := a.decodeJSON(w, r, &patch, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	patch.ID = rowID
	field, msg, err := a.updateDraftRows(r.Context(), draftID, []draftRowPatch{patch})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if field != "" {
		validationError(w, msg, field)
		return
	}
	draft, err := a.db.DraftByID(r.Context(), draftID)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "draft not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	for _, row := range draft.Rows {
		if row.ID == rowID {
			writeJSON(w, http.StatusOK, map[string]any{"row": row})
			return
		}
	}
	notFound(w, "draft row not found")
}

func (a *App) handleBotAccounts(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	accounts, err := a.db.ListAccountsFlow(r.Context(), a.currentMonth())
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, accounts)
}

func (a *App) handleBotCategories(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kind != "" && !validCategoryKind(kind) {
		validationError(w, "kind must be expense, income, or saving", "kind")
		return
	}
	categories, err := a.db.ListCategories(r.Context(), kind, false)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, categories)
}

func (a *App) handleBotSummary(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	month := strings.TrimSpace(r.URL.Query().Get("month"))
	if month == "" {
		month = a.currentMonth()
	}
	month, ok := parseMonthStrict(month)
	if !ok {
		validationError(w, "month must be YYYY-MM", "month")
		return
	}
	data, err := a.buildDashboard(r, month, nil)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, data.Summary)
}

type botTodaySummary struct {
	Income  int64 `json:"income"`
	Expense int64 `json:"expense"`
	Bills   int64 `json:"bills"`
	Saving  int64 `json:"saving"`
	Net     int64 `json:"net"`
}

func (a *App) handleBotToday(w http.ResponseWriter, r *http.Request) {
	if _, svcErr := a.botOwner(r); svcErr != nil {
		writeServiceError(w, svcErr)
		return
	}
	date := a.today()
	var summary botTodaySummary
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT
		 COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'bill' THEN amount ELSE 0 END), 0),
		 COALESCE(SUM(CASE WHEN type = 'saving' THEN amount ELSE 0 END), 0)
		 FROM transactions WHERE date = ?`, date).
		Scan(&summary.Income, &summary.Expense, &summary.Bills, &summary.Saving); err != nil {
		a.serverError(w, r, err)
		return
	}
	summary.Net = summary.Income - summary.Expense - summary.Bills - summary.Saving
	transactions, _, err := a.db.ListTransactions(r.Context(), store.TransactionFilter{
		From: date, To: date, Limit: 50,
	})
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	note := ""
	err = a.db.QueryRowContext(r.Context(), `SELECT note FROM day_notes WHERE date = ?`, date).Scan(&note)
	if err != nil && err != sql.ErrNoRows {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"date":         date,
		"summary":      summary,
		"transactions": transactions,
		"day_note":     note,
	})
}

func (a *App) handleBotInterpret(w http.ResponseWriter, r *http.Request) {
	headerID, headerErr := botHeaderID(r)
	if headerErr == nil {
		if _, svcErr := a.botOwnerByTelegramID(r, headerID); svcErr != nil {
			writeServiceError(w, svcErr)
			return
		}
	}
	var req struct {
		TelegramUserID int64  `json:"telegram_user_id"`
		ChatID         int64  `json:"chat_id"`
		Text           string `json:"text"`
		ImageBase64    string `json:"image_base64"`
		MIME           string `json:"mime"`
		OCRText        string `json:"ocr_text"`
		Caption        string `json:"caption"`
	}
	if err := a.decodeJSON(w, r, &req, 24<<20); err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large", "")
			return
		}
		validationError(w, err.Error(), "")
		return
	}
	telegramID := headerID
	if headerErr != nil {
		telegramID = req.TelegramUserID
	}
	if telegramID <= 0 {
		validationError(w, "X-Telegram-Id header or telegram_user_id is required", "telegram_user_id")
		return
	}
	if headerErr != nil {
		if _, svcErr := a.botOwnerByTelegramID(r, telegramID); svcErr != nil {
			writeServiceError(w, svcErr)
			return
		}
	}

	var draft store.Draft
	var err error
	if strings.TrimSpace(req.ImageBase64) != "" {
		data, decodeErr := decodeImageBase64(req.ImageBase64)
		if decodeErr != nil {
			if errors.Is(decodeErr, upload.ErrTooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "image must be 10 MB or smaller", "image_base64")
				return
			}
			validationError(w, "image_base64 is not valid base64", "image_base64")
			return
		}
		mime, ext, ok := upload.Detect(data)
		if !ok {
			writeError(w, http.StatusUnprocessableEntity, "unsupported_file_type", "unsupported file type", "image_base64")
			return
		}
		rows, rawText, rowsErr := a.rowsFromImage(r.Context(), data, mime, req.OCRText, req.Caption)
		if rowsErr != nil {
			a.writeInterpretError(w, rowsErr)
			return
		}
		attachment, saveErr := a.saveAttachmentBytes(r.Context(), "telegram"+ext, data, mime)
		if saveErr != nil {
			a.serverError(w, r, saveErr)
			return
		}
		attachmentID := attachment.ID
		draft, err = a.createDraft(r.Context(), "bot:image", rawText, &attachmentID, rows)
		if err != nil {
			_ = a.deleteAttachment(r.Context(), attachment.ID)
			a.writeServiceOrServer(w, r, err)
			return
		}
	} else {
		text := strings.TrimSpace(req.Text)
		if text == "" {
			text = strings.TrimSpace(req.Caption)
		}
		if text == "" {
			validationError(w, "text or image_base64 is required", "text")
			return
		}
		rows, rowsErr := a.rowsFromText(r.Context(), text)
		if rowsErr != nil {
			a.writeInterpretError(w, rowsErr)
			return
		}
		draft, err = a.createDraft(r.Context(), "bot:text", text, nil, rows)
		if err != nil {
			a.writeServiceOrServer(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": draft, "reply": draftReply(draft)})
}
