package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"xpense/internal/models"
)

func money(cents int64) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := fmt.Sprintf("%d", cents/100)
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	s := fmt.Sprintf("%s,%02d", b.String(), cents%100)
	if neg {
		return "-" + s
	}
	return s
}

type AllocationFilter struct {
	IncomeIDs  []int64
	Kind       string
	CategoryID *int64
	GoalID     *int64
	Paid       *bool
	From, To   string
	Search     string
	Limit      int
	Ascending  bool
}

const allocationSelect = `
SELECT a.id, a.income_id, i.title, i.date, a.kind, a.title, a.amount,
       a.category_id, c.name, c.icon, c.color,
       a.savings_goal_id, g.name, a.note, a.paid, a.group_name, a.created_at
FROM allocations a
JOIN incomes i ON i.id = a.income_id
LEFT JOIN categories c ON c.id = a.category_id
LEFT JOIN savings_goals g ON g.id = a.savings_goal_id`

func scanAllocation(sc interface{ Scan(...any) error }) (models.Allocation, error) {
	var a models.Allocation
	var catID, goalID sql.NullInt64
	var catName, catIcon, catColor, goalName sql.NullString
	err := sc.Scan(&a.ID, &a.IncomeID, &a.IncomeTitle, &a.IncomeDate, &a.Kind, &a.Title, &a.Amount,
		&catID, &catName, &catIcon, &catColor, &goalID, &goalName, &a.Note, &a.Paid, &a.GroupName, &a.CreatedAt)
	a.CategoryID, a.CategoryName, a.CategoryIcon, a.CategoryColor = nullInt(catID), nullStr(catName), nullStr(catIcon), nullStr(catColor)
	a.SavingsGoalID, a.SavingsGoalName = nullInt(goalID), nullStr(goalName)
	return a, err
}

func (s *Store) ListAllocations(ctx context.Context, f AllocationFilter) ([]models.Allocation, error) {
	var where []string
	var args []any
	if len(f.IncomeIDs) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?,", len(f.IncomeIDs)), ",")
		where = append(where, "a.income_id IN ("+ph+")")
		for _, id := range f.IncomeIDs {
			args = append(args, id)
		}
	}
	if f.Kind != "" {
		where = append(where, "a.kind = ?")
		args = append(args, f.Kind)
	}
	if f.CategoryID != nil {
		if *f.CategoryID == 0 {
			where = append(where, "a.category_id IS NULL AND a.kind = 'expense'")
		} else {
			where = append(where, "a.category_id = ?")
			args = append(args, *f.CategoryID)
		}
	}
	if f.GoalID != nil {
		where = append(where, "a.savings_goal_id = ?")
		args = append(args, *f.GoalID)
	}
	if f.Paid != nil {
		where = append(where, "a.paid = ?")
		args = append(args, *f.Paid)
	}
	if f.From != "" {
		where = append(where, "i.date >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "i.date <= ?")
		args = append(args, f.To)
	}
	q := allocationSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	if f.Ascending {
		q += " ORDER BY a.id ASC"
	} else {
		q += " ORDER BY i.date DESC, a.id DESC"
	}
	search := foldText(f.Search)
	if f.Limit > 0 && search == "" {
		q += " LIMIT ?"
		args = append(args, f.Limit)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Allocation{}
	for rows.Next() {
		a, err := scanAllocation(rows)
		if err != nil {
			return nil, err
		}
		if search != "" && !strings.Contains(foldText(a.Title+"\n"+a.Note+"\n"+a.IncomeTitle), search) {
			continue
		}
		out = append(out, a)
		if f.Limit > 0 && len(out) == f.Limit {
			break
		}
	}
	return out, rows.Err()
}

func foldText(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "ё", "е")
}

func (s *Store) GetAllocation(ctx context.Context, id int64) (models.Allocation, error) {
	a, err := scanAllocation(s.DB.QueryRowContext(ctx, allocationSelect+" WHERE a.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return a, models.ErrNotFound
	}
	return a, err
}

func resolveRefs(ctx context.Context, q querier, in *models.AllocationInput) error {
	if in.CategoryID != nil {
		ok, err := exists(ctx, q, "categories", *in.CategoryID)
		if err != nil {
			return err
		}
		if !ok {
			return models.Invalid("категория %d не существует", *in.CategoryID)
		}
	}
	if in.Kind == models.KindSavings {
		var name string
		err := q.QueryRowContext(ctx, `SELECT name FROM savings_goals WHERE id = ?`, *in.SavingsGoalID).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return models.Invalid("цель накоплений %d не существует", *in.SavingsGoalID)
		}
		if err != nil {
			return err
		}
		if in.Title == "" {
			in.Title = "В накопления: " + name
		}
	}
	return nil
}

