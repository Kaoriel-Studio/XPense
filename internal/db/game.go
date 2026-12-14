package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"xpense/internal/game"
	"xpense/internal/models"
)

type GoalProgress struct {
	game.Goal
	Progress int64  `json:"progress"`
	Done     bool   `json:"done"`
	DoneAt   string `json:"done_at,omitempty"`
}

type OwnedItem struct {
	ItemID string `json:"item_id"`
	Count  int64  `json:"count"`
}

type Reward struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
	Kind   string `json:"kind"`
	Icon   string `json:"icon"`
}

type LedgerEntry struct {
	Amount    int64  `json:"amount"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
}

type GameState struct {
	Gems         int64             `json:"gems"`
	ChestPrice   int64             `json:"chest_price"`
	ChestsOpened int64             `json:"chests_opened"`
	Period       string            `json:"period"`
	Achievements []GoalProgress    `json:"achievements"`
	Quests       []GoalProgress    `json:"quests"`
	Catalog      []game.Item       `json:"catalog"`
	Inventory    []OwnedItem       `json:"inventory"`
	Equipped     map[string]string `json:"equipped"`
	Refunds      map[string]int64  `json:"duplicate_refunds"`
	DropChances  map[string]int64  `json:"drop_chances"`
	History      []LedgerEntry     `json:"history"`
	NewRewards   []Reward          `json:"new_rewards"`
}

type ChestResult struct {
	Item      game.Item `json:"item"`
	Duplicate bool      `json:"duplicate"`
	Refund    int64     `json:"refund"`
	Gems      int64     `json:"gems"`
}

func (s *Store) gems(ctx context.Context, q querier) (int64, error) {
	var g int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount), 0) FROM game_ledger`).Scan(&g)
	return g, err
}

func grant(ctx context.Context, q querier, key, reason string, amount int64) (bool, error) {
	res, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO game_ledger (amount, reason, ref_key) VALUES (?, ?, ?)`, amount, reason, key)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) achievementProgress(ctx context.Context, incs []models.Income, goals []models.SavingsGoal, level int64) (map[string]int64, error) {
	p := map[string]int64{}
	p["first_income"] = int64(len(incs))
	p["incomes_12"] = int64(len(incs))
	streak, streakDone := int64(0), false
	for _, in := range incs {
		if in.Amount > 0 && in.Remaining == 0 {
			p["full_distribution"]++
		}
		expenses, paid := 0, 0
		for _, a := range in.Allocations {
			if a.Kind == models.KindExpense {
				expenses++
				if a.Paid {
					paid++
				}
			}
		}
		if expenses > 0 && paid == expenses {
			p["envelopes_closed"]++
		}
		if in.Amount > 0 && in.Saved*100 >= 20*in.Amount {
			p["rate_20"]++
		}
		if in.Amount > 0 && in.Saved*100 >= 30*in.Amount {
			p["rate_30"]++
		}
		if !streakDone {
			if in.Saved > 0 {
				streak++
			} else {
				streakDone = true
			}
		}
	}
	p["streak_3"], p["streak_6"] = streak, streak
	for _, g := range goals {
		if g.Kind == models.GoalLong && g.Deposited > 0 {
			p["first_saving"] = 1
		}
		if g.Kind == models.GoalLong && g.Target > 0 && g.Balance >= g.Target {
			p["goal_reached"]++
		}
		if g.Kind == models.GoalShort && g.Withdrawn > 0 && (g.Balance == 0 || g.Archived) {
			p["reserve_done"]++
		}
	}
	p["level_5"], p["level_10"], p["level_20"] = level, level, level
	var templates, categories, chats, chests, items int64
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM allocation_templates),
		(SELECT COUNT(DISTINCT category_id) FROM allocations WHERE kind = 'expense' AND category_id IS NOT NULL),
		(SELECT COUNT(*) FROM ai_messages WHERE role = 'user'),
		(SELECT COUNT(*) FROM game_ledger WHERE reason = 'chest'),
		(SELECT COUNT(*) FROM game_inventory)`).Scan(&templates, &categories, &chats, &chests, &items)
	p["first_template"], p["categories_8"], p["ai_chat"], p["chests_10"], p["collector_10"] = templates, categories, chats, chests, items
	return p, err
}

