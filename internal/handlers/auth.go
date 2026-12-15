package handlers

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"rsc.io/qr"

	"xpense/internal/auth"
	"xpense/internal/db"
	"xpense/internal/models"
)

const (
	sessionCookie = "xpense_session"
	issuer        = "XPense"
	pendingTTL    = 15 * time.Minute
	failWindow    = 15 * time.Minute
	failsPerIP    = 5
	failsGlobal   = 30
	maxPending    = 20
)

type pendingSetup struct {
	name, phone, secret, invite string
	asAdmin                     bool
	userID                      int64
	expires                     time.Time
}

type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) recent(key string, now time.Time) []time.Time {
	var keep []time.Time
	for _, t := range l.fails[key] {
		if now.Sub(t) < failWindow {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = keep
	}
	return keep
}

func (l *limiter) sweep(now time.Time) {
	for key := range l.fails {
		l.recent(key, now)
	}
}

func (l *limiter) blocked(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent("ip:"+ip, now)) >= failsPerIP || len(l.recent("all", now)) >= failsGlobal
}

func (l *limiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.fails) > 1000 {
		l.sweep(now)
	}
	l.fails["ip:"+ip] = append(l.recent("ip:"+ip, now), now)
	l.fails["all"] = append(l.recent("all", now), now)
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, "ip:"+ip)
}

type Auth struct {
	SetupToken string
	mu         sync.Mutex
	pending    map[string]pendingSetup
	lim        limiter
	verifyMu   sync.Mutex
}

func NewAuth(setupToken string) *Auth {
	return &Auth{SetupToken: setupToken, pending: map[string]pendingSetup{}, lim: limiter{fails: map[string][]time.Time{}}}
}

func proxyClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ip := forwardedIP(r.Header); ip != "" {
			r.RemoteAddr = net.JoinHostPort(ip, "0")
		}
		next.ServeHTTP(w, r)
	})
}

func forwardedIP(h http.Header) string {
	if xff := h.Values("X-Forwarded-For"); len(xff) > 0 {
		hops := strings.Split(xff[len(xff)-1], ",")
		if ip := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); ip != nil {
			return ip.String()
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(h.Get("X-Real-IP"))); ip != nil {
		return ip.String()
	}
	return ""
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func secureRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", Expires: exp,
		HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode,
	})
}

type statusView struct {
	SetupRequired      bool       `json:"setup_required"`
	Authenticated      bool       `json:"authenticated"`
	SetupTokenRequired bool       `json:"setup_token_required"`
	Phone              string     `json:"phone,omitempty"`
	User               *db.User   `json:"user,omitempty"`
	Family             *db.Family `json:"family"`
}

func (a *API) status(r *http.Request, u *db.User) (statusView, error) {
	ready, err := a.Core.AdminReady(r.Context())
	if err != nil {
		return statusView{}, err
	}
	out := statusView{SetupRequired: !ready, SetupTokenRequired: a.Auth.SetupToken != ""}
	if u == nil {
		if c, err := r.Cookie(sessionCookie); err == nil {
			if su, err := a.Core.SessionUser(r.Context(), c.Value, time.Now()); err == nil {
				u = &su
			}
		}
	}
	if u != nil {
		out.Authenticated, out.User, out.Phone = true, u, u.Phone
		if out.Family, err = a.Core.FamilyOf(r.Context(), u.ID); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (a *API) authStatus(w http.ResponseWriter, r *http.Request) {
	out, err := a.status(r, nil)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) inviteInfo(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	ip := clientIP(r)
	if a.Auth.lim.blocked(ip, now) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много попыток — подождите 15 минут"})
		return
	}
	inv, err := a.Core.Invite(r.Context(), chi.URLParam(r, "token"), now)
	if err != nil {
		a.Auth.lim.fail(ip, now)
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func (a *API) setupStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string `json:"name"`
		Phone      string `json:"phone"`
		SetupToken string `json:"setup_token"`
		Invite     string `json:"invite"`
		Password   string `json:"password"`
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
	p := pendingSetup{invite: in.Invite, asAdmin: in.Invite == "", expires: now.Add(pendingTTL)}
	if p.asAdmin {
		if a.Auth.SetupToken != "" && subtle.ConstantTimeCompare([]byte(in.SetupToken), []byte(a.Auth.SetupToken)) != 1 {
			a.Auth.lim.fail(ip, now)
			writeError(w, r, models.Invalid("неверный код установки (XPENSE_SETUP_TOKEN)"))
			return
		}
		if ready, err := a.Core.AdminReady(r.Context()); err != nil {
			writeError(w, r, err)
			return
		} else if ready {
			writeError(w, r, models.Conflict("аккаунт администратора уже создан — войдите или попросите ссылку-приглашение"))
			return
		}
	} else {
		inv, err := a.Core.Invite(r.Context(), in.Invite, now)
		if err != nil {
			a.Auth.lim.fail(ip, now)
			writeError(w, r, err)
			return
		}
		if inv.Kind == db.InviteReset && strings.TrimSpace(in.Name) == "" {
			in.Name = inv.UserName
		}
	}
	name := strings.TrimSpace(in.Name)
	if name != "" || !p.asAdmin {
		var err error
		if name, err = db.CleanName(in.Name); err != nil {
			writeError(w, r, err)
			return
		}
	}
	phone, ok := auth.NormalizePhone(in.Phone)
	if !ok {
		writeError(w, r, models.Invalid("введите номер телефона, например +7 999 123-45-67"))
		return
	}
	if u, err := a.Core.UserByPhone(r.Context(), phone); err == nil && u.Active() {
		writeError(w, r, models.Conflict("этот номер уже зарегистрирован — войдите"))
		return
	}
	p.name, p.phone = name, phone
	if in.Password != "" {
		hash, err := newPasswordHash(in.Password)
		if err != nil {
			writeError(w, r, err)
			return
		}
		u, err := a.Core.Enroll(r.Context(), db.Enrollment{Name: p.name, Phone: p.phone, PasswordHash: hash, Invite: p.invite, AsAdmin: p.asAdmin}, now)
		if err != nil {
			writeError(w, r, err)
			return
		}
		a.startSession(w, r, u)
		return
	}
	p.secret = auth.NewSecret()
	a.offerTOTP(w, r, p)
}

func newPasswordHash(password string) (string, error) {
	if n := len([]rune(password)); n < auth.MinPasswordLen {
		return "", models.Invalid("пароль короче %d символов", auth.MinPasswordLen)
	} else if n > auth.MaxPasswordLen {
		return "", models.Invalid("пароль длиннее %d символов", auth.MaxPasswordLen)
	}
	return auth.HashPassword(password)
}

func (a *API) offerTOTP(w http.ResponseWriter, r *http.Request, p pendingSetup) {
	now := time.Now()
	uri := auth.URI(p.secret, p.phone, issuer)
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		writeError(w, r, err)
		return
	}
	code.Scale = 6
	id := auth.NewToken()
	a.Auth.mu.Lock()
	for k, old := range a.Auth.pending {
		if now.After(old.expires) {
			delete(a.Auth.pending, k)
		}
	}
	if len(a.Auth.pending) >= maxPending {
		a.Auth.mu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много незавершённых попыток — подождите 15 минут"})
		return
	}
	a.Auth.pending[id] = p
	a.Auth.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{
		"pending_id": id,
		"phone":      p.phone,
		"secret":     p.secret,
		"uri":        uri,
		"qr":         "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()),
	})
}

