package handlers

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"xpense/internal/db"
	"xpense/internal/update"
)

type API struct {
	Core      *db.Store
	Budgets   *db.Budgets
	Auth      *Auth
	Updater   update.Updater
	BackupDir string
}

type Options struct {
	StaticDir  string
	SetupToken string
	TrustProxy bool
	UpdateDir  string
	BackupDir  string
}

func NewRouter(budgets *db.Budgets, opt Options) http.Handler {
	a := &API{
		Core:      budgets.Core,
		Budgets:   budgets,
		Auth:      NewAuth(opt.SetupToken),
		Updater:   update.Updater{Dir: opt.UpdateDir},
		BackupDir: opt.BackupDir,
	}
	r := chi.NewRouter()
	if opt.TrustProxy {
		r.Use(proxyClientIP)
	}
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)

	r.Route("/api", func(r chi.Router) {
		r.Use(middleware.NoCache)

		r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
		})
		r.Route("/auth", func(r chi.Router) {
			r.Use(middleware.Timeout(30 * time.Second))
			r.Get("/status", a.authStatus)
			r.Post("/setup", a.setupStart)
			r.Post("/setup/confirm", a.setupFinish)
			r.Post("/login", a.login)
			r.Post("/logout", a.logout)
			r.Get("/invite/{token}", a.inviteInfo)
		})

		r.Group(func(r chi.Router) {
			r.Use(a.requireAuth)
			r.Use(middleware.Timeout(30 * time.Second))
			r.Put("/me", a.updateMe)
			r.Put("/me/password", a.changePassword)
			r.Post("/me/totp", a.totpStart)
			r.Post("/me/totp/confirm", a.totpConfirm)
			r.Delete("/me/totp", a.totpDisable)
			r.Route("/family", func(r chi.Router) {
				r.Get("/", a.getFamily)
				r.Post("/", a.createFamily)
				r.Put("/", a.renameFamily)
				r.Delete("/", a.dissolveFamily)
				r.Post("/join", a.joinFamily)
				r.Post("/leave", a.leaveFamily)
				r.Post("/invite", a.createFamilyInvite)
				r.Delete("/invite", a.revokeFamilyInvite)
				r.Delete("/members/{id}", a.removeMember)
			})
			r.Route("/admin", func(r chi.Router) {
				r.Use(a.requireAdmin)
				r.Get("/users", a.listUsers)
				r.Post("/invites", a.createUserInvite)
				r.Post("/users/{id}/reset", a.resetUserLogin)
				r.Delete("/users/{id}", a.deleteUser)
				r.Get("/update", a.updateStatus)
				r.Post("/update/check", a.requestUpdate(update.ActionCheck))
				r.Post("/update/apply", a.requestUpdate(update.ActionApply))
			})
		})

		r.Group(func(r chi.Router) {
			r.Use(a.requireAuth)
			r.Use(a.withBudget)
			r.Use(middleware.Timeout(5 * time.Minute))
			r.Post("/ai/chat", a.aiChat)
			r.Post("/ai/test", a.testAI)
			r.Get("/backup", a.exportDB)
			r.Post("/backup", a.importDB)
		})

		r.Group(func(r chi.Router) {
			r.Use(a.requireAuth)
			r.Use(a.withBudget)
			r.Use(middleware.Timeout(30 * time.Second))
			r.Use(middleware.Compress(5))
			r.Get("/game", a.gameState)
			r.Post("/game/chest", a.openChest)
			r.Put("/game/equip", a.equip)
			r.Get("/ai/config", a.getAIConfig)
			r.Put("/ai/config", a.putAIConfig)
			r.Get("/ai/chats", a.aiChats)
			r.Post("/ai/chats", a.createAIChat)
			r.Get("/ai/chats/{id}/messages", a.aiMessages)
			r.Delete("/ai/chats/{id}", a.deleteAIChat)
			r.Get("/summary", a.summary)
			r.Get("/settings", a.getSettings)
			r.Put("/settings", a.updateSettings)
			r.Get("/analytics", a.analytics)

			r.Route("/categories", func(r chi.Router) {
				r.Get("/", a.listCategories)
				r.Post("/", a.createCategory)
				r.Put("/{id}", a.updateCategory)
				r.Delete("/{id}", a.deleteCategory)
			})

			r.Route("/incomes", func(r chi.Router) {
				r.Get("/", a.listIncomes)
				r.Post("/", a.createIncome)
				r.Get("/{id}", a.getIncome)
				r.Put("/{id}", a.updateIncome)
				r.Delete("/{id}", a.deleteIncome)
				r.Post("/{id}/allocations", a.createAllocation)
				r.Post("/{id}/allocations/bulk", a.createAllocationsBulk)
			})

			r.Route("/allocations", func(r chi.Router) {
				r.Get("/", a.listAllocations)
				r.Put("/{id}", a.updateAllocation)
				r.Put("/{id}/paid", a.setAllocationPaid)
				r.Delete("/{id}", a.deleteAllocation)
			})

			r.Route("/savings", func(r chi.Router) {
				r.Get("/goals", a.listGoals)
				r.Post("/goals", a.createGoal)
				r.Get("/goals/{id}", a.getGoal)
				r.Put("/goals/{id}", a.updateGoal)
				r.Delete("/goals/{id}", a.deleteGoal)
				r.Get("/goals/{id}/transactions", a.listGoalTransactions)
				r.Post("/goals/{id}/transactions", a.createTransaction)
				r.Post("/goals/{id}/transfer", a.transferSavings)
				r.Post("/goals/{id}/to-income", a.goalToIncome)
				r.Get("/transactions", a.listAllTransactions)
				r.Put("/transactions/{id}", a.updateTransaction)
				r.Delete("/transactions/{id}", a.deleteTransaction)
				r.Post("/transactions/{id}/link", a.linkWithdrawal)
			})

			r.Route("/templates", func(r chi.Router) {
				r.Get("/", a.listTemplates)
				r.Post("/", a.createTemplate)
				r.Put("/{id}", a.updateTemplate)
				r.Delete("/{id}", a.deleteTemplate)
				r.Post("/{id}/apply", a.applyTemplate)
			})
		})

		r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "не найдено"})
		})
	})

	if opt.StaticDir != "" {
		r.With(middleware.Compress(5)).Handle("/*", spaHandler(opt.StaticDir))
	}
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
