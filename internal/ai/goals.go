package ai

import (
	"context"
	"errors"
	"strings"

	"xpense/internal/db"
	"xpense/internal/models"
)

func clampLimit(v, def, most int) int {
	if v <= 0 {
		return def
	}
	return min(v, most)
}

func or[T any](v *T, def T) T {
	if v == nil {
		return def
	}
	return *v
}

func (t *toolbox) moveMoney(ctx context.Context, decode func(any) error) (any, error) {
	var a struct {
		From   int64    `json:"from_id"`
		To     int64    `json:"to_id"`
		New    string   `json:"new_envelope"`
		Amount *float64 `json:"amount"`
	}
	if err := decode(&a); err != nil {
		return nil, err
	}
	m := db.MoneyMove{FromID: a.From, ToID: a.To, NewTitle: strings.TrimSpace(a.New)}
	if a.Amount != nil {
		if m.Amount = cents(*a.Amount); m.Amount <= 0 {
			return nil, models.Invalid("сумма должна быть больше нуля")
		}
	}
	from, err := t.store.GetAllocation(ctx, a.From)
	if err != nil {
		return nil, err
	}
	targetID, err := t.store.MoveMoney(ctx, m)
	if err != nil {
		return nil, t.explain(ctx, err, moveHint, from.IncomeID)
	}
	to, err := t.store.GetAllocation(ctx, targetID)
	if err != nil {
		return nil, err
	}
	left := int64(0)
	if after, err := t.store.GetAllocation(ctx, a.From); err == nil {
		left = after.Amount
	}
	return map[string]any{
		"from": map[string]any{"id": from.ID, "title": from.Title, "before": rub(from.Amount), "left": rub(left)},
		"to":   allocView(to),
	}, nil
}

func (t *toolbox) goal(ctx context.Context, name string) (models.SavingsGoal, error) {
	goals, err := t.store.ListGoals(ctx)
	if err != nil {
		return models.SavingsGoal{}, err
	}
	names := make([]string, 0, len(goals))
	for _, g := range goals {
		if strings.EqualFold(g.Name, strings.TrimSpace(name)) {
			return g, nil
		}
		names = append(names, g.Name)
	}
	return models.SavingsGoal{}, models.Invalid("нет цели «%s». Есть: %s", name, strings.Join(names, ", "))
}

func goalView(g models.SavingsGoal) map[string]any {
	return map[string]any{"id": g.ID, "name": g.Name, "kind": g.Kind, "balance": rub(g.Balance), "target": rub(g.Target), "due_date": g.DueDate, "archived": g.Archived}
}

func (t *toolbox) goalAfter(ctx context.Context, id int64) (any, error) {
	g, err := t.store.GetGoal(ctx, id)
	if err != nil {
		return nil, err
	}
	return goalView(g), nil
}

func explainGoal(err error, g models.SavingsGoal) error {
	var c *models.ConflictError
	if !errors.As(err, &c) {
		return err
	}
	return &hintedError{error: err, extra: map[string]any{"hint": goalHint, "goal": goalView(g)}}
}

