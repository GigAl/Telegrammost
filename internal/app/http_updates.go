package app

import (
	"net/http"

	"telegrammost/internal/buildinfo"
)

func (a *app) version(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, map[string]string{"version": buildinfo.Version})
}

func (a *app) checkUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.updates == nil {
		http.Error(w, "Проверка обновлений недоступна", http.StatusServiceUnavailable)
		return
	}
	result, err := a.updates.Check(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, result)
}
