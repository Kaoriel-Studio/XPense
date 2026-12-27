package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"xpense/internal/models"
)

func TestGoalMoneyMovesToEnvelopeAndBack(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Копилка Альфа", InitialBalance: 8068532})
	if err != nil {
		t.Fatal(err)
	}
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 50300, Date: "2026-12-14"})
	items, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: "expense", Title: "Продукты", Amount: 50300}})
	if err != nil {
		t.Fatal(err)
	}
	env := items[0].ID
	check := func(envelope, balance, topUp, saved, remaining int64) {
		t.Helper()
		a, _ := s.GetAllocation(ctx, env)
		g, _ := s.GetGoal(ctx, goal.ID)
		i, _ := s.GetIncome(ctx, inc.ID)
		if a.Amount != envelope || g.Balance != balance || i.TopUp != topUp || i.Saved != saved || i.Remaining != remaining || i.Amount != 50300 {
			t.Fatalf("envelope %d goal %d income %+v", a.Amount, g.Balance, i)
		}
		an, err := s.Analytics(ctx, 0, "2026-12-01", "2026-12-31")
		if err != nil || an.Breakdown.Received != 50300 || an.Breakdown.TopUp != topUp || an.Breakdown.Remaining != remaining {
			t.Fatalf("analytics %+v (%v)", an.Breakdown, err)
		}
		sum, err := s.Summary(ctx, time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC))
		if err != nil || sum.ThisMonth != an.Breakdown {
			t.Fatalf("summary %+v (%v)", sum.ThisMonth, err)
		}
	}
	move := func(in models.GoalToIncomeInput) error {
		in.Date = "2026-12-27"
		_, err := s.GoalToIncome(ctx, goal.ID, in)
		return err
	}

	raise := models.AllocationInput{Kind: "expense", Title: "Продукты", Amount: 191632}
	if _, err := s.UpdateAllocation(ctx, env, raise); !isConflict(err) || !strings.Contains(err.Error(), "свободный остаток дохода — "+money(0)) {
		t.Fatalf("misleading error: %v", err)
	}

	if err := move(models.GoalToIncomeInput{EnvelopeID: env, Amount: 141332}); err != nil {
		t.Fatal(err)
	}
	check(191632, 7927200, 141332, 0, 0)
	if err := move(models.GoalToIncomeInput{EnvelopeID: env, Amount: 7927201}); !isConflict(err) {
		t.Fatalf("overdrawn goal: %v", err)
	}
	if _, err := s.UpdateIncome(ctx, inc.ID, models.IncomeInput{Title: "ЗП", Amount: 50299, Date: "2026-12-14"}); !isConflict(err) {
		t.Fatalf("income shrunk below its items: %v", err)
	}

	txs, _ := s.ListTransactions(ctx, goal.ID, 1)
	if txs[0].IncomeID == nil || *txs[0].IncomeID != inc.ID {
		t.Fatalf("transaction not linked: %+v", txs[0])
	}
	if err := s.DeleteTransaction(ctx, txs[0].ID); !isConflict(err) {
		t.Fatalf("spent top-up deleted: %v", err)
	}
	if _, err := s.UpdateTransaction(ctx, txs[0].ID, models.SavingsTransactionInput{Kind: "withdrawal", Amount: 1, Date: "2026-12-27"}); !isConflict(err) {
		t.Fatalf("top-up edited: %v", err)
	}

	if err := s.ExpenseToGoal(ctx, env, goal.ID, 41332); err != nil {
		t.Fatal(err)
	}
	check(150300, 7968532, 100000, 0, 0)
	if err := s.ExpenseToGoal(ctx, env, goal.ID, 110000); err != nil {
		t.Fatal(err)
	}
	check(40300, 8078532, 0, 10000, 0)
	if err := s.ExpenseToGoal(ctx, env, goal.ID, 300); err != nil {
		t.Fatal(err)
	}
	check(40000, 8078832, 0, 10300, 0)

	if err := move(models.GoalToIncomeInput{IncomeID: inc.ID, Amount: 5000}); err != nil {
		t.Fatal(err)
	}
	check(40000, 8073832, 5000, 10300, 5000)
	txs, _ = s.ListTransactions(ctx, goal.ID, 1)
	if err := s.DeleteTransaction(ctx, txs[0].ID); err != nil {
		t.Fatal(err)
	}
	check(40000, 8078832, 0, 10300, 0)

	if err := move(models.GoalToIncomeInput{IncomeID: inc.ID, NewEnvelope: "Кафе", Amount: 7000}); err != nil {
		t.Fatal(err)
	}
	check(40000, 8071832, 7000, 10300, 0)
	if err := s.DeleteIncome(ctx, inc.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.GetGoal(ctx, goal.ID); g.Balance != 8068532 {
		t.Fatalf("goal after income deleted = %d", g.Balance)
	}
}

func TestRefundOfPaidExpenseToGoal(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Озон", InitialBalance: 100000})
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	paid := true
	items, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: "expense", Title: "Покупка", Amount: 100000, Paid: &paid}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GoalToIncome(ctx, goal.ID, models.GoalToIncomeInput{EnvelopeID: items[0].ID, Amount: 1, Date: "2026-12-27"}); !isConflict(err) {
		t.Fatalf("paid expense topped up: %v", err)
	}
	if err := s.ExpenseToGoal(ctx, items[0].ID, goal.ID, 32699); err != nil {
		t.Fatal(err)
	}
	after, _ := s.GetIncome(ctx, inc.ID)
	g, _ := s.GetGoal(ctx, goal.ID)
	if after.Spent != 67301 || after.Saved != 32699 || after.Remaining != 0 || g.Balance != 132699 {
		t.Fatalf("income %+v goal %d", after, g.Balance)
	}
	if err := s.DeleteGoal(ctx, goal.ID); err != nil {
		t.Fatal(err)
	}
}

func TestToppedUpIncomeSurvivesGoalDeletion(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Копилка", InitialBalance: 1000})
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100, Date: "2026-12-14"})
	if _, err := s.GoalToIncome(ctx, goal.ID, models.GoalToIncomeInput{IncomeID: inc.ID, NewEnvelope: "Еда", Amount: 1000, Date: "2026-12-27"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGoal(ctx, goal.ID); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.GetIncome(ctx, inc.ID); after.Remaining != 100 || after.Planned != 1000 {
		t.Fatalf("income %+v", after)
	}
}