func goalBalance(ctx context.Context, q querier, goalID int64) (int64, error) {
	var bal int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN kind = 'deposit' THEN amount ELSE -amount END), 0)
		FROM savings_transactions WHERE goal_id = ?`, goalID).Scan(&bal)
	return bal, err
}

func ensureGoalCanLose(ctx context.Context, q querier, goalID, amount int64) error {
	bal, err := goalBalance(ctx, q, goalID)
	if err != nil {
		return err
	}
	if bal-amount < 0 {
		var name string
		if err := q.QueryRowContext(ctx, `SELECT name FROM savings_goals WHERE id = ?`, goalID).Scan(&name); err != nil {
			return err
		}
		return models.Conflict("баланс цели «%s» станет отрицательным (%s) — эти деньги уже сняты", name, money(bal-amount))
	}
	return nil
}

func (s *Store) CreateAllocations(ctx context.Context, incomeID int64, items []models.AllocationInput) ([]models.Allocation, error) {
	if len(items) == 0 {
		return nil, models.Invalid("нечего добавлять")
	}
	var ids []int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		amount, date, allocated, err := incomeState(ctx, tx, incomeID)
		if err != nil {
			return err
		}
		for i := range items {
			if err := resolveRefs(ctx, tx, &items[i]); err != nil {
				return err
			}
		}
		shares, over := planSources(items, amount-allocated)
		if over > 0 {
			return models.Conflict("не хватает %s: свободный остаток дохода — %s", money(over), money(amount-allocated))
		}
		for _, sh := range shares {
			if err := takeFrom(ctx, tx, incomeID, sh.id, sh.need, 0); err != nil {
				return err
			}
		}
		for _, in := range items {
			id, err := insertAllocation(ctx, tx, incomeID, date, in)
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]models.Allocation, 0, len(ids))
	for _, id := range ids {
		a, err := s.GetAllocation(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

type sourceShare struct {
	id, need int64
}

func planSources(items []models.AllocationInput, free int64) (shares []sourceShare, over int64) {
	var fallback *int64
	for _, it := range items {
		if it.TakeFromID != nil {
			fallback = it.TakeFromID
			break
		}
	}
	for _, it := range items {
		src := it.TakeFromID
		if src == nil {
			src = fallback
		}
		if short := it.Amount - free; short > 0 && src != nil {
			i := slices.IndexFunc(shares, func(s sourceShare) bool { return s.id == *src })
			if i < 0 {
				shares = append(shares, sourceShare{id: *src})
				i = len(shares) - 1
			}
			shares[i].need += short
			free += short
		}
		free -= it.Amount
	}
	return shares, max(0, -free)
}

func insertAllocation(ctx context.Context, tx *sql.Tx, incomeID int64, date string, in models.AllocationInput) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO allocations (income_id, kind, title, amount, category_id, savings_goal_id, note, paid, group_name)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, incomeID, in.Kind, in.Title, in.Amount, in.CategoryID, in.SavingsGoalID, in.Note, in.IsPaid(), in.GroupName)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || in.Kind != models.KindSavings {
		return id, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note, allocation_id)
		VALUES (?, 'deposit', ?, ?, ?, ?)`, *in.SavingsGoalID, in.Amount, date, in.Title, id)
	return id, err
}

func (s *Store) SpendFromEnvelope(ctx context.Context, envelopeID int64, in models.AllocationInput) (models.Allocation, error) {
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var incomeID int64
		var category sql.NullInt64
		var group string
		err := tx.QueryRowContext(ctx, `SELECT income_id, category_id, group_name FROM allocations WHERE id = ?`, envelopeID).Scan(&incomeID, &category, &group)
		if errors.Is(err, sql.ErrNoRows) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if in.CategoryID == nil {
			in.CategoryID = nullInt(category)
		}
		if in.GroupName == "" {
			in.GroupName = group
		}
		if err := resolveRefs(ctx, tx, &in); err != nil {
			return err
		}
		_, date, _, err := incomeState(ctx, tx, incomeID)
		if err != nil {
			return err
		}
		if err := takeFrom(ctx, tx, incomeID, envelopeID, in.Amount, 0); err != nil {
			return err
		}
		id, err = insertAllocation(ctx, tx, incomeID, date, in)
		return err
	})
	if err != nil {
		return models.Allocation{}, err
	}
	return s.GetAllocation(ctx, id)
}

type allocRow struct {
	incomeID int64
	kind     string
	amount   int64
	goalID   sql.NullInt64
}

func loadAllocRow(ctx context.Context, q querier, id int64) (allocRow, error) {
	var r allocRow
	err := q.QueryRowContext(ctx, `SELECT income_id, kind, amount, savings_goal_id FROM allocations WHERE id = ?`, id).
		Scan(&r.incomeID, &r.kind, &r.amount, &r.goalID)
	if errors.Is(err, sql.ErrNoRows) {
		err = models.ErrNotFound
	}
	return r, err
}

