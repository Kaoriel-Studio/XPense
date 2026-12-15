package db

import (
	"context"
	"testing"
	"time"

	"xpense/internal/models"
)

func TestTransferBetweenGoals(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	gift, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подарки", Kind: models.GoalShort, InitialBalance: 100000})
	if err != nil {
		t.Fatal(err)
	}
	pillow, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подушка"})
	car, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Машина"})
	if _, err := s.CreateTransaction(ctx, gift.ID, models.SavingsTransactionInput{Kind: models.TxWithdrawal, Amount: 80000, Date: "2026-12-15"}); err != nil {
		t.Fatal(err)
	}
	move := func(from, to, amount int64) error {
		return s.Transfer(ctx, from, models.SavingsTransferInput{ToGoalID: to, Amount: amount, Date: "2026-12-15"})
	}
	if move(gift.ID, pillow.ID, 20001) == nil || move(gift.ID, gift.ID, 1) == nil {
		t.Fatal("bad transfer accepted")
	}
	if err := move(gift.ID, pillow.ID, 20000); err != nil {
		t.Fatal(err)
	}
	check := func(id, deposited, withdrawn int64) {
		t.Helper()
		g, err := s.GetGoal(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if g.Deposited != deposited || g.Withdrawn != withdrawn || g.Balance != deposited-withdrawn {
			t.Fatalf("%s: %+v", g.Name, g)
		}
	}
	check(gift.ID, 80000, 80000)
	check(pillow.ID, 20000, 0)

	xp := func() int64 {
		t.Helper()
		sum, err := s.Summary(ctx, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return sum.Profile.XP
	}
	before := xp()
	for range 3 {
		if err := move(pillow.ID, car.ID, 20000); err != nil {
			t.Fatal(err)
		}
		if err := move(car.ID, pillow.ID, 20000); err != nil {
			t.Fatal(err)
		}
		if err := move(pillow.ID, gift.ID, 20000); err != nil {
			t.Fatal(err)
		}
		if err := move(gift.ID, pillow.ID, 20000); err != nil {
			t.Fatal(err)
		}
	}
	if after := xp(); after != before || before == 0 {
		t.Fatalf("transfers changed XP: %d → %d", before, after)
	}

	txs, err := s.ListTransactions(ctx, car.ID, 0)
	if err != nil || len(txs) == 0 || !txs[0].Transfer {
		t.Fatalf("transactions: %v %+v", err, txs)
	}
	id := txs[0].ID
	if _, err := s.UpdateTransaction(ctx, id, models.SavingsTransactionInput{Kind: models.TxDeposit, Amount: 1, Date: "2026-12-15"}); err == nil {
		t.Fatal("transfer edited")
	}
	all, _ := s.ListTransactions(ctx, 0, 0)
	if err := s.DeleteTransaction(ctx, id); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.ListTransactions(ctx, 0, 0); len(left) != len(all)-2 {
		t.Fatalf("delete removed %d rows", len(all)-len(left))
	}
}
