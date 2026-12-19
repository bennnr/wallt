package api

import (
	"net/http"
	"os"
)

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *App) handleReady(w http.ResponseWriter, r *http.Request) {
	if err := a.db.PingContext(r.Context()); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error"})
		return
	}
	f, err := os.CreateTemp(a.cfg.UploadDir, ".ready-*")
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error"})
		return
	}
	name := f.Name()
	f.Close()
	_ = os.Remove(name)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