func (t *toolbox) goalToEnvelope(ctx context.Context, g models.SavingsGoal, in models.GoalToIncomeInput) (any, error) {
	if in.EnvelopeID == 0 && in.IncomeID == 0 {
		var err error
		if in.IncomeID, err = t.incomeOn(ctx, ""); err != nil {
			return nil, err
		}
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	moved, err := t.store.GoalToIncome(ctx, g.ID, in)
	if err != nil {
		return nil, explainGoal(err, g)
	}
	return t.movedView(ctx, g.ID, moved)
}

func (t *toolbox) movedView(ctx context.Context, goalID int64, moved models.GoalToIncomeResult) (any, error) {
	goal, err := t.goalAfter(ctx, goalID)
	if err != nil {
		return nil, err
	}
	inc, err := t.store.GetIncome(ctx, moved.IncomeID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"goal": goal, "income": incomeView(inc, false)}
	if moved.EnvelopeID > 0 {
		item, err := t.store.GetAllocation(ctx, moved.EnvelopeID)
		if err != nil {
			return nil, err
		}
		key := "envelope"
		if item.Paid {
			key = "expense"
		}
		out[key] = allocView(item)
	}
	return out, nil
}

func (t *toolbox) incomeOn(ctx context.Context, date string) (int64, error) {
	for _, to := range []string{date, ""} {
		list, err := t.store.ListIncomes(ctx, db.IncomeFilter{To: to, Limit: 1})
		if err != nil {
			return 0, err
		}
		if len(list) > 0 {
			return list[0].ID, nil
		}
	}
	return 0, models.Invalid("доходов ещё нет — сначала добавьте доход")
}

func (t *toolbox) linkWithdrawal(ctx context.Context, id int64, in models.LinkWithdrawalInput) (any, error) {
	tx, err := t.store.GetTransaction(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.IncomeID == 0 {
		if in.IncomeID, err = t.incomeOn(ctx, tx.Date); err != nil {
			return nil, err
		}
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	moved, err := t.store.LinkWithdrawal(ctx, id, in)
	if err != nil {
		return nil, err
	}
	return t.movedView(ctx, tx.GoalID, moved)
}

func (t *toolbox) expenseToGoal(ctx context.Context, g models.SavingsGoal, fromID, amount int64) (any, error) {
	from, err := t.store.GetAllocation(ctx, fromID)
	if err != nil {
		return nil, err
	}
	if err := t.store.ExpenseToGoal(ctx, fromID, g.ID, amount); err != nil {
		return nil, t.explain(ctx, err, moveHint, from.IncomeID)
	}
	left := int64(0)
	if after, err := t.store.GetAllocation(ctx, fromID); err == nil {
		left = after.Amount
	}
	goal, err := t.goalAfter(ctx, g.ID)
	return map[string]any{
		"from": map[string]any{"id": from.ID, "title": from.Title, "before": rub(from.Amount), "left": rub(left)},
		"goal": goal,
	}, err
}

func (t *toolbox) goalTool(ctx context.Context, name string, decode func(any) error) (any, error) {
	var a struct {
		ID       int64    `json:"id"`
		Goal     string   `json:"goal"`
		FromGoal string   `json:"from_goal"`
		ToGoal   string   `json:"to_goal"`
		NewName  *string  `json:"new_name"`
		Target   *float64 `json:"target"`
		DueDate  *string  `json:"due_date"`
		Note     *string  `json:"note"`
		Archived *bool    `json:"archived"`
		Kind     string   `json:"kind"`
		Amount   *float64 `json:"amount"`
		Date     string   `json:"date"`
		Limit    int      `json:"limit"`
		FromID   int64    `json:"from_id"`
		Envelope int64    `json:"envelope_id"`
		New      string   `json:"new_envelope"`
		IncomeID int64    `json:"income_id"`
		Title    string   `json:"title"`
		Category string   `json:"category"`
	}
	if err := decode(&a); err != nil {
		return nil, err
	}
	s := t.store
	if name == "delete_goal_transaction" {
		return map[string]bool{"deleted": true}, s.DeleteTransaction(ctx, a.ID)
	}
	if name == "link_goal_withdrawal" {
		category, err := t.categoryID(ctx, a.Category)
		if err != nil {
			return nil, err
		}
		return t.linkWithdrawal(ctx, a.ID, models.LinkWithdrawalInput{IncomeID: a.IncomeID, Title: a.Title, CategoryID: category})
	}
	if a.Date == "" {
		a.Date = t.now().Format("2006-01-02")
	}
	if name == "transfer_between_goals" {
		a.Goal = a.FromGoal
	}
	g, err := t.goal(ctx, a.Goal)
	if err != nil {
		return nil, err
	}
	amount := cents(or(a.Amount, 0))
	switch name {
	case "goal_to_envelope":
		in := models.GoalToIncomeInput{EnvelopeID: a.Envelope, NewEnvelope: a.New, IncomeID: a.IncomeID, Amount: amount, Date: a.Date, Note: or(a.Note, "")}
		return t.goalToEnvelope(ctx, g, in)

	case "spend_from_goal":
		in := models.GoalToIncomeInput{NewEnvelope: a.Title, Paid: true, IncomeID: a.IncomeID, Amount: amount, Date: a.Date, Note: or(a.Note, "")}
		if in.CategoryID, err = t.categoryID(ctx, a.Category); err != nil {
			return nil, err
		}
		if in.IncomeID == 0 {
			if in.IncomeID, err = t.incomeOn(ctx, a.Date); err != nil {
				return nil, err
			}
		}
		return t.goalToEnvelope(ctx, g, in)

	case "expense_to_goal":
		if a.Amount != nil && amount <= 0 {
			return nil, models.Invalid("сумма должна быть больше нуля")
		}
		return t.expenseToGoal(ctx, g, a.FromID, amount)

	case "update_goal":
		in := models.SavingsGoalInput{
			Name: or(a.NewName, g.Name), Icon: g.Icon, Color: g.Color, Target: g.Target, Note: or(a.Note, g.Note),
			Kind: g.Kind, DueDate: or(a.DueDate, g.DueDate), Archived: or(a.Archived, g.Archived),
		}
		if a.Target != nil {
			in.Target = cents(*a.Target)
		}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		updated, err := s.UpdateGoal(ctx, g.ID, in)
		if err != nil {
			return nil, err
		}
		return goalView(updated), nil

	case "goal_transaction":
		in := models.SavingsTransactionInput{Kind: a.Kind, Amount: amount, Date: a.Date, Note: or(a.Note, "")}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		tx, err := s.CreateTransaction(ctx, g.ID, in)
		if err != nil {
			return nil, explainGoal(err, g)
		}
		after, err := t.goalAfter(ctx, g.ID)
		return map[string]any{"transaction_id": tx.ID, "goal": after}, err

	case "transfer_between_goals":
		to, err := t.goal(ctx, a.ToGoal)
		if err != nil {
			return nil, err
		}
		in := models.SavingsTransferInput{ToGoalID: to.ID, Amount: amount, Date: a.Date, Note: or(a.Note, "")}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		if err := s.Transfer(ctx, g.ID, in); err != nil {
			return nil, explainGoal(err, g)
		}
		from, err := t.goalAfter(ctx, g.ID)
		if err != nil {
			return nil, err
		}
		into, err := t.goalAfter(ctx, to.ID)
		return map[string]any{"from": from, "to": into}, err
	}

	limit := clampLimit(a.Limit, 20, 100)
	list, err := s.ListTransactions(ctx, g.ID, limit+1)
	if err != nil {
		return nil, err
	}
	more := len(list) > limit
	out := []any{}
	for _, tx := range list[:min(len(list), limit)] {
		v := map[string]any{"id": tx.ID, "kind": tx.Kind, "amount": rub(tx.Amount), "date": tx.Date, "note": tx.Note, "transfer": tx.Transfer}
		if tx.IncomeTitle != nil {
			key := "from_income"
			if tx.Kind == models.TxWithdrawal {
				key = "to_income"
			}
			v[key] = *tx.IncomeTitle
		}
		out = append(out, v)
	}
	return map[string]any{"goal": goalView(g), "transactions": out, "has_more": more}, nil
}
