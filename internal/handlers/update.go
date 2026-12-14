package handlers

import (
	"errors"
	"net/http"

	"xpense/internal/update"
)

func (a *API) updateStatus(w http.ResponseWriter, r *http.Request) {
	st, err := a.Updater.Status()
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *API) requestUpdate(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st, err := a.Updater.Status()
		if err != nil {
			writeError(w, r, err)
			return
		}
		if !st.Enabled {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "служба обновлений не установлена на сервере"})
			return
		}
		if st.Pending || st.State == update.StateUpdating || st.State == update.StateChecking {
			writeBusy(w)
			return
		}
		if action == update.ActionApply && a.BackupDir != "" {
			if err := a.Budgets.Snapshot(r.Context(), a.BackupDir); err != nil {
				writeError(w, r, err)
				return
			}
		}
		if err := a.Updater.Request(action); err != nil {
			if errors.Is(err, update.ErrBusy) {
				writeBusy(w)
				return
			}
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "requested"})
	}
}

func writeBusy(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": "обновление уже выполняется"})
}
