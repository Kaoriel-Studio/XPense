package db

import (
	"context"
	"errors"
	"testing"

	"xpense/internal/models"
)

func TestSpendFromEnvelope(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	inc, err := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: "expense", Title: "Продукты", Amount: 60000, CategoryID: ptr(1), GroupName: "Сбер"}})
	if err != nil {
		t.Fatal(err)
	}
	paid := true
	spend := func(amount int64) (models.Allocation, error) {
		return s.SpendFromEnvelope(ctx, items[0].ID, models.AllocationInput{Kind: "expense", Title: "Хлеб", Amount: amount, Paid: &paid})
	}
	got, err := spend(59600)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Paid || got.GroupName != "Сбер" || got.CategoryID == nil || *got.CategoryID != 1 {
		t.Errorf("expense = %+v", got)
	}
	if env, _ := s.GetAllocation(ctx, items[0].ID); env.Amount != 400 {
		t.Errorf("envelope = %d, want the full amount taken despite free money", env.Amount)
	}
	if _, err := spend(401); !isConflict(err) {
		t.Errorf("overspent envelope: %v", err)
	}
	if after, _ := s.GetIncome(ctx, inc.ID); after.Remaining != 40000 || after.Spent != 59600 || after.Planned != 400 {
		t.Errorf("income = %+v", after)
	}
	if _, err := spend(400); err != nil {
		t.Fatal(err)
	}
	if _, err := spend(1); !errors.Is(err, models.ErrNotFound) {
		t.Errorf("empty envelope survived: %v", err)
	}
}

func TestEachItemTakesFromItsOwnSource(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 1000, Date: "2026-12-14"})
	env, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "A", Amount: 400}, {Kind: "expense", Title: "B", Amount: 500},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "x", Amount: 150, TakeFromID: &env[0].ID},
		{Kind: "expense", Title: "y", Amount: 200, TakeFromID: &env[1].ID},
	}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetAllocation(ctx, env[0].ID)
	b, _ := s.GetAllocation(ctx, env[1].ID)
	if a.Amount != 350 || b.Amount != 300 {
		t.Fatalf("A=%d B=%d", a.Amount, b.Amount)
	}
}

func TestSearchIgnoresCyrillicCase(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 1000, Date: "2026-12-14"})
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "Тёплые вещи", Amount: 100}, {Kind: "expense", Title: "Связь", Amount: 100}, {Kind: "expense", Title: "связь 2", Amount: 100},
	}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]int{"теплые": 1, "СВЯЗЬ": 2, "зп": 3, "нет": 0} {
		if got, err := s.ListAllocations(ctx, AllocationFilter{Search: q}); err != nil || len(got) != want {
			t.Errorf("%q: %d results, want %d (%v)", q, len(got), want, err)
		}
	}
	if got, _ := s.ListAllocations(ctx, AllocationFilter{Search: "связь", Limit: 1}); len(got) != 1 {
		t.Errorf("limit ignored: %d", len(got))
	}
}

func TestMoveMoney(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Отпуск", Icon: "archive", Color: "#818cf8"})
	if err != nil {
		t.Fatal(err)
	}
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 1000, Date: "2026-12-14"})
	other, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "Аванс", Amount: 1000, Date: "2026-12-01"})
	items, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "A", Amount: 600}, {Kind: "savings", Amount: 400, SavingsGoalID: &goal.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateAllocations(ctx, other.ID, []models.AllocationInput{{Kind: "expense", Title: "B", Amount: 100}})
	if err != nil {
		t.Fatal(err)
	}
	a, saving := items[0].ID, items[1].ID
	check := func(wantA, wantGoal int64) {
		t.Helper()
		env, _ := s.GetAllocation(ctx, a)
		g, _ := s.GetGoal(ctx, goal.ID)
		now, _ := s.GetIncome(ctx, inc.ID)
		if env.Amount != wantA || g.Balance != wantGoal || now.Remaining != 0 {
			t.Fatalf("A=%d goal=%d remaining=%d, want %d, %d, 0", env.Amount, g.Balance, now.Remaining, wantA, wantGoal)
		}
	}
	if _, err := s.MoveMoney(ctx, MoneyMove{FromID: a, ToID: saving, Amount: 100}); err != nil {
		t.Fatal(err)
	}
	check(500, 500)
	if _, err := s.MoveMoney(ctx, MoneyMove{FromID: a, ToID: foreign[0].ID, Amount: 100}); !isConflict(err) {
		t.Errorf("moved between incomes: %v", err)
	}
	if _, err := s.MoveMoney(ctx, MoneyMove{FromID: a, ToID: saving, Amount: 501}); !isConflict(err) {
		t.Errorf("moved more than there is: %v", err)
	}
	if _, err := s.CreateTransaction(ctx, goal.ID, models.SavingsTransactionInput{Kind: "withdrawal", Amount: 300, Date: "2026-12-15"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveMoney(ctx, MoneyMove{FromID: saving, ToID: a}); !isConflict(err) {
		t.Errorf("moved money already withdrawn: %v", err)
	}
	check(500, 200)
}