func (s *Store) UpdateAllocation(ctx context.Context, id int64, in models.AllocationInput) (models.Allocation, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		old, err := loadAllocRow(ctx, tx, id)
		if err != nil {
			return err
		}
		amount, date, allocated, err := incomeState(ctx, tx, old.incomeID)
		if err != nil {
			return err
		}
		if err := resolveRefs(ctx, tx, &in); err != nil {
			return err
		}
		if short := allocated - old.amount + in.Amount - amount; short > 0 && in.TakeFromID != nil {
			if err := takeFrom(ctx, tx, old.incomeID, *in.TakeFromID, short, id); err != nil {
				return err
			}
			allocated -= short
		}
		if next := allocated - old.amount + in.Amount; next > amount {
			return models.Conflict("не хватает %s: чтобы увеличить статью с %s до %s, нужно ещё %s, а свободный остаток дохода — %s",
				money(next-amount), money(old.amount), money(in.Amount), money(in.Amount-old.amount), money(amount-allocated))
		}

		oldHasDeposit := old.kind == models.KindSavings && old.goalID.Valid
		newIsSavings := in.Kind == models.KindSavings
		switch {
		case oldHasDeposit && newIsSavings:
			loss := old.amount
			if old.goalID.Int64 == *in.SavingsGoalID {
				loss -= in.Amount
			}
			if loss > 0 {
				if err := ensureGoalCanLose(ctx, tx, old.goalID.Int64, loss); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE savings_transactions SET goal_id = ?, amount = ?, note = ?, date = ? WHERE allocation_id = ?`,
				*in.SavingsGoalID, in.Amount, in.Title, date, id); err != nil {
				return err
			}
		case oldHasDeposit && !newIsSavings:
			if err := ensureGoalCanLose(ctx, tx, old.goalID.Int64, old.amount); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM savings_transactions WHERE allocation_id = ?`, id); err != nil {
				return err
			}
		case newIsSavings:
			if _, err := tx.ExecContext(ctx, `DELETE FROM savings_transactions WHERE allocation_id = ?`, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note, allocation_id)
				VALUES (?, 'deposit', ?, ?, ?, ?)`, *in.SavingsGoalID, in.Amount, date, in.Title, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE allocations SET kind = ?, title = ?, amount = ?, category_id = ?, savings_goal_id = ?, note = ?, paid = ?, group_name = ? WHERE id = ?`,
			in.Kind, in.Title, in.Amount, in.CategoryID, in.SavingsGoalID, in.Note, in.IsPaid(), in.GroupName, id)
		return err
	})
	if err != nil {
		return models.Allocation{}, err
	}
	return s.GetAllocation(ctx, id)
}

func (s *Store) SetAllocationPaid(ctx context.Context, id int64, paid bool) (models.Allocation, error) {
	old, err := loadAllocRow(ctx, s.DB, id)
	if err != nil {
		return models.Allocation{}, err
	}
	if old.kind != models.KindExpense {
		return models.Allocation{}, models.Invalid("отмечать «потрачено» можно только расходы")
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE allocations SET paid = ? WHERE id = ?`, paid, id); err != nil {
		return models.Allocation{}, err
	}
	return s.GetAllocation(ctx, id)
}

func (s *Store) DeleteAllocation(ctx context.Context, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		old, err := loadAllocRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if old.kind == models.KindSavings && old.goalID.Valid {
			if err := ensureGoalCanLose(ctx, tx, old.goalID.Int64, old.amount); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM allocations WHERE id = ?`, id)
		return err
	})
}

func takeFrom(ctx context.Context, tx *sql.Tx, incomeID, srcID, need, selfID int64) error {
	if srcID == selfID {
		return models.Invalid("нельзя взять деньги из этой же статьи")
	}
	var src allocRow
	var title string
	var paid bool
	err := tx.QueryRowContext(ctx, `SELECT income_id, kind, amount, savings_goal_id, title, paid FROM allocations WHERE id = ?`, srcID).
		Scan(&src.incomeID, &src.kind, &src.amount, &src.goalID, &title, &paid)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && src.incomeID != incomeID) {
		return models.Invalid("статья-источник не найдена в этом доходе")
	}
	if err != nil {
		return err
	}
	if src.kind == models.KindExpense && paid {
		return models.Conflict("«%s» уже потрачено — оттуда взять нельзя", title)
	}
	if src.amount < need {
		return models.Conflict("в «%s» только %s, а нужно %s", title, money(src.amount), money(need))
	}
	return shrinkAllocation(ctx, tx, srcID, src, need)
}
