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
	check(40000, 8073832, 0, 5300, 5000)
	txs, _ = s.ListTransactions(ctx, goal.ID, 1)
	if err := s.DeleteTransaction(ctx, txs[0].ID); err != nil {
		t.Fatal(err)
	}
	check(40000, 8078832, 0, 10300, 0)

	if err := move(models.GoalToIncomeInput{IncomeID: inc.ID, NewEnvelope: "Кафе", Amount: 7000}); err != nil {
		t.Fatal(err)
	}
	check(40000, 8071832, 0, 3300, 0)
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

func TestPurchasesFromGoalsReachAnalytics(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	alfa, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Копилка Альфа", InitialBalance: 8068532})
	gift, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подарок", Kind: models.GoalShort})
	other, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Прочие резервы", Kind: models.GoalShort})
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 17181132, Date: "2026-12-14"})
	paid := true
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "Прочее", Amount: 14884599, Paid: &paid},
		{Kind: "expense", Title: "Продукты", Amount: 191632},
		{Kind: "savings", Amount: 731501, SavingsGoalID: &gift.ID},
		{Kind: "savings", Amount: 1373400, SavingsGoalID: &other.ID},
	}); err != nil {
		t.Fatal(err)
	}
	withdraw := func(goalID, amount int64) int64 {
		t.Helper()
		tx, err := s.CreateTransaction(ctx, goalID, models.SavingsTransactionInput{Kind: "withdrawal", Amount: amount, Date: "2026-12-25"})
		if err != nil {
			t.Fatal(err)
		}
		return tx.ID
	}
	link := func(id int64, title string) int64 {
		t.Helper()
		out, err := s.LinkWithdrawal(ctx, id, models.LinkWithdrawalInput{IncomeID: inc.ID, Title: title, CategoryID: ptr(1)})
		if err != nil {
			t.Fatal(err)
		}
		return out.EnvelopeID
	}
	mac := withdraw(alfa.ID, 2627200)
	skates := withdraw(gift.ID, 374800)
	refund, err := s.CreateTransaction(ctx, gift.ID, models.SavingsTransactionInput{Kind: "deposit", Amount: 32699, Date: "2026-12-25"})
	if err != nil {
		t.Fatal(err)
	}
	tripods := withdraw(gift.ID, 389400)
	groceries := withdraw(alfa.ID, 141332)

	link(mac, "MacBook")
	if _, err := s.LinkWithdrawal(ctx, mac, models.LinkWithdrawalInput{IncomeID: inc.ID}); !isConflict(err) {
		t.Fatalf("linked twice: %v", err)
	}
	if _, err := s.LinkWithdrawal(ctx, refund.ID, models.LinkWithdrawalInput{IncomeID: inc.ID}); !isConflict(err) {
		t.Fatalf("deposit linked: %v", err)
	}
	link(skates, "Коньки")
	expense := link(tripods, "Штативы")
	if err := s.ExpenseToGoal(ctx, expense, gift.ID, 32699); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTransaction(ctx, refund.ID); err != nil {
		t.Fatal(err)
	}
	link(groceries, "")
	if _, err := s.UpdateIncome(ctx, inc.ID, models.IncomeInput{Title: "ЗП", Amount: 17039800, Date: "2026-12-14"}); err != nil {
		t.Fatal(err)
	}

	want := models.Totals{Received: 17039800, TopUp: 2768532, Spent: 18243300, Planned: 191632, Reserved: 1373400}
	an, err := s.Analytics(ctx, 0, "2026-12-01", "2026-12-31")
	if err != nil || an.Breakdown != want {
		t.Fatalf("range %+v (%v), want %+v", an.Breakdown, err, want)
	}
	if one, err := s.Analytics(ctx, inc.ID, "", ""); err != nil || one.Breakdown != want {
		t.Fatalf("income %+v (%v), want %+v", one.Breakdown, err, want)
	}
	for _, c := range an.ByCategory {
		if c.CategoryID != nil && c.Amount != 2627200+731501 {
			t.Fatalf("category = %+v", c)
		}
	}
	a, _ := s.GetGoal(ctx, alfa.ID)
	g, _ := s.GetGoal(ctx, gift.ID)
	if a.Balance != 5300000 || g.Balance != 0 {
		t.Fatalf("balances %d, %d", a.Balance, g.Balance)
	}
}

func TestSpendFromGoal(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Копилка", InitialBalance: 1000})
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100, Date: "2026-12-14"})
	in := models.GoalToIncomeInput{IncomeID: inc.ID, NewEnvelope: "MacBook", Paid: true, CategoryID: ptr(999), Amount: 700, Date: "2026-12-27"}
	if _, err := s.GoalToIncome(ctx, goal.ID, in); err == nil {
		t.Fatal("unknown category accepted")
	}
	in.CategoryID = ptr(1)
	out, err := s.GoalToIncome(ctx, goal.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetAllocation(ctx, out.EnvelopeID)
	after, _ := s.GetIncome(ctx, inc.ID)
	g, _ := s.GetGoal(ctx, goal.ID)
	if !a.Paid || a.Note != "Из цели «Копилка»" || after.Spent != 700 || after.Amount != 100 || after.Remaining != 100 || g.Balance != 300 {
		t.Fatalf("expense %+v income %+v goal %d", a, after, g.Balance)
	}
}
