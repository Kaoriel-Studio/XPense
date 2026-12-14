package handlers

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"xpense/internal/auth"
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
	phone, secret string
	expires       time.Time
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

func (a *API) authStatus(w http.ResponseWriter, r *http.Request) {
	has, err := a.Store.HasUser(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := map[string]any{"setup_required": !has, "authenticated": false, "setup_token_required": a.Auth.SetupToken != ""}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if phone, err := a.Store.SessionUser(r.Context(), c.Value, time.Now()); err == nil {
			out["authenticated"], out["phone"] = true, phone
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) setupStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone      string `json:"phone"`
		SetupToken string `json:"setup_token"`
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
	if a.Auth.SetupToken != "" && subtle.ConstantTimeCompare([]byte(in.SetupToken), []byte(a.Auth.SetupToken)) != 1 {
		a.Auth.lim.fail(ip, now)
		writeError(w, r, models.Invalid("неверный код установки (XPENSE_SETUP_TOKEN)"))
		return
	}
	if has, err := a.Store.HasUser(r.Context()); err != nil {
		writeError(w, r, err)
		return
	} else if has {
		writeError(w, r, models.Conflict("аккаунт уже создан — войдите"))
		return
	}
	phone, ok := auth.NormalizePhone(in.Phone)
	if !ok {
		writeError(w, r, models.Invalid("введите номер телефона, например +7 999 123-45-67"))
		return
	}
	secret := auth.NewSecret()
	uri := auth.URI(secret, phone, issuer)
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		writeError(w, r, err)
		return
	}
	code.Scale = 6
	id := auth.NewToken()
	a.Auth.mu.Lock()
	for k, p := range a.Auth.pending {
		if now.After(p.expires) {
			delete(a.Auth.pending, k)
		}
	}
	if len(a.Auth.pending) >= maxPending {
		a.Auth.mu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много незавершённых попыток — подождите 15 минут"})
		return
	}
	a.Auth.pending[id] = pendingSetup{phone: phone, secret: secret, expires: now.Add(pendingTTL)}
	a.Auth.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{
		"pending_id": id,
		"phone":      phone,
		"secret":     secret,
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
	if !ok || now.After(p.expires) {
		writeError(w, r, models.Invalid("время настройки истекло — начните заново"))
		return
	}
	step, ok := auth.Verify(p.secret, in.Code, now)
	if !ok {
		a.Auth.lim.fail(ip, now)
		writeError(w, r, models.Invalid("код не подошёл — проверьте, что время на телефоне точное, и введите новый код"))
		return
	}
	u, err := a.Store.CreateUser(r.Context(), p.phone, p.secret, step)
	if err != nil {
		writeError(w, r, err)
		return
	}
	a.Auth.mu.Lock()
	delete(a.Auth.pending, in.PendingID)
	a.Auth.mu.Unlock()
	a.startSession(w, r, u.ID, u.Phone)
}

func (a *API) startSession(w http.ResponseWriter, r *http.Request, userID int64, phone string) {
	token, exp, err := a.Store.CreateSession(r.Context(), userID, time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	setSessionCookie(w, r, token, exp)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "phone": phone})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	now := time.Now()
	ip := clientIP(r)
	if a.Auth.lim.blocked(ip, now) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "слишком много неудачных попыток — подождите 15 минут"})
		return
	}
	bad := func() {
		a.Auth.lim.fail(ip, now)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "неверный номер или код"})
	}
	phone, ok := auth.NormalizePhone(in.Phone)
	if !ok {
		bad()
		return
	}
	u, err := a.Store.UserByPhone(r.Context(), phone)
	if errors.Is(err, models.ErrNotFound) {
		bad()
		return
	} else if err != nil {
		writeError(w, r, err)
		return
	}
	step, ok := auth.Verify(u.Secret, in.Code, now)
	if !ok {
		bad()
		return
	}
	if fresh, err := a.Store.UseStep(r.Context(), u.ID, step); err != nil {
		writeError(w, r, err)
		return
	} else if !fresh {
		a.Auth.lim.fail(ip, now)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "этот код уже использован — дождитесь следующего"})
		return
	}
	a.Auth.lim.reset(ip)
	a.startSession(w, r, u.ID, u.Phone)
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.Store.DeleteSession(r.Context(), c.Value); err != nil {
			writeError(w, r, err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			if _, err = a.Store.SessionUser(r.Context(), c.Value, time.Now()); err == nil {
				next.ServeHTTP(w, r)
				return
			}
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "нужно войти"})
	})
}