func questProgress(incs []models.Income, from, to string) map[string][2]int64 {
	var n, distributed, items, expenses, paid, received, saved, reserved int64
	for _, in := range incs {
		if in.Date < from || in.Date > to {
			continue
		}
		n++
		if in.Remaining == 0 {
			distributed++
		}
		received += in.Amount
		saved += in.Saved
		reserved += in.Reserved
		items += int64(len(in.Allocations))
		for _, a := range in.Allocations {
			if a.Kind == models.KindExpense {
				expenses++
				if a.Paid {
					paid++
				}
			}
		}
	}
	pct := int64(0)
	if received > 0 {
		pct = saved * 100 / received
	}
	res := int64(0)
	if reserved > 0 {
		res = 1
	}
	return map[string][2]int64{
		"q_distribute": {distributed, max(n, 1)},
		"q_items":      {items, 5},
		"q_envelopes":  {paid, max(expenses, 1)},
		"q_save15":     {pct, 15},
		"q_reserve":    {res, 1},
	}
}

func (s *Store) Game(ctx context.Context, now time.Time) (GameState, error) {
	st := GameState{ChestPrice: game.ChestPrice, Catalog: game.Catalog, Refunds: map[string]int64{}, DropChances: game.DropChances(), NewRewards: []Reward{}, Equipped: map[string]string{}}
	for r, v := range game.DuplicateRefund {
		st.Refunds[string(r)] = v
	}
	incs, err := s.ListIncomes(ctx, IncomeFilter{})
	if err != nil {
		return st, err
	}
	goals, err := s.ListGoals(ctx)
	if err != nil {
		return st, err
	}
	sum, err := s.Summary(ctx, now)
	if err != nil {
		return st, err
	}

	if ok, err := grant(ctx, s.DB, "welcome", "Подарок новичку", game.WelcomeGems); err != nil {
		return st, err
	} else if ok {
		st.NewRewards = append(st.NewRewards, Reward{Name: "Подарок новичку", Amount: game.WelcomeGems, Kind: "welcome", Icon: "gift"})
	}

	done := map[string]string{}
	err = eachRow(ctx, s.DB, `SELECT ref_key, created_at FROM game_ledger WHERE ref_key IS NOT NULL`, func(rows *sql.Rows) error {
		var k, at string
		if err := rows.Scan(&k, &at); err != nil {
			return err
		}
		done[k] = at
		return nil
	})
	if err != nil {
		return st, err
	}

	prog, err := s.achievementProgress(ctx, incs, goals, sum.Profile.Level)
	if err != nil {
		return st, err
	}
	for _, a := range game.Achievements {
		gp := GoalProgress{Goal: a, Progress: min(prog[a.ID], a.Target)}
		key := "ach:" + a.ID
		if at, ok := done[key]; ok {
			gp.Done, gp.DoneAt, gp.Progress = true, at, a.Target
		} else if prog[a.ID] >= a.Target {
			if ok, err := grant(ctx, s.DB, key, "Достижение: "+a.Name, a.Reward); err != nil {
				return st, err
			} else if ok {
				st.NewRewards = append(st.NewRewards, Reward{Name: a.Name, Amount: a.Reward, Kind: "achievement", Icon: a.Icon})
			}
			gp.Done, gp.DoneAt = true, now.UTC().Format(time.RFC3339)
		}
		st.Achievements = append(st.Achievements, gp)
	}

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	st.Period = monthStart.Format("2006-01")
	qp := questProgress(incs, monthStart.Format("2006-01-02"), monthStart.AddDate(0, 1, -1).Format("2006-01-02"))
	for _, q := range game.Quests {
		v := qp[q.ID]
		q.Target = v[1]
		gp := GoalProgress{Goal: q, Progress: min(v[0], v[1])}
		key := "quest:" + q.ID + ":" + st.Period
		if at, ok := done[key]; ok {
			gp.Done, gp.DoneAt, gp.Progress = true, at, q.Target
		} else if v[0] >= v[1] && v[0] > 0 {
			if ok, err := grant(ctx, s.DB, key, "Задание: "+q.Name, q.Reward); err != nil {
				return st, err
			} else if ok {
				st.NewRewards = append(st.NewRewards, Reward{Name: q.Name, Amount: q.Reward, Kind: "quest", Icon: q.Icon})
			}
			gp.Done, gp.DoneAt = true, now.UTC().Format(time.RFC3339)
		}
		st.Quests = append(st.Quests, gp)
	}

	if st.Gems, err = s.gems(ctx, s.DB); err != nil {
		return st, err
	}
	st.ChestsOpened = prog["chests_10"]

	st.Inventory = []OwnedItem{}
	err = eachRow(ctx, s.DB, `SELECT item_id, count FROM game_inventory ORDER BY acquired_at`, func(rows *sql.Rows) error {
		var o OwnedItem
		if err := rows.Scan(&o.ItemID, &o.Count); err != nil {
			return err
		}
		st.Inventory = append(st.Inventory, o)
		return nil
	})
	if err != nil {
		return st, err
	}

	for _, slot := range []string{game.SlotSkin, game.SlotTheme, game.SlotTitle} {
		st.Equipped[slot] = game.DefaultFor(slot)
	}
	err = eachRow(ctx, s.DB, `SELECT slot, item_id FROM game_equipped`, func(rows *sql.Rows) error {
		var slot, id string
		if err := rows.Scan(&slot, &id); err != nil {
			return err
		}
		if it, ok := game.ItemByID(id); ok && it.Slot == slot {
			st.Equipped[slot] = id
		}
		return nil
	})
	if err != nil {
		return st, err
	}

	st.History = []LedgerEntry{}
	err = eachRow(ctx, s.DB, `SELECT amount, reason, created_at FROM game_ledger ORDER BY id DESC LIMIT 15`, func(rows *sql.Rows) error {
		var e LedgerEntry
		if err := rows.Scan(&e.Amount, &e.Reason, &e.CreatedAt); err != nil {
			return err
		}
		if e.Reason == "chest" {
			e.Reason = "Открыт сундук"
		}
		st.History = append(st.History, e)
		return nil
	})
	return st, err
}

