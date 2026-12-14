package handlers

import (
	"context"
	"log"
	"net/http"
	"time"

	"xpense/internal/db"
)

type inviteLink struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
}

func (a *API) getFamily(w http.ResponseWriter, r *http.Request) {
	fam, err := a.Core.FamilyOf(r.Context(), userFrom(r).ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"family": fam})
}

func (a *API) familyName(r *http.Request) (string, error) {
	var in struct {
		Name string `json:"name"`
	}
	err := decode(r, &in)
	return in.Name, err
}

func (a *API) createFamily(w http.ResponseWriter, r *http.Request) {
	name, err := a.familyName(r)
	if err == nil {
		err = a.Core.CreateFamily(r.Context(), userFrom(r).ID, name)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.getFamily(w, r)
}

func (a *API) renameFamily(w http.ResponseWriter, r *http.Request) {
	name, err := a.familyName(r)
	if err == nil {
		err = a.Core.RenameFamily(r.Context(), userFrom(r).ID, name)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.getFamily(w, r)
}

func (a *API) joinFamily(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Invite string `json:"invite"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	now := time.Now()
	ip := clientIP(r)
	if a.Auth.lim.blocked(ip, now) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много попыток — подождите 15 минут"})
		return
	}
	if err := a.Core.JoinFamily(r.Context(), userFrom(r).ID, in.Invite, now); err != nil {
		a.Auth.lim.fail(ip, now)
		writeError(w, r, err)
		return
	}
	a.getFamily(w, r)
}

func (a *API) createFamilyInvite(w http.ResponseWriter, r *http.Request) {
	token, exp, err := a.Core.CreateFamilyInvite(r.Context(), userFrom(r).ID, time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inviteLink{Token: token, ExpiresAt: exp})
}

func (a *API) revokeFamilyInvite(w http.ResponseWriter, r *http.Request) {
	if err := a.Core.RevokeFamilyInvites(r.Context(), userFrom(r).ID); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) leaveFamily(w http.ResponseWriter, r *http.Request) {
	dissolved, err := a.Core.LeaveFamily(r.Context(), userFrom(r).ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.dropFamilyBudget(r.Context(), dissolved)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) dissolveFamily(w http.ResponseWriter, r *http.Request) {
	id, err := a.Core.DissolveFamily(r.Context(), userFrom(r).ID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.dropFamilyBudget(r.Context(), id)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) removeMember(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err == nil {
		err = a.Core.RemoveMember(r.Context(), userFrom(r).ID, id)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.getFamily(w, r)
}

func (a *API) dropFamilyBudget(ctx context.Context, familyID int64) {
	if familyID == 0 {
		return
	}
	a.dropBudget(ctx, db.FamilyKey(familyID))
}

func (a *API) dropBudget(ctx context.Context, key string) {
	if a.BackupDir != "" {
		if st, err := a.Budgets.Get(ctx, key); err == nil {
			if err := st.Archive(ctx, a.BackupDir, key); err != nil {
				log.Printf("archive %s: %v", key, err)
			}
		}
	}
	if err := a.Budgets.Remove(key); err != nil {
		log.Printf("remove budget %s: %v", key, err)
	}
}
