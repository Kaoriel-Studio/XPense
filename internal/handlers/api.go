package handlers

import (
	"net/http"
	"strings"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

func (a *API) summary(w http.ResponseWriter, r *http.Request) {
	s, err := a.store(r).Summary(r.Context(), time.Now())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	s, err := a.store(r).GetSettings(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *API) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	s, err := a.store(r).UpdateSettings(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (a *API) analytics(w http.ResponseWriter, r *http.Request) {
	incomeID, err := optionalIntQuery(r, "income_id")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if incomeID != nil && *incomeID > 0 {
		res, err := a.store(r).Analytics(r.Context(), *incomeID, "", "")
		if err != nil {
			writeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
		return
	}
	from, err := dateQuery(r, "from")
	if err != nil {
		writeError(w, r, err)
		return
	}
	to, err := dateQuery(r, "to")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if from == "" || to == "" {
		writeError(w, r, models.Invalid("укажите income_id или оба параметра from и to"))
		return
	}
	if from > to {
		writeError(w, r, models.Invalid("from не может быть позже to"))
		return
	}
	res, err := a.store(r).Analytics(r.Context(), 0, from, to)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *API) listCategories(w http.ResponseWriter, r *http.Request) {
	out, err := a.store(r).ListCategories(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) createCategory(w http.ResponseWriter, r *http.Request) {
	var in models.CategoryInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := a.store(r).CreateCategory(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (a *API) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.CategoryInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := a.store(r).UpdateCategory(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (a *API) deleteCategory(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteCategory(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listIncomes(w http.ResponseWriter, r *http.Request) {
	from, err := dateQuery(r, "from")
	if err != nil {
		writeError(w, r, err)
		return
	}
	to, err := dateQuery(r, "to")
	if err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).ListIncomes(r.Context(), db.IncomeFilter{From: from, To: to, Limit: limitQuery(r, 0, 5000)})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getIncome(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	in, err := a.store(r).GetIncome(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func (a *API) createIncome(w http.ResponseWriter, r *http.Request) {
	var in models.IncomeInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).CreateIncome(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *API) updateIncome(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.IncomeInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).UpdateIncome(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) deleteIncome(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteIncome(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) createAllocation(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.AllocationInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).CreateAllocations(r.Context(), id, []models.AllocationInput{in})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out[0])
}

func (a *API) createAllocationsBulk(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var body struct {
		Items []models.AllocationInput `json:"items"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	if len(body.Items) == 0 || len(body.Items) > 100 {
		writeError(w, r, models.Invalid("отправьте от 1 до 100 пунктов"))
		return
	}
	for i := range body.Items {
		if err := body.Items[i].Validate(); err != nil {
			writeError(w, r, models.Invalid("пункт %d: %s", i+1, err.Error()))
			return
		}
	}
	out, err := a.store(r).CreateAllocations(r.Context(), id, body.Items)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *API) listAllocations(w http.ResponseWriter, r *http.Request) {
	f := db.AllocationFilter{Limit: limitQuery(r, 500, 5000), Search: strings.TrimSpace(r.URL.Query().Get("q"))}
	var err error
	if f.From, err = dateQuery(r, "from"); err != nil {
		writeError(w, r, err)
		return
	}
	if f.To, err = dateQuery(r, "to"); err != nil {
		writeError(w, r, err)
		return
	}
	switch k := r.URL.Query().Get("kind"); k {
	case "", models.KindExpense, models.KindSavings:
		f.Kind = k
	default:
		writeError(w, r, models.Invalid("kind должен быть expense или savings"))
		return
	}
	if f.CategoryID, err = optionalIntQuery(r, "category_id"); err != nil {
		writeError(w, r, err)
		return
	}
	if f.GoalID, err = optionalIntQuery(r, "savings_goal_id"); err != nil {
		writeError(w, r, err)
		return
	}
	switch r.URL.Query().Get("paid") {
	case "":
	case "1", "true":
		paid := true
		f.Paid = &paid
	case "0", "false":
		paid := false
		f.Paid = &paid
	default:
		writeError(w, r, models.Invalid("paid должен быть 0 или 1"))
		return
	}
	out, err := a.store(r).ListAllocations(r.Context(), f)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) updateAllocation(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.AllocationInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).UpdateAllocation(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) setAllocationPaid(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var body struct {
		Paid bool `json:"paid"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).SetAllocationPaid(r.Context(), id, body.Paid)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) deleteAllocation(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteAllocation(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listGoals(w http.ResponseWriter, r *http.Request) {
	out, err := a.store(r).ListGoals(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) getGoal(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	g, err := a.store(r).GetGoal(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (a *API) createGoal(w http.ResponseWriter, r *http.Request) {
	var in models.SavingsGoalInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	g, err := a.store(r).CreateGoal(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (a *API) updateGoal(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.SavingsGoalInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	g, err := a.store(r).UpdateGoal(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (a *API) deleteGoal(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteGoal(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listGoalTransactions(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).ListTransactions(r.Context(), id, limitQuery(r, 0, 10000))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) listAllTransactions(w http.ResponseWriter, r *http.Request) {
	out, err := a.store(r).ListTransactions(r.Context(), 0, limitQuery(r, 100, 10000))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) createTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.SavingsTransactionInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	t, err := a.store(r).CreateTransaction(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *API) transferSavings(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.SavingsTransferInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).Transfer(r.Context(), id, in); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) goalToIncome(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.GoalToIncomeInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).GoalToIncome(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (a *API) linkWithdrawal(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.LinkWithdrawalInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	out, err := a.store(r).LinkWithdrawal(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteTransaction(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) listTemplates(w http.ResponseWriter, r *http.Request) {
	out, err := a.store(r).ListTemplates(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *API) createTemplate(w http.ResponseWriter, r *http.Request) {
	var in models.TemplateInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	t, err := a.store(r).CreateTemplate(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (a *API) updateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.TemplateInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	t, err := a.store(r).UpdateTemplate(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (a *API) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.store(r).DeleteTemplate(r.Context(), id); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) updateTransaction(w http.ResponseWriter, r *http.Request) {
	id, err := idParam(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var in models.SavingsTransactionInput
	if err := decode(r, &in); err != nil {
		writeError(w, r, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, r, err)
		return
	}
	t, err := a.store(r).UpdateTransaction(r.Context(), id, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}