func (s *Store) OpenChest(ctx context.Context) (ChestResult, error) {
	var out ChestResult
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		g, err := s.gems(ctx, tx)
		if err != nil {
			return err
		}
		if g < game.ChestPrice {
			return models.Conflict("нужно %d самоцветов, а у вас %d — выполняйте задания и достижения", game.ChestPrice, g)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO game_ledger (amount, reason) VALUES (?, 'chest')`, -game.ChestPrice); err != nil {
			return err
		}
		out.Item = game.Roll()
		var have int64
		err = tx.QueryRowContext(ctx, `SELECT count FROM game_inventory WHERE item_id = ?`, out.Item.ID).Scan(&have)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, `INSERT INTO game_inventory (item_id) VALUES (?)`, out.Item.ID)
			if err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			out.Duplicate = true
			out.Refund = game.DuplicateRefund[out.Item.Rarity]
			if _, err := tx.ExecContext(ctx, `UPDATE game_inventory SET count = count + 1 WHERE item_id = ?`, out.Item.ID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO game_ledger (amount, reason) VALUES (?, ?)`, out.Refund, "Повтор: "+out.Item.Name); err != nil {
				return err
			}
		}
		out.Gems, err = s.gems(ctx, tx)
		return err
	})
	return out, err
}

func (s *Store) Equip(ctx context.Context, itemID string) error {
	it, ok := game.ItemByID(itemID)
	if !ok {
		return models.Invalid("неизвестный предмет")
	}
	if !it.Default {
		var owned int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM game_inventory WHERE item_id = ?`, itemID).Scan(&owned); err != nil {
			return err
		}
		if owned == 0 {
			return models.Conflict("этого предмета у вас ещё нет")
		}
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO game_equipped (slot, item_id) VALUES (?, ?)
		ON CONFLICT(slot) DO UPDATE SET item_id = excluded.item_id`, it.Slot, itemID)
	return err
}
