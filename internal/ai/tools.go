package ai

import (
	"context"
	"encoding/json"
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
	"paid":         boolean("expense already spent (default false: still in its envelope)"),
	"take_from_id": integer("when the income has too little left: id of another item of the same income to take the shortfall from"),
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
	fn("get_overview", "Overview: currency, this month's totals, categories, goals, templates, latest incomes.", obj(map[string]any{})),
	fn("list_incomes", "Incomes with all their items, newest first.", obj(map[string]any{
		"limit": integer("how many incomes (default 3)"), "from": str("from date, " + dateHint), "to": str("to date, " + dateHint),
	})),
	fn("search_allocations", "Search items across all incomes.", obj(map[string]any{
		"query": str("text in the title"), "kind": kindEnum,
		"paid": boolean("only spent (true) or only still in envelopes (false)"), "limit": integer("default 50"),
	})),
	fn("create_income", "Add an income.", obj(map[string]any{
		"title": str("title, e.g. \"Salary 28.12\""), "amount": num("amount in major currency units"), "date": str(dateHint), "note": str("note"),
	}, "title", "amount", "date")),
	fn("add_allocations", "Add items to an income (no more than what is left, unless take_from_id is set).", obj(map[string]any{
		"income_id": integer("income id"), "items": map[string]any{"type": "array", "items": itemSchema},
	}, "income_id", "items")),
	fn("update_allocation", "Change an item: pass only the fields that change.", obj(map[string]any{
		"id": integer("item id"), "title": str(""), "amount": num("major currency units"), "category": str("category; empty string removes it"),
		"goal": str("goal (for kind=savings)"), "group": str("group; empty string removes it"), "paid": boolean(""), "note": str(""),
	}, "id")),
	fn("set_paid", "Mark expenses as spent, or put them back into their envelopes.", obj(map[string]any{
		"ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}, "paid": boolean(""),
	}, "ids", "paid")),
	fn("delete_allocation", "Delete an item.", obj(map[string]any{"id": integer("")}, "id")),
	fn("create_category", "Create an expense category.", obj(map[string]any{
		"name": str(""), "icon": str("pixelarticons icon name, e.g. gift, home, car"), "color": str("#rrggbb"),
	}, "name")),
	fn("create_goal", "Create a goal: long = real savings, short = reserve for upcoming spending.", obj(map[string]any{
		"name": str(""), "kind": map[string]any{"type": "string", "enum": []string{"long", "short"}},
		"target": num("target amount in major currency units"), "due_date": str("due date " + dateHint + " (for short)"), "note": str(""),
		"initial_balance": num("money already in this pot before tracking started, in major currency units (recorded as an opening deposit)"),
	}, "name", "kind")),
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
	"create_income": true, "add_allocations": true, "update_allocation": true, "set_paid": true, "delete_allocation": true,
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

func (t *toolbox) run(ctx context.Context, name, args string) (string, bool) {
	if strings.TrimSpace(args) == "" {
		args = "{}"
	}
	out, err := t.dispatch(ctx, name, json.RawMessage(args))
	if err != nil {
		b, _ := json.Marshal(map[string]string{"error": errorText(err)})
		return string(b), false
	}
	b, _ := json.Marshal(out)
	return string(b), mutating[name]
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
		if a.Limit <= 0 || a.Limit > 24 {
			a.Limit = 3
		}
		incs, err := s.ListIncomes(ctx, db.IncomeFilter{From: a.From, To: a.To, Limit: a.Limit})
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, in := range incs {
			out = append(out, incomeView(in, true))
		}
		return out, nil

	case "search_allocations":
		var a struct {
			Query, Kind string
			Paid        *bool
			Limit       int
		}
		if err := decode(&a); err != nil {
			return nil, err
		}
		if a.Limit <= 0 || a.Limit > 200 {
			a.Limit = 50
		}
		list, err := s.ListAllocations(ctx, db.AllocationFilter{Search: a.Query, Kind: a.Kind, Paid: a.Paid, Limit: a.Limit})
		if err != nil {
			return nil, err
		}
		out := []any{}
		for _, al := range list {
			v := allocView(al)
			v["income"] = fmt.Sprintf("%s (id %d, %s)", al.IncomeTitle, al.IncomeID, al.IncomeDate)
			out = append(out, v)
		}
		return out, nil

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
			return nil, err
		}
		inc, _ := s.GetIncome(ctx, a.IncomeID)
		return map[string]any{"added": len(created), "income_remaining": rub(inc.Remaining)}, nil

	case "update_allocation":
		var a struct {
			ID                           int64
			Title, Category, Goal, Group *string
			Note                         *string
			Amount                       *float64
			Paid                         *bool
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
			return nil, err
		}
		return allocView(al), nil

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
			return nil, err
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
			"received": rub(b.Received), "spent": rub(b.Spent), "planned": rub(b.Planned), "reserved": rub(b.Reserved),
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
			"received": rub(m.Received), "spent": rub(m.Spent), "planned": rub(m.Planned), "reserved": rub(m.Reserved), "saved": rub(m.Saved), "remaining": rub(m.Remaining),
		},
		"savings_balance": rub(sum.SavingsBalance), "reserve_balance": rub(sum.ReserveBalance),
		"categories": catNames, "goals": gv, "templates": tv, "recent_incomes": iv,
	}, nil
}
