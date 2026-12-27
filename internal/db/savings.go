package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"xpense/internal/models"
)

const goalSelect = `
SELECT g.id, g.name, g.icon, g.color, g.target, g.note, g.kind, g.due_date, g.archived, g.created_at,
       COALESCE(SUM(CASE WHEN t.kind = 'deposit' THEN t.amount WHEN t.is_transfer = 1 THEN -t.amount END), 0),
       COALESCE(SUM(CASE WHEN t.kind = 'withdrawal' AND t.is_transfer = 0 THEN t.amount END), 0)
FROM savings_goals g
LEFT JOIN savings_transactions t ON t.goal_id = g.id`

func scanGoal(sc interface{ Scan(...any) error }) (models.SavingsGoal, error) {
	var g models.SavingsGoal
	err := sc.Scan(&g.ID, &g.Name, &g.Icon, &g.Color, &g.Target, &g.Note, &g.Kind, &g.DueDate, &g.Archived, &g.CreatedAt, &g.Deposited, &g.Withdrawn)
	g.Balance = g.Deposited - g.Withdrawn
	return g, err
}

func (s *Store) ListGoals(ctx context.Context) ([]models.SavingsGoal, error) {
	rows, err := s.DB.QueryContext(ctx, goalSelect+" GROUP BY g.id ORDER BY g.archived, g.kind, g.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SavingsGoal{}
	for rows.Next() {
		g, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) GetGoal(ctx context.Context, id int64) (models.SavingsGoal, error) {
	g, err := scanGoal(s.DB.QueryRowContext(ctx, goalSelect+" WHERE g.id = ? GROUP BY g.id", id))
	if errors.Is(err, sql.ErrNoRows) {
		return g, models.ErrNotFound
	}
	return g, err
}

func (s *Store) CreateGoal(ctx context.Context, in models.SavingsGoalInput) (models.SavingsGoal, error) {
	if in.Kind == "" {
		in.Kind = models.GoalLong
	}
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO savings_goals (name, icon, color, target, note, kind, due_date, archived) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			in.Name, in.Icon, in.Color, in.Target, in.Note, in.Kind, in.DueDate, in.Archived)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		if in.InitialBalance > 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note) VALUES (?, 'deposit', ?, ?, ?)`,
				id, in.InitialBalance, time.Now().Format("2006-01-02"), "Начальный остаток")
		}
		return err
	})
	if err != nil {
		return models.SavingsGoal{}, err
	}
	return s.GetGoal(ctx, id)
}

func (s *Store) UpdateGoal(ctx context.Context, id int64, in models.SavingsGoalInput) (models.SavingsGoal, error) {
	if in.Kind == "" {
		in.Kind = models.GoalLong
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE savings_goals SET name = ?, icon = ?, color = ?, target = ?, note = ?, kind = ?, due_date = ?, archived = ? WHERE id = ?`,
		in.Name, in.Icon, in.Color, in.Target, in.Note, in.Kind, in.DueDate, in.Archived, id)
	if err != nil {
		return models.SavingsGoal{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.SavingsGoal{}, models.ErrNotFound
	}
	return s.GetGoal(ctx, id)
}

func (s *Store) DeleteGoal(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM savings_goals WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.ErrNotFound
	}
	return nil
}

const txSelect = `
SELECT t.id, t.goal_id, g.name, t.kind, t.amount, t.date, t.note, t.allocation_id, i.id, i.title, t.created_at, t.is_transfer
FROM savings_transactions t
JOIN savings_goals g ON g.id = t.goal_id
LEFT JOIN allocations a ON a.id = t.allocation_id
LEFT JOIN incomes i ON i.id = COALESCE(a.income_id, t.income_id)`

func scanTx(sc interface{ Scan(...any) error }) (models.SavingsTransaction, error) {
	var t models.SavingsTransaction
	var allocID, incomeID sql.NullInt64
	var incomeTitle sql.NullString
	err := sc.Scan(&t.ID, &t.GoalID, &t.GoalName, &t.Kind, &t.Amount, &t.Date, &t.Note, &allocID, &incomeID, &incomeTitle, &t.CreatedAt, &t.Transfer)
	t.AllocationID, t.IncomeID, t.IncomeTitle = nullInt(allocID), nullInt(incomeID), nullStr(incomeTitle)
	return t, err
}

