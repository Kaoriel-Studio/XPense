package db

import (
	"context"
	"database/sql"
	"errors"

	"xpense/internal/models"
)

type MoneyMove struct {
	FromID   int64
	ToID     int64
	NewTitle string
	Amount   int64
}

func (s *Store) MoveMoney(ctx context.Context, m MoneyMove) (targetID int64, err error) {
	if m.ToID == 0 && m.NewTitle == "" {
		return 0, models.Invalid("укажите, куда перенести деньги")
	}
	if m.FromID == m.ToID {
		return 0, models.Invalid("нельзя взять деньги из этой же статьи")
	}
	if m.Amount < 0 {
		return 0, models.Invalid("сумма должна быть больше нуля")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		src, err := loadAllocRow(ctx, tx, m.FromID)
		if err != nil {
			return err
		}
		from, err := scanAllocation(tx.QueryRowContext(ctx, allocationSelect+" WHERE a.id = ?", m.FromID))
		if err != nil {
			return err
		}
		amount := m.Amount
		if amount == 0 {
			amount = src.amount
		}
		if amount > src.amount {
			return models.Conflict("в «%s» только %s, а нужно %s", from.Title, money(src.amount), money(amount))
		}
		if m.ToID == 0 {
			in := models.AllocationInput{Kind: models.KindExpense, Title: m.NewTitle, Amount: amount, CategoryID: from.CategoryID, GroupName: from.GroupName}
			if err := in.Validate(); err != nil {
				return err
			}
			if targetID, err = insertAllocation(ctx, tx, src.incomeID, from.IncomeDate, in); err != nil {
				return err
			}
			return shrinkAllocation(ctx, tx, m.FromID, src, amount)
		}
		targetID = m.ToID
		dst, err := loadAllocRow(ctx, tx, m.ToID)
		if errors.Is(err, models.ErrNotFound) {
			return models.Invalid("статья, куда перенести деньги, не найдена")
		}
		if err != nil {
			return err
		}
		if dst.incomeID != src.incomeID {
			return models.Conflict("статьи из разных доходов — деньги между доходами не переносятся")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE allocations SET amount = amount + ? WHERE id = ?`, amount, m.ToID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE savings_transactions SET amount = amount + ? WHERE allocation_id = ?`, amount, m.ToID); err != nil {
			return err
		}
		return shrinkAllocation(ctx, tx, m.FromID, src, amount)
	})
	return targetID, err
}

func shrinkAllocation(ctx context.Context, tx *sql.Tx, id int64, row allocRow, amount int64) error {
	if row.kind == models.KindSavings && row.goalID.Valid {
		if err := ensureGoalCanLose(ctx, tx, row.goalID.Int64, amount); err != nil {
			return err
		}
	}
	if row.amount == amount {
		_, err := tx.ExecContext(ctx, `DELETE FROM allocations WHERE id = ?`, id)
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE allocations SET amount = amount - ? WHERE id = ?`, amount, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE savings_transactions SET amount = amount - ? WHERE allocation_id = ?`, amount, id)
	return err
}
