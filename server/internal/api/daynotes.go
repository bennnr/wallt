package api

import (
	"net/http"
	"strings"
	"time"

	"wallt/server/internal/store"
)

func (a *App) handleListDayNotes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from := strings.TrimSpace(q.Get("from"))
	to := strings.TrimSpace(q.Get("to"))
	args := make([]any, 0, 2)
	sqlText := `SELECT date, note FROM day_notes WHERE 1=1`
	if from != "" {
		v, ok := parseDateStrict(from)
		if !ok {
			validationError(w, "from must be YYYY-MM-DD", "from")
			return
		}
		sqlText += ` AND date >= ?`
		args = append(args, v)
	}
	if to != "" {
		v, ok := parseDateStrict(to)
		if !ok {
			validationError(w, "to must be YYYY-MM-DD", "to")
			return
		}
		sqlText += ` AND date <= ?`
		args = append(args, v)
	}
	if from != "" && to != "" && from > to {
		validationError(w, "from must not be after to", "from")
		return
	}
	sqlText += ` ORDER BY date`
	rows, err := a.db.QueryContext(r.Context(), sqlText, args...)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	defer rows.Close()
	out := make([]store.DayNote, 0)
	for rows.Next() {
		var n store.DayNote
		if err := rows.Scan(&n.Date, &n.Note); err != nil {
			a.serverError(w, r, err)
			return
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) handlePutDayNote(w http.ResponseWriter, r *http.Request) {
	date, ok := parseDateStrict(r.PathValue("date"))
	if !ok {
		validationError(w, "date must be YYYY-MM-DD", "date")
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := a.decodeJSON(w, r, &req, 64<<10); err != nil {
		validationError(w, err.Error(), "")
		return
	}
	note, ok := trimString(req.Note, 2000)
	if !ok {
		validationError(w, "note is too long", "note")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.ExecContext(r.Context(),
		`INSERT INTO day_notes (date, note, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(date) DO UPDATE SET note = excluded.note, updated_at = excluded.updated_at`,
		date, note, now); err != nil {
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "day_note.upsert", Entity: "day_notes"})
	writeJSON(w, http.StatusOK, store.DayNote{Date: date, Note: note})
}