func (a *API) setupFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PendingID string `json:"pending_id"`
		Code      string `json:"code"`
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
	a.Auth.mu.Lock()
	p, ok := a.Auth.pending[in.PendingID]
	a.Auth.mu.Unlock()
	if !ok || p.userID != 0 || now.After(p.expires) {
		writeError(w, r, models.Invalid("время настройки истекло — начните заново"))
		return
	}
	step, ok := auth.Verify(p.secret, in.Code, now)
	if !ok {
		a.Auth.lim.fail(ip, now)
		writeError(w, r, models.Invalid("код не подошёл — проверьте, что время на телефоне точное, и введите новый код"))
		return
	}
	u, err := a.Core.Enroll(r.Context(), db.Enrollment{Name: p.name, Phone: p.phone, Secret: p.secret, Step: step, Invite: p.invite, AsAdmin: p.asAdmin}, now)
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.Auth.mu.Lock()
	delete(a.Auth.pending, in.PendingID)
	a.Auth.mu.Unlock()
	a.startSession(w, r, u)
}

func (a *API) startSession(w http.ResponseWriter, r *http.Request, u db.User) {
	token, exp, err := a.Core.CreateSession(r.Context(), u.ID, time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	setSessionCookie(w, r, token, exp)
	out, err := a.status(r, &u)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

var dummyHash = sync.OnceValue(func() string {
	h, _ := auth.HashPassword(auth.NewToken())
	return h
})

func (a *API) attempt(w http.ResponseWriter, r *http.Request, check func(now time.Time) (string, int, error)) bool {
	a.Auth.verifyMu.Lock()
	defer a.Auth.verifyMu.Unlock()
	now := time.Now()
	ip := clientIP(r)
	if a.Auth.lim.blocked(ip, now) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много неудачных попыток — подождите 15 минут"})
		return false
	}
	msg, status, err := check(now)
	if err != nil {
		writeError(w, r, err)
		return false
	}
	if msg != "" {
		a.Auth.lim.fail(ip, now)
		writeJSON(w, status, map[string]string{"error": msg})
		return false
	}
	a.Auth.lim.reset(ip)
	return true
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone    string `json:"phone"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	bad := "неверный номер или код"
	if in.Password != "" {
		bad = "неверный номер или пароль"
	}
	var u db.User
	ok := a.attempt(w, r, func(now time.Time) (string, int, error) {
		phone, valid := auth.NormalizePhone(in.Phone)
		if valid {
			var err error
			if u, err = a.Core.UserByPhone(r.Context(), phone); err != nil && !errors.Is(err, models.ErrNotFound) {
				return "", 0, err
			}
		}
		if in.Password != "" {
			hash := u.PasswordHash
			if hash == "" {
				hash = dummyHash()
			}
			if !auth.CheckPassword(hash, in.Password) || !u.HasPassword {
				return bad, http.StatusUnauthorized, nil
			}
			return "", 0, nil
		}
		if !u.HasTOTP {
			return bad, http.StatusUnauthorized, nil
		}
		step, match := auth.Verify(u.Secret, in.Code, now)
		if !match {
			return bad, http.StatusUnauthorized, nil
		}
		fresh, err := a.Core.UseStep(r.Context(), u.ID, step)
		if err != nil {
			return "", 0, err
		}
		if !fresh {
			return "этот код уже использован — дождитесь следующего", http.StatusUnauthorized, nil
		}
		return "", 0, nil
	})
	if ok {
		a.startSession(w, r, u)
	}
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.Core.DeleteSession(r.Context(), c.Value); err != nil {
			writeError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) updateMe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	u := userFrom(r)
	if err := a.Core.SetName(r.Context(), u.ID, in.Name); err != nil {
		writeError(w, r, err)
		return
	}
	u, err := a.Core.User(r.Context(), u.ID)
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

func displayName(u db.User) string {
	if u.Name != "" {
		return u.Name
	}
	if len(u.Phone) >= 4 {
		return fmt.Sprintf("Участник …%s", u.Phone[len(u.Phone)-4:])
	}
	return "Участник"
}
