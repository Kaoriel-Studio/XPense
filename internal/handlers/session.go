package handlers

import (
	"context"
	"net/http"
	"time"

	"xpense/internal/ai"
	"xpense/internal/db"
)

type ctxKey int

const (
	userKey ctxKey = iota
	budgetKey
)

const (
	budgetPersonal = "personal"
	budgetFamily   = "family"
)

type budget struct {
	store  *db.Store
	family *db.Family
}

func userFrom(r *http.Request) db.User {
	u, _ := r.Context().Value(userKey).(db.User)
	return u
}

func budgetFrom(r *http.Request) *budget {
	b, _ := r.Context().Value(budgetKey).(*budget)
	return b
}

func (a *API) store(r *http.Request) *db.Store { return budgetFrom(r).store }

func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err == nil {
			var u db.User
			if u, err = a.Core.SessionUser(r.Context(), c.Value, time.Now()); err == nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
				return
			}
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "нужно войти"})
	})
}

func (a *API) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !userFrom(r).IsAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "доступно только администратору"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) withBudget(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		which := r.Header.Get("X-Budget")
		if which == "" {
			which = r.URL.Query().Get("budget")
		}
		b := &budget{}
		key := db.PersonalKey(u)
		switch which {
		case "", budgetPersonal:
		case budgetFamily:
			fam, err := a.Core.FamilyOf(r.Context(), u.ID)
			if err != nil {
				writeError(w, r, err)
				return
			}
			if fam == nil {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "вы больше не состоите в семье", "code": "no_family"})
				return
			}
			b.family, key = fam, db.FamilyKey(fam.ID)
		default:
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "неизвестный бюджет"})
			return
		}
		st, err := a.Budgets.Get(r.Context(), key)
		if err != nil {
			writeError(w, r, err)
			return
		}
		b.store = st
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), budgetKey, b)))
	})
}

func (a *API) agent(r *http.Request) *ai.Agent {
	b := budgetFrom(r)
	ag := ai.New(b.store)
	if b.family != nil {
		ag.Author = displayName(userFrom(r))
		for _, m := range b.family.Members {
			ag.Members = append(ag.Members, displayName(db.User{Name: m.Name, Phone: m.Phone}))
		}
	}
	return ag
}
