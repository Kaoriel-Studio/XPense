package db

import (
	"context"
	"database/sql"
	"math"
	"strconv"
	"time"

	"xpense/internal/models"
)

const comparisonLimit = 24

const longGoalTx = `goal_id IN (SELECT id FROM savings_goals WHERE kind = 'long')`

func (s *Store) Analytics(ctx context.Context, incomeID int64, from, to string) (models.Analytics, error) {
	out := models.Analytics{ByCategory: []models.CategorySlice{}, SavingsGrowth: []models.GrowthPoint{}, Comparison: []models.IncomeComparison{}}
	var err error
	if incomeID > 0 {
		inc, err := s.GetIncome(ctx, incomeID)
		if err != nil {
			return out, err
		}
		out.Mode = "income"
		out.Income = &inc
		out.Breakdown = models.Totals{Received: inc.Amount, TopUp: inc.TopUp, Spent: inc.Spent, Planned: inc.Planned, Saved: inc.Saved, Reserved: inc.Reserved, Remaining: inc.Remaining}
		out.Deposits = inc.Saved
		if out.ByCategory, err = s.categorySlices(ctx, "a.income_id = ?", incomeID); err != nil {
			return out, err
		}
		if out.Comparison, err = s.comparison(ctx, "(i.date < ? OR (i.date = ? AND i.id <= ?))", inc.Date, inc.Date, inc.ID); err != nil {
			return out, err
		}
		out.SavingsGrowth, err = s.savingsGrowth(ctx, "", "")
		return out, err
	}

	out.Mode = "range"
	out.From, out.To = from, to
	if err = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(i.amount), 0), COALESCE(SUM(i.topup), 0),
		       COALESCE((SELECT SUM(a.amount) FROM allocations a JOIN incomes x ON x.id = a.income_id WHERE a.kind = 'expense' AND a.paid = 1 AND x.date BETWEEN ? AND ?), 0),
		       COALESCE((SELECT SUM(a.amount) FROM allocations a JOIN incomes x ON x.id = a.income_id WHERE a.kind = 'expense' AND a.paid = 0 AND x.date BETWEEN ? AND ?), 0),
		       COALESCE((SELECT SUM(a.amount) FROM allocations a JOIN incomes x ON x.id = a.income_id LEFT JOIN savings_goals g ON g.id = a.savings_goal_id
		                 WHERE a.kind = 'savings' AND COALESCE(g.kind, 'long') = 'long' AND x.date BETWEEN ? AND ?), 0),
		       COALESCE((SELECT SUM(a.amount) FROM allocations a JOIN incomes x ON x.id = a.income_id JOIN savings_goals g ON g.id = a.savings_goal_id
		                 WHERE a.kind = 'savings' AND g.kind = 'short' AND x.date BETWEEN ? AND ?), 0)
		FROM incomes i WHERE i.date BETWEEN ? AND ?`, from, to, from, to, from, to, from, to, from, to).
		Scan(&out.Breakdown.Received, &out.Breakdown.TopUp, &out.Breakdown.Spent, &out.Breakdown.Planned, &out.Breakdown.Saved, &out.Breakdown.Reserved); err != nil {
		return out, err
	}
	out.Breakdown.Remaining = out.Breakdown.Received + out.Breakdown.TopUp - out.Breakdown.Spent - out.Breakdown.Planned - out.Breakdown.Saved - out.Breakdown.Reserved
	if err = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN kind = 'deposit' THEN amount END), 0),
		       COALESCE(SUM(CASE WHEN kind = 'withdrawal' THEN amount END), 0)
		FROM savings_transactions WHERE date BETWEEN ? AND ? AND `+longGoalTx+`
		  AND (peer_id IS NULL OR peer_id NOT IN (SELECT id FROM savings_transactions WHERE `+longGoalTx+`))`, from, to).Scan(&out.Deposits, &out.Withdrawals); err != nil {
		return out, err
	}
	if out.ByCategory, err = s.categorySlices(ctx, "i.date BETWEEN ? AND ?", from, to); err != nil {
		return out, err
	}
	if out.Comparison, err = s.comparison(ctx, "i.date BETWEEN ? AND ?", from, to); err != nil {
		return out, err
	}
	out.SavingsGrowth, err = s.savingsGrowth(ctx, from, to)
	return out, err
}