func (s *Store) ListTransactions(ctx context.Context, goalID int64, limit int) ([]models.SavingsTransaction, error) {
	q := txSelect
	var args []any
	if goalID > 0 {
		if ok, err := exists(ctx, s.DB, "savings_goals", goalID); err != nil {
			return nil, err
		} else if !ok {
			return nil, models.ErrNotFound
		}
		q += " WHERE t.goal_id = ?"
		args = append(args, goalID)
	}
	q += " ORDER BY t.date DESC, t.id DESC"
	if limit > 0 {
		q += " LIMIT ?"
		args = append(args, limit)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SavingsTransaction{}
	for rows.Next() {
		t, err := scanTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) GetTransaction(ctx context.Context, id int64) (models.SavingsTransaction, error) {
	t, err := scanTx(s.DB.QueryRowContext(ctx, txSelect+" WHERE t.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, models.ErrNotFound
	}
	return t, err
}

func (s *Store) CreateTransaction(ctx context.Context, goalID int64, in models.SavingsTransactionInput) (models.SavingsTransaction, error) {
	var id int64
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		ok, err := exists(ctx, tx, "savings_goals", goalID)
		if err != nil {
			return err
		}
		if !ok {
			return models.ErrNotFound
		}
		if in.Kind == models.TxWithdrawal {
			bal, err := goalBalance(ctx, tx, goalID)
			if err != nil {
				return err
			}
			if in.Amount > bal {
				return models.Conflict("с этой цели можно снять не больше %s", money(bal))
			}
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO savings_transactions (goal_id, kind, amount, date, note) VALUES (?, ?, ?, ?, ?)`,
			goalID, in.Kind, in.Amount, in.Date, in.Note)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	if err != nil {
		return models.SavingsTransaction{}, err
	}
	t, err := scanTx(s.DB.QueryRowContext(ctx, txSelect+" WHERE t.id = ?", id))
	return t, err
}

func (s *Store) DeleteTransaction(ctx context.Context, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var goalID, amount int64
		var kind string
		var allocID, peerID, incomeID sql.NullInt64
		load := func(id int64) error {
			err := tx.QueryRowContext(ctx, `SELECT goal_id, kind, amount, allocation_id, peer_id, income_id FROM savings_transactions WHERE id = ?`, id).
				Scan(&goalID, &kind, &amount, &allocID, &peerID, &incomeID)
			if errors.Is(err, sql.ErrNoRows) {
				return models.ErrNotFound
			}
			return err
		}
		if err := load(id); err != nil {
			return err
		}
		if allocID.Valid {
			return models.Conflict("это пополнение пришло из дохода — удалите его в карточке дохода")
		}
		if incomeID.Valid {
			if err := undoTopUp(ctx, tx, incomeID.Int64, amount); err != nil {
				return err
			}
		}
		ids := []int64{id}
		if peerID.Valid {
			ids = append(ids, peerID.Int64)
		}
		for _, row := range ids {
			if err := load(row); err != nil {
				return err
			}
			if kind == models.TxDeposit {
				if err := ensureGoalCanLose(ctx, tx, goalID, amount); err != nil {
					return err
				}
			}
		}
		for _, row := range ids {
			if _, err := tx.ExecContext(ctx, `DELETE FROM savings_transactions WHERE id = ?`, row); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) UpdateTransaction(ctx context.Context, id int64, in models.SavingsTransactionInput) (models.SavingsTransaction, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var goalID, amount int64
		var kind string
		var allocID, incomeID sql.NullInt64
		var transfer bool
		err := tx.QueryRowContext(ctx, `SELECT goal_id, kind, amount, allocation_id, is_transfer, income_id FROM savings_transactions WHERE id = ?`, id).
			Scan(&goalID, &kind, &amount, &allocID, &transfer, &incomeID)
		if errors.Is(err, sql.ErrNoRows) {
			return models.ErrNotFound
		}
		if err != nil {
			return err
		}
		if allocID.Valid {
			return models.Conflict("это пополнение пришло из дохода — меняйте его в карточке дохода")
		}
		if transfer || incomeID.Valid {
			return models.Conflict("перевод нельзя изменить — удалите его и сделайте заново")
		}
		effect := func(k string, a int64) int64 {
			if k == models.TxDeposit {
				return a
			}
			return -a
		}
		bal, err := goalBalance(ctx, tx, goalID)
		if err != nil {
			return err
		}
		if next := bal - effect(kind, amount) + effect(in.Kind, in.Amount); next < 0 {
			return models.Conflict("баланс цели станет отрицательным (%s)", money(next))
		}
		_, err = tx.ExecContext(ctx, `UPDATE savings_transactions SET kind = ?, amount = ?, date = ?, note = ? WHERE id = ?`,
			in.Kind, in.Amount, in.Date, in.Note, id)
		return err
	})
	if err != nil {
		return models.SavingsTransaction{}, err
	}
	return scanTx(s.DB.QueryRowContext(ctx, txSelect+" WHERE t.id = ?", id))
}
