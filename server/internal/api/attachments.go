package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"wallt/server/internal/store"
	"wallt/server/internal/upload"
)

func (a *App) handleCreateAttachment(w http.ResponseWriter, r *http.Request) {
	file, header, err := a.multipartFile(w, r)
	if err != nil {
		if errors.Is(err, errBodyTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "file must be 10 MB or smaller", "")
			return
		}
		validationError(w, err.Error(), "file")
		return
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	data, err := io.ReadAll(io.LimitReader(file, upload.MaxSize+1))
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if int64(len(data)) > upload.MaxSize {
		writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "file must be 10 MB or smaller", "")
		return
	}
	attachment, err := a.saveAttachmentBytes(r.Context(), header.Filename, data, header.ContentType)
	if err != nil {
		if errors.Is(err, upload.ErrUnsupportedType) || errors.Is(err, upload.ErrMIMEConflict) {
			writeError(w, http.StatusUnprocessableEntity, "unsupported_file_type", err.Error(), "file")
			return
		}
		a.serverError(w, r, err)
		return
	}
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "attachment.create", Entity: "attachments", EntityID: attachment.ID})
	writeJSON(w, http.StatusCreated, attachment.View())
}

func (a *App) multipartFile(w http.ResponseWriter, r *http.Request) (multipartFile, *multipartHeader, error) {
	r.Body = http.MaxBytesReader(w, r.Body, upload.MaxSize+1<<20)
	if err := r.ParseMultipartForm(upload.MaxSize + 1<<20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, nil, errBodyTooLarge
		}
		return nil, nil, errors.New("multipart form with a file field is required")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		return nil, nil, errors.New("file field is required")
	}
	return file, &multipartHeader{ContentType: header.Header.Get("Content-Type"), Filename: header.Filename}, nil
}

type multipartFile = interface {
	io.Reader
	io.Closer
}

type multipartHeader struct {
	ContentType string
	Filename    string
}

func (a *App) saveAttachmentBytes(ctx context.Context, originalName string, data []byte, declaredMIME string) (store.Attachment, error) {
	saved, err := upload.Save(a.cfg.UploadDir, originalName, data, declaredMIME)
	if err != nil {
		return store.Attachment{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := a.db.ExecContext(ctx,
		`INSERT INTO attachments (stored_name, original_name, mime, size, created_at) VALUES (?, ?, ?, ?, ?)`,
		saved.StoredName, saved.OriginalName, saved.MIME, saved.Size, now)
	if err != nil {
		_ = os.Remove(filepath.Join(a.cfg.UploadDir, saved.StoredName))
		return store.Attachment{}, err
	}
	id, _ := res.LastInsertId()
	return a.db.AttachmentByID(ctx, id)
}

func (a *App) handleDeleteAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "id")
	if !ok {
		validationError(w, "invalid attachment id", "id")
		return
	}
	attachment, err := a.db.AttachmentByID(r.Context(), id)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "attachment not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	if _, err := a.db.ExecContext(r.Context(), `DELETE FROM attachments WHERE id = ?`, id); err != nil {
		a.serverError(w, r, err)
		return
	}
	_ = upload.Remove(a.cfg.UploadDir, attachment.StoredName)
	user, _ := userFrom(r.Context())
	_ = a.db.Audit(r.Context(), &user.ID, store.AuditEntry{Action: "attachment.delete", Entity: "attachments", EntityID: id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) handleServeUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !upload.ValidStoredName(name) {
		notFound(w, "file not found")
		return
	}
	attachment, err := a.db.AttachmentByName(r.Context(), name)
	if err != nil {
		if isNoRows(err) {
			notFound(w, "file not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	path := filepath.Join(a.cfg.UploadDir, attachment.StoredName)
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			notFound(w, "file not found")
			return
		}
		a.serverError(w, r, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", attachment.MIME)
	w.Header().Set("Content-Disposition", `inline; filename="`+attachment.OriginalName+`"`)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, attachment.OriginalName, info.ModTime(), f)
}
