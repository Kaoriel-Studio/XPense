package handlers

import (
	"net/http"
	"time"

	"xpense/internal/auth"
	"xpense/internal/db"
	"xpense/internal/models"
)

type identityProof struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (a *API) confirmIdentity(w http.ResponseWriter, r *http.Request, u db.User, proof identityProof) bool {
	return a.attempt(w, r, func(now time.Time) (string, int, error) {
		const bad = "неверный пароль или код"
		if proof.Password != "" {
			if u.HasPassword && auth.CheckPassword(u.PasswordHash, proof.Password) {
				return "", 0, nil
			}
			return bad, http.StatusBadRequest, nil
		}
		if !u.HasTOTP {
			return bad, http.StatusBadRequest, nil
		}
		step, ok := auth.Verify(u.Secret, proof.Code, now)
		if !ok {
			return bad, http.StatusBadRequest, nil
		}
		fresh, err := a.Core.UseStep(r.Context(), u.ID, step)
		if err != nil {
			return "", 0, err
		}
		if !fresh {
			return "этот код уже использован — дождитесь следующего", http.StatusBadRequest, nil
		}
		return "", 0, nil
	})
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *API) writeAccount(w http.ResponseWriter, r *http.Request, userID int64) {
	u, err := a.Core.User(r.Context(), userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.status(r, &u)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		identityProof
		NewPassword string `json:"new_password"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	hash, err := newPasswordHash(in.NewPassword)
	if err != nil {
		writeError(w, r, err)
		return
	}
	u := userFrom(r)
	if !a.confirmIdentity(w, r, u, in.identityProof) {
		return
	}
	if err := a.Core.SetPassword(r.Context(), u.ID, hash, sessionToken(r)); err != nil {
		writeError(w, r, err)
		return
	}
	a.writeAccount(w, r, u.ID)
}

func (a *API) totpStart(w http.ResponseWriter, r *http.Request) {
	var in identityProof
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	u := userFrom(r)
	if !a.confirmIdentity(w, r, u, in) {
		return
	}
	a.offerTOTP(w, r, pendingSetup{userID: u.ID, phone: u.Phone, secret: auth.NewSecret(), expires: time.Now().Add(pendingTTL)})
}

func (a *API) totpConfirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PendingID string `json:"pending_id"`
		Code      string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	u := userFrom(r)
	a.Auth.mu.Lock()
	p, ok := a.Auth.pending[in.PendingID]
	a.Auth.mu.Unlock()
	if !ok || p.userID != u.ID || time.Now().After(p.expires) {
		writeError(w, r, models.Invalid("время настройки истекло — начните заново"))
		return
	}
	var step int64
	if !a.attempt(w, r, func(now time.Time) (string, int, error) {
		s, match := auth.Verify(p.secret, in.Code, now)
		if !match {
			return "код не подошёл — проверьте, что время на телефоне точное, и введите новый код", http.StatusBadRequest, nil
		}
		step = s
		return "", 0, nil
	}) {
		return
	}
	if err := a.Core.SetTOTP(r.Context(), u.ID, p.secret, step, sessionToken(r)); err != nil {
		writeError(w, r, err)
		return
	}
	a.Auth.mu.Lock()
	delete(a.Auth.pending, in.PendingID)
	a.Auth.mu.Unlock()
	a.writeAccount(w, r, u.ID)
}

func (a *API) totpDisable(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	u := userFrom(r)
	if !u.HasPassword {
		writeError(w, r, models.Invalid("сначала задайте пароль — иначе войти будет нечем"))
		return
	}
	if in.Password == "" {
		writeError(w, r, models.Invalid("для отключения введите пароль"))
		return
	}
	if !a.confirmIdentity(w, r, u, identityProof{Password: in.Password}) {
		return
	}
	if err := a.Core.DisableTOTP(r.Context(), u.ID, sessionToken(r)); err != nil {
		writeError(w, r, err)
		return
	}
	a.writeAccount(w, r, u.ID)
}
