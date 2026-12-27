package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"xpense/internal/models"
)

func (s *Store) GoalToIncome(ctx context.Context, goalID int64, in models.GoalToIncomeInput) (models.GoalToIncomeResult, error) {
	var out models.GoalToIncomeResult
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var goalName string
		err := tx.QueryRowContext(ctx, `SELECT name FROM savings_goals WHERE id = ?`, goalID).Scan(&goalName)
		if errors.Is(err, sql.ErrNoRows) {
			return models.ErrNotFound
		} else if err != nil {
			return err
		}
		bal, err := goalBalance(ctx, tx, goalID)
		if err != nil {
			return err
		}
		if in.Amount > bal {
			return models.Conflict("с этой цели можно перевести не больше %s", money(bal))
		}
		where := in.NewEnvelope
		out.IncomeID = in.IncomeID
		if in.EnvelopeID > 0 {
			var kind string
			var paid bool
			err := tx.QueryRowContext(ctx, `SELECT income_id, kind, title, paid FROM allocations WHERE id = ?`, in.EnvelopeID).Scan(&out.IncomeID, &kind, &where, &paid)
			if errors.Is(err, sql.ErrNoRows) {
				return models.Invalid("конверт, куда перевести деньги, не найден")
			} else if err != nil {
				return err
			}
			if kind != models.KindExpense {
				return models.Invalid("«%s» — это накопления, а не конверт: переводите между целями", where)
			}
			if paid {
				return models.Conflict("«%s» уже потрачено — выберите открытый конверт", where)
			}
		}
		_, date, _, err := incomeState(ctx, tx, out.IncomeID)
		if errors.Is(err, models.ErrNotFound) {
			return models.Invalid("доход, куда перевести деньги, не найден")
		} else if err != nil {
			return err
		}
		note := "В бюджет"
		if where != "" {
			note = fmt.Sprintf("В конверт «%s»", where)
		}
		if in.Note != "" {
			note += ": " + in.Note
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note, income_id) VALUES (?, 'withdrawal', ?, ?, ?, ?)`,
			goalID, in.Amount, in.Date, note, out.IncomeID); err != nil {
			return err
		}
		if err := addTopUp(ctx, tx, out.IncomeID, in.Amount); err != nil {
			return err
		}
		switch {
		case in.EnvelopeID > 0:
			out.EnvelopeID = in.EnvelopeID
			_, err = tx.ExecContext(ctx, `UPDATE allocations SET amount = amount + ? WHERE id = ?`, in.Amount, in.EnvelopeID)
		case in.NewEnvelope != "":
			item := models.AllocationInput{Kind: models.KindExpense, Title: in.NewEnvelope, Amount: in.Amount}
			if err := item.Validate(); err != nil {
				return err
			}
			out.EnvelopeID, err = insertAllocation(ctx, tx, out.IncomeID, date, item)
		}
		return err
	})
	return out, err
}

func (s *Store) ExpenseToGoal(ctx context.Context, allocationID, goalID, amount int64) error {
	if amount < 0 {
		return models.Invalid("сумма должна быть больше нуля")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		src, err := loadAllocRow(ctx, tx, allocationID)
		if err != nil {
			return err
		}
		from, err := scanAllocation(tx.QueryRowContext(ctx, allocationSelect+" WHERE a.id = ?", allocationID))
		if err != nil {
			return err
		}
		if src.kind != models.KindExpense {
			return models.Invalid("«%s» — это накопления, а не конверт: переводите между целями", from.Title)
		}
		if amount == 0 {
			amount = src.amount
		}
		if amount > src.amount {
			return models.Conflict("в «%s» только %s, а нужно %s", from.Title, money(src.amount), money(amount))
		}
		var goalName string
		var archived bool
		err = tx.QueryRowContext(ctx, `SELECT name, archived FROM savings_goals WHERE id = ?`, goalID).Scan(&goalName, &archived)
		if errors.Is(err, sql.ErrNoRows) {
			return models.Invalid("цель для перевода не найдена")
		} else if err != nil {
			return err
		}
		if archived {
			return models.Conflict("цель «%s» завершена — сначала верните её в активные", goalName)
		}
		if err := shrinkAllocation(ctx, tx, allocationID, src, amount); err != nil {
			return err
		}
		rest, err := returnTopUp(ctx, tx, src.incomeID, goalID, amount)
		if err != nil || rest == 0 {
			return err
		}
		return saveFromIncome(ctx, tx, from, goalID, rest)
	})
}

func returnTopUp(ctx context.Context, tx *sql.Tx, incomeID, goalID, amount int64) (rest int64, err error) {
	type row struct{ id, amount int64 }
	var rows []row
	err = eachRow(ctx, tx, `SELECT id, amount FROM savings_transactions WHERE income_id = ? AND goal_id = ? ORDER BY id DESC`, func(r *sql.Rows) error {
		var t row
		if err := r.Scan(&t.id, &t.amount); err != nil {
			return err
		}
		rows = append(rows, t)
		return nil
	}, incomeID, goalID)
	if err != nil {
		return 0, err
	}
	rest = amount
	for _, t := range rows {
		if rest == 0 {
			break
		}
		back := min(rest, t.amount)
		if back == t.amount {
			_, err = tx.ExecContext(ctx, `DELETE FROM savings_transactions WHERE id = ?`, t.id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE savings_transactions SET amount = amount - ? WHERE id = ?`, back, t.id)
		}
		if err != nil {
			return 0, err
		}
		rest -= back
	}
	return rest, addTopUp(ctx, tx, incomeID, rest-amount)
}

func saveFromIncome(ctx context.Context, tx *sql.Tx, from models.Allocation, goalID, amount int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT id FROM allocations WHERE income_id = ? AND kind = 'savings' AND savings_goal_id = ? ORDER BY id LIMIT 1`, from.IncomeID, goalID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		in := models.AllocationInput{Kind: models.KindSavings, Amount: amount, SavingsGoalID: &goalID, GroupName: from.GroupName}
		if err := resolveRefs(ctx, tx, &in); err != nil {
			return err
		}
		_, err := insertAllocation(ctx, tx, from.IncomeID, from.IncomeDate, in)
		return err
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE allocations SET amount = amount + ? WHERE id = ?`, amount, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE savings_transactions SET amount = amount + ? WHERE allocation_id = ?`, amount, id)
	return err
}

func addTopUp(ctx context.Context, tx *sql.Tx, incomeID, delta int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE incomes SET topup = topup + ? WHERE id = ?`, delta, incomeID)
	return err
}

func undoTopUp(ctx context.Context, tx *sql.Tx, incomeID, amount int64) error {
	capacity, _, allocated, err := incomeState(ctx, tx, incomeID)
	if err != nil {
		return err
	}
	if free := capacity - allocated; amount > free {
		return models.Conflict("эти деньги уже распределены в доходе: свободно %s, а вернуть нужно %s — сначала уменьшите конверт", money(free), money(amount))
	}
	return addTopUp(ctx, tx, incomeID, -amount)
}
