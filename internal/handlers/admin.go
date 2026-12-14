package handlers

import (
	"net/http"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

func (a *API) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.Core.Users(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (a *API) createUserInvite(w http.ResponseWriter, r *http.Request) {
	token, exp, err := a.Core.CreateRegisterInvite(r.Context(), userFrom(r).ID, time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inviteLink{Token: token, ExpiresAt: exp})
}

func (a *API) resetUserLogin(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if id == userFrom(r).ID {
		writeError(w, r, models.Invalid("свой вход сбрасывается командой xpense reset-auth на сервере"))
		return
	}
	if err := a.Core.ResetLogin(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	token, exp, err := a.Core.CreateResetInvite(r.Context(), userFrom(r).ID, id, time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inviteLink{Token: token, ExpiresAt: exp})
}

func (a *API) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	u, err := a.Core.User(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	dissolved, err := a.Core.DeleteUser(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.dropFamilyBudget(r.Context(), dissolved)
	a.dropBudget(r.Context(), db.PersonalKey(u))
	w.WriteHeader(http.StatusNoContent)
}
