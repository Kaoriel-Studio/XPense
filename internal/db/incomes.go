package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"xpense/internal/models"
)

const returnedSavings = `
SELECT s.income_id,
       SUM(CASE WHEN g.kind = 'short' THEN 0 ELSE MIN(s.amount, t.amount) END) AS saved,
       SUM(CASE WHEN g.kind = 'short' THEN MIN(s.amount, t.amount) ELSE 0 END) AS reserved
FROM (SELECT income_id, savings_goal_id AS goal_id, SUM(amount) AS amount FROM allocations
      WHERE kind = 'savings' AND savings_goal_id IS NOT NULL GROUP BY income_id, savings_goal_id) s
JOIN (SELECT income_id, goal_id, SUM(amount) AS amount FROM savings_transactions
      WHERE income_id IS NOT NULL GROUP BY income_id, goal_id) t ON t.income_id = s.income_id AND t.goal_id = s.goal_id
JOIN savings_goals g ON g.id = s.goal_id
GROUP BY s.income_id`

const incomeSelect = `
SELECT i.id, i.title, i.amount, i.topup - COALESCE(r.saved + r.reserved, 0), i.date, i.note, i.created_at,
       COALESCE(SUM(CASE WHEN a.kind = 'expense' AND a.paid = 1 THEN a.amount END), 0) AS spent,
       COALESCE(SUM(CASE WHEN a.kind = 'expense' AND a.paid = 0 THEN a.amount END), 0) AS planned,
       COALESCE(SUM(CASE WHEN a.kind = 'savings' AND COALESCE(g.kind, 'long') = 'long' THEN a.amount END), 0) - COALESCE(r.saved, 0) AS saved,
       COALESCE(SUM(CASE WHEN a.kind = 'savings' AND g.kind = 'short' THEN a.amount END), 0) - COALESCE(r.reserved, 0) AS reserved
FROM incomes i
LEFT JOIN allocations a ON a.income_id = i.id
LEFT JOIN savings_goals g ON g.id = a.savings_goal_id
LEFT JOIN (` + returnedSavings + `) r ON r.income_id = i.id`

func scanIncome(sc interface{ Scan(...any) error }) (models.Income, error) {
	var in models.Income
	err := sc.Scan(&in.ID, &in.Title, &in.Amount, &in.TopUp, &in.Date, &in.Note, &in.CreatedAt, &in.Spent, &in.Planned, &in.Saved, &in.Reserved)
	in.Remaining = in.Amount + in.TopUp - in.Spent - in.Planned - in.Saved - in.Reserved
	in.Allocations = []models.Allocation{}
	return in, err
}

type IncomeFilter struct {
	From, To string
	Limit    int
}

func (s *Store) ListIncomes(ctx context.Context, f IncomeFilter) ([]models.Income, error) {
	var where []string
	var args []any
	if f.From != "" {
		where = append(where, "i.date >= ?")
		args = append(args, f.From)
	}
	if f.To != "" {
		where = append(where, "i.date <= ?")
		args = append(args, f.To)
	}
	q := incomeSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " GROUP BY i.id ORDER BY i.date DESC, i.id DESC"
	if f.Limit > 0 {
		q += " LIMIT ?"
		args = append(args, f.Limit)
	}
	out := []models.Income{}
	index := map[int64]int{}
	err := eachRow(ctx, s.DB, q, func(rows *sql.Rows) error {
		in, err := scanIncome(rows)
		if err != nil {
			return err
		}
		index[in.ID] = len(out)
		out = append(out, in)
		return nil
	}, args...)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(out))
	for _, in := range out {
		ids = append(ids, in.ID)
	}
	allocs, err := s.ListAllocations(ctx, AllocationFilter{IncomeIDs: ids, Ascending: true})
	if err != nil {
		return nil, err
	}
	for _, a := range allocs {
		i := index[a.IncomeID]
		out[i].Allocations = append(out[i].Allocations, a)
	}
	return out, nil
}

func (s *Store) GetIncome(ctx context.Context, id int64) (models.Income, error) {
	in, err := scanIncome(s.DB.QueryRowContext(ctx, incomeSelect+" WHERE i.id = ? GROUP BY i.id", id))
	if errors.Is(err, sql.ErrNoRows) {
		return in, models.ErrNotFound
	}
	if err != nil {
		return in, err
	}
	allocs, err := s.ListAllocations(ctx, AllocationFilter{IncomeIDs: []int64{id}, Ascending: true})
	if err != nil {
		return in, err
	}
	in.Allocations = allocs
	return in, nil
}

func (s *Store) CreateIncome(ctx context.Context, in models.IncomeInput) (models.Income, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO incomes (title, amount, date, note) VALUES (?, ?, ?, ?)`,
		in.Title, in.Amount, in.Date, in.Note)
	if err != nil {
		return models.Income{}, err
	}
	id, _ := res.LastInsertId()
	return s.GetIncome(ctx, id)
}

func incomeState(ctx context.Context, q querier, id int64) (capacity int64, date string, allocated int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT i.amount + i.topup, i.date, COALESCE((SELECT SUM(amount) FROM allocations WHERE income_id = i.id), 0)
		FROM incomes i WHERE i.id = ?`, id).Scan(&capacity, &date, &allocated)
	if errors.Is(err, sql.ErrNoRows) {
		err = models.ErrNotFound
	}
	return
}

func (s *Store) UpdateIncome(ctx context.Context, id int64, in models.IncomeInput) (models.Income, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		_, _, allocated, err := incomeState(ctx, tx, id)
		if err != nil {
			return err
		}
		var topUp int64
		if err := tx.QueryRowContext(ctx, `SELECT topup FROM incomes WHERE id = ?`, id).Scan(&topUp); err != nil {
			return err
		}
		allocated -= topUp
		if in.Amount < allocated {
			return models.Conflict("сумма (%s) меньше уже распределённой из этого дохода (%s)", money(in.Amount), money(allocated))
		}
		if _, err := tx.ExecContext(ctx, `UPDATE incomes SET title = ?, amount = ?, date = ?, note = ? WHERE id = ?`,
			in.Title, in.Amount, in.Date, in.Note, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE savings_transactions SET date = ?
			WHERE allocation_id IN (SELECT id FROM allocations WHERE income_id = ?)`, in.Date, id)
		return err
	})
	if err != nil {
		return models.Income{}, err
	}
	return s.GetIncome(ctx, id)
}

func (s *Store) DeleteIncome(ctx context.Context, id int64) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, _, _, err := incomeState(ctx, tx, id); err != nil {
			return err
		}
		type pending struct{ goal, amount int64 }
		var checks []pending
		err := eachRow(ctx, tx, `SELECT t.goal_id, SUM(CASE WHEN t.kind = 'deposit' THEN t.amount ELSE -t.amount END) FROM savings_transactions t
			LEFT JOIN allocations a ON a.id = t.allocation_id
			WHERE a.income_id = ? OR t.income_id = ? GROUP BY t.goal_id`, func(rows *sql.Rows) error {
			var p pending
			if err := rows.Scan(&p.goal, &p.amount); err != nil {
				return err
			}
			checks = append(checks, p)
			return nil
		}, id, id)
		if err != nil {
			return err
		}
		for _, p := range checks {
			if err := ensureGoalCanLose(ctx, tx, p.goal, p.amount); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM incomes WHERE id = ?`, id)
		return err
	})
}