func (s *Store) categorySlices(ctx context.Context, where string, args ...any) ([]models.CategorySlice, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT a.category_id, COALESCE(c.name, 'Uncategorized'), COALESCE(c.icon, 'coins'), COALESCE(c.color, '#64748b'), SUM(a.amount)
		FROM allocations a
		JOIN incomes i ON i.id = a.income_id
		LEFT JOIN categories c ON c.id = a.category_id
		WHERE a.kind = 'expense' AND `+where+`
		GROUP BY a.category_id
		ORDER BY SUM(a.amount) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CategorySlice{}
	for rows.Next() {
		var c models.CategorySlice
		var id sql.NullInt64
		if err := rows.Scan(&id, &c.Name, &c.Icon, &c.Color, &c.Amount); err != nil {
			return nil, err
		}
		c.CategoryID = nullInt(id)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) comparison(ctx context.Context, where string, args ...any) ([]models.IncomeComparison, error) {
	rows, err := s.DB.QueryContext(ctx, incomeSelect+" WHERE "+where+" GROUP BY i.id ORDER BY i.date DESC, i.id DESC LIMIT ?",
		append(args, comparisonLimit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rev []models.IncomeComparison
	for rows.Next() {
		in, err := scanIncome(rows)
		if err != nil {
			return nil, err
		}
		rate := 0.0
		if in.Amount > 0 {
			rate = math.Round(float64(in.Saved)/float64(in.Amount)*1000) / 10
		}
		rev = append(rev, models.IncomeComparison{
			IncomeID: in.ID, Title: in.Title, Date: in.Date, Amount: in.Amount,
			Spent: in.Spent, Planned: in.Planned, Saved: in.Saved, Reserved: in.Reserved, Remaining: in.Remaining, SavingsRate: rate,
		})
	}
	out := make([]models.IncomeComparison, 0, len(rev))
	for i := len(rev) - 1; i >= 0; i-- {
		out = append(out, rev[i])
	}
	return out, rows.Err()
}

func (s *Store) savingsGrowth(ctx context.Context, from, to string) ([]models.GrowthPoint, error) {
	var balance int64
	q := `SELECT date, SUM(CASE WHEN kind = 'deposit' THEN amount ELSE -amount END) FROM savings_transactions WHERE ` + longGoalTx
	var args []any
	if from != "" {
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN kind = 'deposit' THEN amount ELSE -amount END), 0)
			FROM savings_transactions WHERE date < ? AND `+longGoalTx, from).Scan(&balance); err != nil {
			return nil, err
		}
		q += " AND date BETWEEN ? AND ?"
		args = append(args, from, to)
	}
	q += " GROUP BY date ORDER BY date"
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.GrowthPoint{}
	if from != "" {
		out = append(out, models.GrowthPoint{Date: from, Balance: balance})
	}
	for rows.Next() {
		var p models.GrowthPoint
		var delta int64
		if err := rows.Scan(&p.Date, &delta); err != nil {
			return nil, err
		}
		balance += delta
		p.Balance = balance
		if len(out) > 0 && out[len(out)-1].Date == p.Date {
			out[len(out)-1] = p
		} else {
			out = append(out, p)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if from != "" {
		end := to
		if today := time.Now().Format("2006-01-02"); today < end {
			end = today
		}
		if end >= from && out[len(out)-1].Date < end {
			out = append(out, models.GrowthPoint{Date: end, Balance: balance})
		}
	}
	return out, nil
}

func (s *Store) Summary(ctx context.Context, now time.Time) (models.Summary, error) {
	var out models.Summary
	totals := func(where string, args ...any) (models.Totals, error) {
		var t models.Totals
		err := s.DB.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(i.amount), 0),
			       COALESCE(SUM(i.topup), 0),
			       COALESCE(SUM(x.spent), 0),
			       COALESCE(SUM(x.planned), 0),
			       COALESCE(SUM(x.saved), 0),
			       COALESCE(SUM(x.reserved), 0)
			FROM incomes i
			LEFT JOIN (SELECT a.income_id,
			                  SUM(CASE WHEN a.kind = 'expense' AND a.paid = 1 THEN a.amount ELSE 0 END) AS spent,
			                  SUM(CASE WHEN a.kind = 'expense' AND a.paid = 0 THEN a.amount ELSE 0 END) AS planned,
			                  SUM(CASE WHEN a.kind = 'savings' AND COALESCE(g.kind, 'long') = 'long' THEN a.amount ELSE 0 END) AS saved,
			                  SUM(CASE WHEN a.kind = 'savings' AND g.kind = 'short' THEN a.amount ELSE 0 END) AS reserved
			           FROM allocations a LEFT JOIN savings_goals g ON g.id = a.savings_goal_id
			           GROUP BY a.income_id) x ON x.income_id = i.id
			WHERE `+where, args...).Scan(&t.Received, &t.TopUp, &t.Spent, &t.Planned, &t.Saved, &t.Reserved)
		t.Remaining = t.Received + t.TopUp - t.Spent - t.Planned - t.Saved - t.Reserved
		return t, err
	}
	var err error
	if out.AllTime, err = totals("1 = 1"); err != nil {
		return out, err
	}
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthEnd := monthStart.AddDate(0, 1, -1)
	if out.ThisMonth, err = totals("i.date BETWEEN ? AND ?", monthStart.Format("2006-01-02"), monthEnd.Format("2006-01-02")); err != nil {
		return out, err
	}
	if err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM incomes`).Scan(&out.IncomeCount); err != nil {
		return out, err
	}
	var deposited int64
	if err = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN g.kind = 'long' THEN (CASE WHEN t.kind = 'deposit' THEN t.amount ELSE -t.amount END) END), 0),
		       COALESCE(SUM(CASE WHEN g.kind <> 'long' THEN 0 WHEN t.kind = 'deposit' THEN t.amount WHEN t.is_transfer = 1 THEN -t.amount END), 0),
		       COALESCE(SUM(CASE WHEN g.kind = 'short' THEN (CASE WHEN t.kind = 'deposit' THEN t.amount ELSE -t.amount END) END), 0)
		FROM savings_transactions t JOIN savings_goals g ON g.id = t.goal_id`).Scan(&out.SavingsBalance, &deposited, &out.ReserveBalance); err != nil {
		return out, err
	}
	if err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(target), 0) FROM savings_goals WHERE kind = 'long' AND archived = 0`).Scan(&out.SavingsTarget); err != nil {
		return out, err
	}
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return out, err
	}
	auto := XPUnit(settings["currency"])
	unit := auto
	if n, err := strconv.ParseInt(settings["xp_unit"], 10, 64); err == nil && n > 0 {
		unit = n
	}
	out.Profile = ProfileFromDeposits(deposited, unit)
	out.Profile.XPUnit = unit
	out.Profile.XPUnitAuto = auto
	return out, nil
}

var xpUnits = map[string]int64{
	"RUB": 100, "KZT": 500, "UAH": 40, "BYN": 3, "UZS": 12000, "KGS": 90, "TJS": 11, "AMD": 400, "AZN": 2, "GEL": 3, "MDL": 18,
	"JPY": 150, "KRW": 1300, "CNY": 7, "HKD": 8, "TWD": 30, "INR": 80, "IDR": 15000, "VND": 25000, "THB": 35, "PHP": 55, "MYR": 4,
	"TRY": 30, "AED": 4, "SAR": 4, "ILS": 4, "EGP": 50, "ZAR": 18, "NGN": 1500,
	"SEK": 10, "NOK": 10, "DKK": 7, "CZK": 20, "PLN": 4, "HUF": 350, "RON": 5, "BGN": 2, "RSD": 100, "ISK": 140,
	"MXN": 17, "BRL": 5, "ARS": 900, "CLP": 900, "COP": 4000, "PEN": 4, "NZD": 2, "AUD": 2,
}

func XPUnit(currency string) int64 {
	if u, ok := xpUnits[currency]; ok {
		return u
	}
	return 1
}

func ProfileFromDeposits(depositedCents, unit int64) models.Profile {
	if unit < 1 {
		unit = 1
	}
	xp := depositedCents / 100 / unit
	level := int64(math.Floor(math.Sqrt(float64(xp)/100))) + 1
	for 100*level*level <= xp {
		level++
	}
	for level > 1 && 100*(level-1)*(level-1) > xp {
		level--
	}
	return models.Profile{
		Level:        level,
		XP:           xp,
		LevelXPStart: 100 * (level - 1) * (level - 1),
		LevelXPNext:  100 * level * level,
	}
}
