package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

func obj(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func integer(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func fn(name, desc string, params map[string]any) map[string]any {
	return map[string]any{"type": "function", "function": map[string]any{"name": name, "description": desc, "parameters": params}}
}

var kindEnum = map[string]any{"type": "string", "enum": []string{"expense", "savings"}}

var itemSchema = obj(map[string]any{
	"kind":         kindEnum,
	"title":        str("item title"),
	"amount":       num("amount in major currency units"),
	"category":     str("expense category name"),
	"goal":         str("savings goal name (for kind=savings)"),
	"group":        str("group, e.g. a bank or account"),
	"paid":         boolean("true = the money is already spent (the user bought or paid for something); false (default) = a plan, the money stays in an envelope"),
	"take_from_id": integer("id of another item of the same income; covers only the part that does not fit into the income's remaining money"),
}, "kind", "amount")

var templateItemSchema = obj(map[string]any{
	"kind":      kindEnum,
	"title":     str("row title"),
	"amount":    num("amount in major currency units (0 when fill_rest)"),
	"category":  str("expense category name"),
	"goal":      str("savings goal name (for kind=savings)"),
	"group":     str("group"),
	"fill_rest": boolean("the row takes everything left of the income"),
}, "kind")

const dateHint = "YYYY-MM-DD"

var toolDefs = []map[string]any{
	fn("get_overview", "Start here. Currency, this month's totals, open envelopes with ids (unspent expenses), categories, goals, templates, latest incomes.", obj(map[string]any{})),
	fn("list_incomes", "Incomes with all their items, newest first. has_more = true means there are older ones that are not shown.", obj(map[string]any{
		"limit": integer("how many incomes (default 3, at most 24)"), "from": str("from date, " + dateHint), "to": str("to date, " + dateHint),
	})),
	fn("search_allocations", "Search items across all incomes, newest first. Case-insensitive; use a short word stem (\"продукт\") to match word forms. total is the sum of the returned items; with has_more = true it is incomplete.", obj(map[string]any{
		"query": str("text in the title"), "kind": kindEnum,
		"paid": boolean("only spent (true) or only still in envelopes (false)"), "limit": integer("default 50, at most 200"),
	})),
	fn("create_income", "Add an income.", obj(map[string]any{
		"title": str("title, e.g. \"Salary 28.12\""), "amount": num("amount in major currency units"), "date": str(dateHint), "note": str("note"),
	}, "title", "amount", "date")),
	fn("spend_from_envelope", "Record spending paid from an existing envelope. In one atomic step it takes the full amount out of the envelope and adds a separate expense to the same income. Works when the income is fully allocated; do not change the envelope yourself before or after. An envelope emptied to zero disappears.", obj(map[string]any{
		"envelope_id": integer("id of the envelope (an unspent item) to take the money from"),
		"amount":      num("amount spent, in major currency units"),
		"title":       str("what the money was spent on, in the user's words"),
		"category":    str("expense category name (default: the envelope's category)"),
		"group":       str("group (default: the envelope's group)"),
		"note":        str("note"),
		"paid":        boolean("default true; false only when the user is planning and has not spent the money yet"),
	}, "envelope_id", "amount", "title")),
	fn("move_money", "Move money between two items of the same income in one atomic step. Use it to rebalance envelopes, and to undo or refund spending: from_id = the paid expense, to_id = the envelope it came from. If that envelope no longer exists, pass new_envelope instead of to_id.", obj(map[string]any{
		"from_id":      integer("id of the item that gives the money; it disappears when emptied"),
		"to_id":        integer("id of the item that receives the money"),
		"new_envelope": str("title of a new envelope to create for the money, instead of to_id"),
		"amount":       num("amount in major currency units; omit to move everything"),
	}, "from_id")),
	fn("update_income", "Change an income: pass only the fields that change. The amount cannot become smaller than the sum of its items.", obj(map[string]any{
		"id": integer("income id"), "title": str("title"), "amount": num("new total amount in major currency units"), "date": str(dateHint), "note": str("note"),
	}, "id")),
	fn("add_allocations", "Add new items to an income, paid for by its remaining (unallocated) money. Fails when the items do not fit into the remaining money and no take_from_id is given. For spending out of an envelope use spend_from_envelope.", obj(map[string]any{
		"income_id": integer("income id"), "items": map[string]any{"type": "array", "items": itemSchema},
	}, "income_id", "items")),
	fn("update_allocation", "Change an item: pass only the fields that change. Lowering the amount returns the difference to the income's remaining money; raising it needs remaining money or take_from_id.", obj(map[string]any{
		"id": integer("item id"), "title": str(""), "amount": num("major currency units"), "category": str("category; empty string removes it"),
		"goal": str("goal (for kind=savings)"), "group": str("group; empty string removes it"), "paid": boolean("true = already spent"), "note": str(""),
		"take_from_id": integer("id of another item of the same income to cover the part that does not fit into the remaining money"),
	}, "id")),
	fn("set_paid", "Mark whole envelopes as spent in full, or put them back. If only part of an envelope was spent, use spend_from_envelope.", obj(map[string]any{
		"ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}, "paid": boolean(""),
	}, "ids", "paid")),
	fn("delete_allocation", "Delete an item; its money returns to the income's remaining money.", obj(map[string]any{"id": integer("")}, "id")),
	fn("create_category", "Create an expense category.", obj(map[string]any{
		"name": str(""), "icon": str("pixelarticons icon name, e.g. gift, home, car"), "color": str("#rrggbb"),
	}, "name")),
	fn("create_goal", "Create a goal: long = real savings, short = reserve for upcoming spending.", obj(map[string]any{
		"name": str(""), "kind": map[string]any{"type": "string", "enum": []string{"long", "short"}},
		"target": num("target amount in major currency units"), "due_date": str("due date " + dateHint + " (for short)"), "note": str(""),
		"initial_balance": num("money already in this pot before tracking started, in major currency units (recorded as an opening deposit)"),
	}, "name", "kind")),
	fn("update_goal", "Change a goal: pass only the fields that change.", obj(map[string]any{
		"goal": str("current goal name"), "new_name": str("new name"), "target": num("target amount in major currency units, 0 = no target"),
		"due_date": str("due date " + dateHint + "; empty string removes it"), "note": str("note"), "archived": boolean("true = finished, false = active again"),
	}, "goal")),
	fn("goal_transaction", "Record money leaving or entering a goal directly, past any income. withdrawal = money left the goal and must not count as spending; for a purchase use spend_from_goal, to put money into an envelope use goal_to_envelope. deposit = money that is not part of any income in the app; to save money from a paycheck use add_allocations with kind=savings.", obj(map[string]any{
		"goal": str("goal name"), "kind": map[string]any{"type": "string", "enum": []string{models.TxWithdrawal, models.TxDeposit}},
		"amount": num("amount in major currency units"), "date": str(dateHint + ", default today"), "note": str("what it was for"),
	}, "goal", "kind", "amount")),
	fn("transfer_between_goals", "Move saved money from one goal to another.", obj(map[string]any{
		"from_goal": str("goal name"), "to_goal": str("goal name"), "amount": num("amount in major currency units"), "date": str(dateHint + ", default today"), "note": str("note"),
	}, "from_goal", "to_goal", "amount")),
	fn("spend_from_goal", "Record a purchase paid with money saved in a goal. In one atomic step it takes the money out of the goal and adds a paid expense to an income, so the purchase appears in spending and analytics. The income amount and its other items do not change. Works when the income is fully allocated.", obj(map[string]any{
		"goal": str("goal name"), "amount": num("amount in major currency units"),
		"title":     str("what the money was spent on, in the user's words"),
		"category":  str("expense category name"),
		"income_id": integer("income the expense is recorded in (default: the latest income on or before the date)"),
		"date":      str(dateHint + ", default today"), "note": str("note"),
	}, "goal", "amount", "title")),
	fn("link_goal_withdrawal", "Count an old withdrawal from a goal in an income without changing the goal's balance. With title it becomes a paid expense there and appears in spending and analytics. Without title the money is added to the income's remaining money. Only for withdrawals that goal_history shows without to_income.", obj(map[string]any{
		"id":        integer("withdrawal id from goal_history"),
		"title":     str("what the money was spent on; omit if it was moved into the budget and not spent"),
		"category":  str("expense category name"),
		"income_id": integer("income id (default: the latest income on or before the withdrawal date)"),
	}, "id")),
	fn("goal_to_envelope", "Move saved money from a goal into the budget in one atomic step: into an existing envelope, a new envelope, or the income's remaining money when neither is given. The income amount and the received total do not change. Works when the income is fully allocated.", obj(map[string]any{
		"goal": str("goal name"), "amount": num("amount in major currency units"),
		"envelope_id":  integer("id of the open envelope that receives the money"),
		"new_envelope": str("title of a new envelope to create for the money, instead of envelope_id"),
		"income_id":    integer("income to put the money into when envelope_id is not given (default: the latest income)"),
		"date":         str(dateHint + ", default today"), "note": str("note"),
	}, "goal", "amount")),
	fn("expense_to_goal", "Move money from an envelope into a goal, or refund a paid expense into a goal, in one atomic step. The source is chosen automatically: money that came to this income from the same goal is returned first, the rest is saved from the income. Do not change the income or its savings items yourself.", obj(map[string]any{
		"from_id": integer("id of the envelope or paid expense that gives the money; it disappears when emptied"),
		"goal":    str("goal name"), "amount": num("amount in major currency units; omit to move everything"),
	}, "from_id", "goal")),
	fn("goal_history", "Deposits, withdrawals and transfers of a goal, newest first, with ids.", obj(map[string]any{
		"goal": str("goal name"), "limit": integer("default 20, at most 100"),
	}, "goal")),
	fn("delete_goal_transaction", "Undo a manual deposit, withdrawal or transfer of a goal (a transfer is removed from both goals). Deposits that came from an income are changed through that income's item.", obj(map[string]any{
		"id": integer("transaction id from goal_history"),
	}, "id")),
	fn("save_template", "Create or replace a template (matched by id or name).", obj(map[string]any{
		"id": integer("id of the template to replace"), "name": str(""), "items": map[string]any{"type": "array", "items": templateItemSchema},
	}, "name", "items")),
	fn("delete_template", "Delete a template.", obj(map[string]any{"id": integer("")}, "id")),
	fn("apply_template", "Apply a template to an income: adds its rows as planned items.", obj(map[string]any{
		"template_id": integer(""), "income_id": integer(""),
	}, "template_id", "income_id")),
	fn("analytics", "Totals for a period: received, spent, in envelopes, reserved, saved, spending by category.", obj(map[string]any{
		"from": str(dateHint), "to": str(dateHint),
	}, "from", "to")),
}

var mutating = map[string]bool{
	"create_income": true, "spend_from_envelope": true, "add_allocations": true, "update_allocation": true, "set_paid": true, "delete_allocation": true,
	"move_money": true, "update_income": true, "update_goal": true, "goal_transaction": true, "transfer_between_goals": true, "delete_goal_transaction": true,
	"goal_to_envelope": true, "expense_to_goal": true, "spend_from_goal": true, "link_goal_withdrawal": true,
	"create_category": true, "create_goal": true, "save_template": true, "delete_template": true, "apply_template": true,
}

type toolbox struct {
	store *db.Store
	now   func() time.Time
}

func cents(major float64) int64 {
	v := math.Round(major * 100)
	if math.IsNaN(v) || math.Abs(v) > float64(models.MaxAmount) {
		return -1
	}
	return int64(v)
}
func rub(c int64) float64 { return float64(c) / 100 }

type toolResult struct {
	out     string
	err     string
	changed bool
}

type hintedError struct {
	error
	extra map[string]any
}

func (e *hintedError) Unwrap() error { return e.error }

func failure(reason string, extra map[string]any) toolResult {
	b, _ := json.Marshal(struct {
		Error string         `json:"error"`
		Help  map[string]any `json:"help,omitempty"`
	}{reason, extra})
	return toolResult{out: string(b), err: reason}
}

func isFailure(out string) bool { return strings.HasPrefix(out, `{"error"`) }

func (t *toolbox) run(ctx context.Context, name, args string) toolResult {
	raw, err := normalizeArgs(name, args)
	var out any
	if err == nil {
		out, err = t.dispatch(ctx, name, raw)
	}
	if err != nil {
		var h *hintedError
		switch {
		case errors.As(err, &h):
			return failure(errorText(err), h.extra)
		case errors.Is(err, models.ErrNotFound):
			return failure(errorText(err), map[string]any{"hint": unknownIDHint})
		}
		return failure(errorText(err), nil)
	}
	b, _ := json.Marshal(out)
	return toolResult{out: string(b), changed: mutating[name]}
}

const (
	unknownIDHint = "There is no such id. Take real ids from get_overview, list_incomes or search_allocations."
	overflowHint  = "Nothing was saved: the income has too little unallocated money. If the user named an envelope to pay from, call spend_from_envelope with its id and the full amount. If the money should come from a goal, call goal_to_envelope. If they did not name a source, ask which envelope to use. Do not repeat the same call."
	moveHint      = "Nothing was saved. Money moves only between items of the same income and never more than the source holds. Tell the user what is available and offer options."
	incomeHint    = "Nothing was saved. The items of this income take more than the new amount. Ask the user which envelopes to reduce first."
	templateHint  = "Nothing was saved: the template does not fit into the income's remaining money. If the income already has items, the template may have been applied before: check with list_incomes and ask the user."
	goalHint      = "Nothing was saved. Tell the user the goal's balance and offer options."
	envelopeHint  = "Nothing was saved. Tell the user what this envelope holds and offer options; do not pick another envelope without asking."
)

const maxEnvelopes = 60

func (t *toolbox) envelopes(ctx context.Context, incomeIDs ...int64) ([]any, error) {
	unpaid := false
	list, err := t.store.ListAllocations(ctx, db.AllocationFilter{IncomeIDs: incomeIDs, Kind: models.KindExpense, Paid: &unpaid, Limit: maxEnvelopes + 1})
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(list))
	for _, a := range list {
		v := map[string]any{"id": a.ID, "title": a.Title, "amount": rub(a.Amount), "income": fmt.Sprintf("%s (id %d, %s)", a.IncomeTitle, a.IncomeID, a.IncomeDate)}
		if a.CategoryName != nil {
			v["category"] = *a.CategoryName
		}
		if a.GroupName != "" {
			v["group"] = a.GroupName
		}
		out = append(out, v)
	}
	return out, nil
}

func (t *toolbox) explain(ctx context.Context, err error, hint string, incomeID int64) error {
	var c *models.ConflictError
	if !errors.As(err, &c) {
		return err
	}
	extra := map[string]any{"hint": hint}
	if list, lerr := t.envelopes(ctx, incomeID); lerr == nil {
		extra["open_envelopes"] = list
	}
	return &hintedError{error: err, extra: extra}
}

func (t *toolbox) spendFromEnvelope(ctx context.Context, envelopeID int64, it itemArg) (any, error) {
	it.Kind, it.TakeFrom = models.KindExpense, 0
	in, err := t.allocationInput(ctx, it)
	if err != nil {
		return nil, err
	}
	envelope, err := t.store.GetAllocation(ctx, envelopeID)
	if err != nil {
		return nil, err
	}
	spent, err := t.store.SpendFromEnvelope(ctx, envelopeID, in)
	if err != nil {
		return nil, t.explain(ctx, err, envelopeHint, envelope.IncomeID)
	}
	left := int64(0)
	if after, err := t.store.GetAllocation(ctx, envelopeID); err == nil {
		left = after.Amount
	}
	return map[string]any{
		"expense":  allocView(spent),
		"envelope": map[string]any{"id": envelopeID, "title": envelope.Title, "before": rub(envelope.Amount), "left": rub(left)},
	}, nil
}

func (t *toolbox) dispatch(ctx context.Context, name string, raw json.RawMessage) (any, error) {
	decode := func(v any) error {
		if err := json.Unmarshal(raw, v); err != nil {
			return models.Invalid("неверные аргументы: %v", err)
		}
		return nil
	}
	s := t.store
	switch name {
	case "get_overview":
		return t.overview(ctx)

	case "list_incomes":
		var a struct {
			Limit    int
			From, To string
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		for _, d := range []string{a.From, a.To} {
			if d != "" && !models.ValidDate(d) {
				return nil, models.Invalid("даты в формате ГГГГ-ММ-ДД")
			}
		}
		a.Limit = clampLimit(a.Limit, 3, 24)
		incs, err := s.ListIncomes(ctx, db.IncomeFilter{From: a.From, To: a.To, Limit: a.Limit + 1})
		if err != nil {
			return nil, err
		}
		more := len(incs) > a.Limit
		incs = incs[:min(len(incs), a.Limit)]
		out := []any{}
		for _, in := range incs {
			out = append(out, incomeView(in, true))
		}
		return map[string]any{"incomes": out, "has_more": more}, nil

	case "search_allocations":
		var a struct {
			Query, Kind string
			Paid        *bool
			Limit       int
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		a.Limit = clampLimit(a.Limit, 50, 200)
		list, err := s.ListAllocations(ctx, db.AllocationFilter{Search: a.Query, Kind: a.Kind, Paid: a.Paid, Limit: a.Limit + 1})
		if err != nil {
			return nil, err
		}
		more := len(list) > a.Limit
		list = list[:min(len(list), a.Limit)]
		out, total := []any{}, int64(0)
		for _, al := range list {
			v := allocView(al)
			v["income"] = fmt.Sprintf("%s (id %d, %s)", al.IncomeTitle, al.IncomeID, al.IncomeDate)
			out = append(out, v)
			total += al.Amount
		}
		return map[string]any{"items": out, "total": rub(total), "has_more": more}, nil

	case "update_income":
		var a struct {
			ID                int64
			Title, Date, Note *string
			Amount            *float64
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		cur, err := s.GetIncome(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		in := models.IncomeInput{Title: or(a.Title, cur.Title), Amount: cur.Amount, Date: or(a.Date, cur.Date), Note: or(a.Note, cur.Note)}
		if a.Amount != nil {
			in.Amount = cents(*a.Amount)
		}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		inc, err := s.UpdateIncome(ctx, a.ID, in)
		if err != nil {
			return nil, t.explain(ctx, err, incomeHint, a.ID)
		}
		return incomeView(inc, false), nil

	case "move_money":
		return t.moveMoney(ctx, decode)

	case "update_goal", "goal_transaction", "transfer_between_goals", "goal_history", "delete_goal_transaction", "goal_to_envelope", "expense_to_goal", "spend_from_goal", "link_goal_withdrawal":
		return t.goalTool(ctx, name, decode)

	case "create_income":
		var a struct {
			Title, Date, Note string
			Amount            float64
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		in := models.IncomeInput{Title: a.Title, Amount: cents(a.Amount), Date: a.Date, Note: a.Note}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		inc, err := s.CreateIncome(ctx, in)
		if err != nil {
			return nil, err
		}
		return incomeView(inc, false), nil

	case "spend_from_envelope":
		var a struct {
			EnvelopeID int64 `json:"envelope_id"`
			Paid       *bool `json:"paid"`
			itemArg
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		a.itemArg.Paid = a.Paid == nil || *a.Paid
		return t.spendFromEnvelope(ctx, a.EnvelopeID, a.itemArg)

	case "add_allocations":
		var a struct {
			IncomeID int64 `json:"income_id"`
			Items    []itemArg
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		var items []models.AllocationInput
		for i, it := range a.Items {
			in, err := t.allocationInput(ctx, it)
			if err != nil {
				return nil, fmt.Errorf("строка %d: %w", i+1, err)
			}
			items = append(items, in)
		}
		if len(items) == 0 {
			return nil, models.Invalid("нет строк")
		}
		created, err := s.CreateAllocations(ctx, a.IncomeID, items)
		if err != nil {
			return nil, t.explain(ctx, err, overflowHint, a.IncomeID)
		}
		added := make([]any, 0, len(created))
		for _, al := range created {
			added = append(added, allocView(al))
		}
		inc, _ := s.GetIncome(ctx, a.IncomeID)
		return map[string]any{"added": added, "income_remaining": rub(inc.Remaining)}, nil

	case "update_allocation":
		var a struct {
			ID                           int64
			Title, Category, Goal, Group *string
			Note                         *string
			Amount                       *float64
			Paid                         *bool
			TakeFrom                     *int64 `json:"take_from_id"`
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		cur, err := s.GetAllocation(ctx, a.ID)
		if err != nil {
			return nil, err
		}
		paid := cur.Paid
		in := models.AllocationInput{Kind: cur.Kind, Title: cur.Title, Amount: cur.Amount, CategoryID: cur.CategoryID, SavingsGoalID: cur.SavingsGoalID, Note: cur.Note, Paid: &paid, GroupName: cur.GroupName}
		if a.TakeFrom != nil && *a.TakeFrom > 0 {
			in.TakeFromID = a.TakeFrom
		}
		if a.Title != nil {
			in.Title = *a.Title
		}
		if a.Amount != nil {
			in.Amount = cents(*a.Amount)
		}
		if a.Note != nil {
			in.Note = *a.Note
		}
		if a.Group != nil {
			in.GroupName = *a.Group
		}
		if a.Paid != nil {
			in.Paid = a.Paid
		}
		if a.Category != nil {
			if in.CategoryID, err = t.categoryID(ctx, *a.Category); err != nil {
				return nil, err
			}
		}
		if a.Goal != nil {
			if in.SavingsGoalID, err = t.goalID(ctx, *a.Goal); err != nil {
				return nil, err
			}
		}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		al, err := s.UpdateAllocation(ctx, a.ID, in)
		if err != nil {
			return nil, t.explain(ctx, err, overflowHint, cur.IncomeID)
		}
		v := allocView(al)
		if inc, err := s.GetIncome(ctx, al.IncomeID); err == nil {
			v["income_remaining"] = rub(inc.Remaining)
		}
		return v, nil

	case "set_paid":
		var a struct {
			IDs  []int64 `json:"ids"`
			Paid bool
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		done := 0
		var errs []string
		for _, id := range a.IDs {
			if _, err := s.SetAllocationPaid(ctx, id, a.Paid); err != nil {
				errs = append(errs, fmt.Sprintf("%d: %s", id, errorText(err)))
			} else {
				done++
			}
		}
		if done == 0 {
			return nil, models.Invalid("ничего не отмечено: %s", strings.Join(errs, "; "))
		}
		return map[string]any{"updated": done, "errors": errs}, nil

	case "delete_allocation":
		var a struct{ ID int64 }
		if err := decode(&a); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.DeleteAllocation(ctx, a.ID)

	case "create_category":
		var a models.CategoryInput
		if err := decode(&a); err != nil {
			return nil, err
		}
		if err := a.Validate(); err != nil {
			return nil, err
		}
		c, err := s.CreateCategory(ctx, a)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": c.ID, "name": c.Name}, nil

	case "create_goal":
		var a struct {
			Name, Kind, Note string
			DueDate          string `json:"due_date"`
			Target           float64
			Initial          float64 `json:"initial_balance"`
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		in := models.SavingsGoalInput{Name: a.Name, Kind: a.Kind, DueDate: a.DueDate, Note: a.Note, Target: cents(a.Target), InitialBalance: cents(a.Initial)}
		if a.Kind == models.GoalShort {
			in.Icon, in.Color = "gift", "#38bdf8"
		}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		g, err := s.CreateGoal(ctx, in)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": g.ID, "name": g.Name, "kind": g.Kind}, nil

	case "save_template":
		var a struct {
			ID    int64
			Name  string
			Items []itemArg
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		in := models.TemplateInput{Name: a.Name}
		for i, it := range a.Items {
			ti := models.TemplateItemInput{Kind: it.Kind, Title: it.Title, Amount: cents(it.Amount), GroupName: it.Group, FillRest: it.FillRest}
			var err error
			if it.Kind == models.KindExpense && it.Category != "" {
				if ti.CategoryID, err = t.categoryID(ctx, it.Category); err != nil {
					return nil, fmt.Errorf("строка %d: %w", i+1, err)
				}
			}
			if it.Kind == models.KindSavings {
				if ti.SavingsGoalID, err = t.goalID(ctx, it.Goal); err != nil {
					return nil, fmt.Errorf("строка %d: %w", i+1, err)
				}
			}
			in.Items = append(in.Items, ti)
		}
		if err := in.Validate(); err != nil {
			return nil, err
		}
		if a.ID == 0 {
			if list, err := s.ListTemplates(ctx); err == nil {
				for _, tpl := range list {
					if strings.EqualFold(tpl.Name, in.Name) {
						a.ID = tpl.ID
					}
				}
			}
		}
		var tpl models.Template
		var err error
		if a.ID > 0 {
			tpl, err = s.UpdateTemplate(ctx, a.ID, in)
		} else {
			tpl, err = s.CreateTemplate(ctx, in)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": tpl.ID, "name": tpl.Name, "items": len(tpl.Items), "fixed_total": rub(tpl.Total)}, nil

	case "delete_template":
		var a struct{ ID int64 }
		if err := decode(&a); err != nil {
			return nil, err
		}
		return map[string]bool{"deleted": true}, s.DeleteTemplate(ctx, a.ID)

	case "apply_template":
		var a struct {
			TemplateID int64 `json:"template_id"`
			IncomeID   int64 `json:"income_id"`
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		created, err := s.ApplyTemplate(ctx, a.TemplateID, a.IncomeID)
		if err != nil {
			return nil, t.explain(ctx, err, templateHint, a.IncomeID)
		}
		inc, _ := s.GetIncome(ctx, a.IncomeID)
		return map[string]any{"added": len(created), "income_remaining": rub(inc.Remaining)}, nil

	case "analytics":
		var a struct{ From, To string }
		if err := decode(&a); err != nil {
			return nil, err
		}
		if !models.ValidDate(a.From) || !models.ValidDate(a.To) {
			return nil, models.Invalid("даты в формате ГГГГ-ММ-ДД")
		}
		an, err := s.Analytics(ctx, 0, a.From, a.To)
		if err != nil {
			return nil, err
		}
		b := an.Breakdown
		cats := []any{}
		for _, c := range an.ByCategory {
			cats = append(cats, map[string]any{"category": c.Name, "amount": rub(c.Amount)})
		}
		return map[string]any{
			"received": rub(b.Received), "added_from_goals": rub(b.TopUp), "spent": rub(b.Spent), "planned": rub(b.Planned), "reserved": rub(b.Reserved),
			"saved": rub(b.Saved), "remaining": rub(b.Remaining), "by_category": cats,
		}, nil
	}
	return nil, models.Invalid("неизвестный инструмент %q", name)
}

type itemArg struct {
	Kind     string  `json:"kind"`
	Title    string  `json:"title"`
	Amount   float64 `json:"amount"`
	Category string  `json:"category"`
	Goal     string  `json:"goal"`
	Group    string  `json:"group"`
	Paid     bool    `json:"paid"`
	FillRest bool    `json:"fill_rest"`
	TakeFrom int64   `json:"take_from_id"`
}

func (t *toolbox) allocationInput(ctx context.Context, it itemArg) (models.AllocationInput, error) {
	paid := it.Paid
	in := models.AllocationInput{Kind: it.Kind, Title: it.Title, Amount: cents(it.Amount), GroupName: it.Group, Paid: &paid}
	if it.TakeFrom > 0 {
		in.TakeFromID = &it.TakeFrom
	}
	var err error
	if it.Kind == models.KindExpense && it.Category != "" {
		if in.CategoryID, err = t.categoryID(ctx, it.Category); err != nil {
			return in, err
		}
	}
	if it.Kind == models.KindSavings {
		if in.SavingsGoalID, err = t.goalID(ctx, it.Goal); err != nil {
			return in, err
		}
	}
	return in, in.Validate()
}

func (t *toolbox) categoryID(ctx context.Context, name string) (*int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	cats, err := t.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, c := range cats {
		if strings.EqualFold(c.Name, name) {
			id := c.ID
			return &id, nil
		}
		names = append(names, c.Name)
	}
	return nil, models.Invalid("нет категории «%s». Есть: %s. Можно создать через create_category", name, strings.Join(names, ", "))
}

func (t *toolbox) goalID(ctx context.Context, name string) (*int64, error) {
	goals, err := t.store.ListGoals(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, g := range goals {
		if strings.EqualFold(g.Name, strings.TrimSpace(name)) {
			if g.Archived {
				return nil, models.Invalid("цель «%s» завершена — сначала верните её в активные", g.Name)
			}
			id := g.ID
			return &id, nil
		}
		if !g.Archived {
			names = append(names, g.Name)
		}
	}
	return nil, models.Invalid("нет цели «%s». Есть: %s", name, strings.Join(names, ", "))
}

func allocView(a models.Allocation) map[string]any {
	v := map[string]any{"id": a.ID, "kind": a.Kind, "title": a.Title, "amount": rub(a.Amount)}
	if a.CategoryName != nil {
		v["category"] = *a.CategoryName
	}
	if a.SavingsGoalName != nil {
		v["goal"] = *a.SavingsGoalName
	}
	if a.GroupName != "" {
		v["group"] = a.GroupName
	}
	if a.Kind == models.KindExpense {
		v["paid"] = a.Paid
	}
	if a.Note != "" {
		v["note"] = a.Note
	}
	return v
}

func incomeView(in models.Income, withItems bool) map[string]any {
	v := map[string]any{
		"id": in.ID, "title": in.Title, "date": in.Date, "amount": rub(in.Amount),
		"spent": rub(in.Spent), "planned": rub(in.Planned), "reserved": rub(in.Reserved), "saved": rub(in.Saved), "remaining": rub(in.Remaining),
	}
	if in.TopUp > 0 {
		v["added_from_goals"] = rub(in.TopUp)
	}
	if withItems {
		items := make([]any, 0, len(in.Allocations))
		for _, a := range in.Allocations {
			items = append(items, allocView(a))
		}
		v["items"] = items
	}
	return v
}

func (t *toolbox) overview(ctx context.Context) (any, error) {
	s := t.store
	sum, err := s.Summary(ctx, t.now())
	if err != nil {
		return nil, err
	}
	settings, _ := s.GetSettings(ctx)
	cats, _ := s.ListCategories(ctx)
	goals, _ := s.ListGoals(ctx)
	tpls, _ := s.ListTemplates(ctx)
	incs, _ := s.ListIncomes(ctx, db.IncomeFilter{Limit: 5})
	open, err := t.envelopes(ctx)
	if err != nil {
		return nil, err
	}
	more := len(open) > maxEnvelopes
	open = open[:min(len(open), maxEnvelopes)]

	catNames := []string{}
	for _, c := range cats {
		catNames = append(catNames, c.Name)
	}
	gv := []any{}
	for _, g := range goals {
		gv = append(gv, map[string]any{"id": g.ID, "name": g.Name, "kind": g.Kind, "balance": rub(g.Balance), "target": rub(g.Target), "due_date": g.DueDate, "archived": g.Archived})
	}
	tv := []any{}
	for _, tp := range tpls {
		items := make([]any, 0, len(tp.Items))
		for _, it := range tp.Items {
			iv := map[string]any{"kind": it.Kind, "title": it.Title, "amount": rub(it.Amount)}
			if it.FillRest {
				iv["fill_rest"] = true
			}
			if it.GroupName != "" {
				iv["group"] = it.GroupName
			}
			items = append(items, iv)
		}
		tv = append(tv, map[string]any{"id": tp.ID, "name": tp.Name, "items": items})
	}
	iv := []any{}
	for _, in := range incs {
		iv = append(iv, incomeView(in, false))
	}
	m := sum.ThisMonth
	return map[string]any{
		"today":    t.now().Format("2006-01-02"),
		"currency": settings["currency"],
		"this_month": map[string]any{
			"received": rub(m.Received), "added_from_goals": rub(m.TopUp), "spent": rub(m.Spent), "planned": rub(m.Planned), "reserved": rub(m.Reserved), "saved": rub(m.Saved), "remaining": rub(m.Remaining),
		},
		"savings_balance": rub(sum.SavingsBalance), "reserve_balance": rub(sum.ReserveBalance),
		"open_envelopes": open, "open_envelopes_has_more": more, "categories": catNames, "goals": gv, "templates": tv, "recent_incomes": iv,
	}, nil
}
