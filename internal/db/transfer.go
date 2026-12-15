package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"xpense/internal/models"
)

func (s *Store) Transfer(ctx context.Context, fromID int64, in models.SavingsTransferInput) error {
	if fromID == in.ToGoalID {
		return models.Invalid("выберите другую цель")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var fromName, toName string
		var archived bool
		err := tx.QueryRowContext(ctx, `SELECT name FROM savings_goals WHERE id = ?`, fromID).Scan(&fromName)
		if errors.Is(err, sql.ErrNoRows) {
			return models.ErrNotFound
		} else if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT name, archived FROM savings_goals WHERE id = ?`, in.ToGoalID).Scan(&toName, &archived)
		if errors.Is(err, sql.ErrNoRows) {
			return models.Invalid("цель для перевода не найдена")
		} else if err != nil {
			return err
		}
		if archived {
			return models.Conflict("цель «%s» завершена — сначала верните её в активные", toName)
		}
		bal, err := goalBalance(ctx, tx, fromID)
		if err != nil {
			return err
		}
		if in.Amount > bal {
			return models.Conflict("с этой цели можно перевести не больше %s", money(bal))
		}
		add := func(goalID int64, kind, note string, peer any) (int64, error) {
			if in.Note != "" {
				note += ": " + in.Note
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note, is_transfer, peer_id)
				VALUES (?, ?, ?, ?, ?, 1, ?)`, goalID, kind, in.Amount, in.Date, note, peer)
			if err != nil {
				return 0, err
			}
			return res.LastInsertId()
		}
		out, err := add(fromID, models.TxWithdrawal, fmt.Sprintf("Перевод в «%s»", toName), nil)
		if err != nil {
			return err
		}
		into, err := add(in.ToGoalID, models.TxDeposit, fmt.Sprintf("Перевод из «%s»", fromName), out)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE savings_transactions SET peer_id = ? WHERE id = ?`, into, out)
		return err
	})
}
