package db

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xpense/internal/models"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func isConflict(err error) bool {
	var c *models.ConflictError
	return errors.As(err, &c)
}

func ptr(v int64) *int64 { return &v }

func TestIncomeBalanceFlow(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)

	inc, err := s.CreateIncome(ctx, models.IncomeInput{Title: "Paycheck 12/14", Amount: 400000, Date: "2026-12-14"})
	if err != nil {
		t.Fatal(err)
	}
	goal, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Emergency Fund", Icon: "archive", Color: "#818cf8", Target: 1000000})
	if err != nil {
		t.Fatal(err)
	}

	items := []models.AllocationInput{
		{Kind: "expense", Title: "Money for Wife", Amount: 80000},
		{Kind: "expense", Title: "Mortgage", Amount: 120000, CategoryID: ptr(1)},
		{Kind: "expense", Title: "Loan Payment", Amount: 40000},
		{Kind: "expense", Title: "Groceries", Amount: 50000},
		{Kind: "savings", Amount: 70000, SavingsGoalID: &goal.ID},
	}
	created, err := s.CreateAllocations(ctx, inc.ID, items)
	if err != nil {
		t.Fatal(err)
	}
	if created[4].Title != "В накопления: Emergency Fund" {
		t.Errorf("default savings title = %q", created[4].Title)
	}

	got, _ := s.GetIncome(ctx, inc.ID)
	if got.Planned != 290000 || got.Spent != 0 || got.Saved != 70000 || got.Remaining != 40000 {
		t.Fatalf("stats = planned %d saved %d remaining %d", got.Planned, got.Saved, got.Remaining)
	}
	g, _ := s.GetGoal(ctx, goal.ID)
	if g.Balance != 70000 {
		t.Fatalf("goal balance = %d", g.Balance)
	}

	_, err = s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: "expense", Title: "Too much", Amount: 40001}})
	if !isConflict(err) {
		t.Fatalf("expected conflict, got %v", err)
	}

	_, err = s.UpdateIncome(ctx, inc.ID, models.IncomeInput{Title: "x", Amount: 300000, Date: "2026-12-14"})
	if !isConflict(err) {
		t.Fatalf("expected conflict, got %v", err)
	}

	if _, err := s.CreateTransaction(ctx, goal.ID, models.SavingsTransactionInput{Kind: "withdrawal", Amount: 50000, Date: "2026-12-15"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTransaction(ctx, goal.ID, models.SavingsTransactionInput{Kind: "withdrawal", Amount: 30000, Date: "2026-12-15"}); !isConflict(err) {
		t.Fatalf("expected over-withdrawal conflict, got %v", err)
	}
	if err := s.DeleteAllocation(ctx, created[4].ID); !isConflict(err) {
		t.Fatalf("expected conflict deleting deposit, got %v", err)
	}

	_, err = s.UpdateAllocation(ctx, created[4].ID, models.AllocationInput{Kind: "expense", Title: "Changed", Amount: 20000})
	if !isConflict(err) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if _, err := s.UpdateAllocation(ctx, created[4].ID, models.AllocationInput{Kind: "savings", Amount: 60000, SavingsGoalID: &goal.ID}); err != nil {
		t.Fatal(err)
	}
	g, _ = s.GetGoal(ctx, goal.ID)
	if g.Balance != 10000 {
		t.Fatalf("goal balance after update = %d", g.Balance)
	}
	got, _ = s.GetIncome(ctx, inc.ID)
	if got.Saved != 60000 || got.Remaining != 50000 {
		t.Fatalf("after update saved %d remaining %d", got.Saved, got.Remaining)
	}

	if _, err := s.UpdateIncome(ctx, inc.ID, models.IncomeInput{Title: "Paycheck", Amount: 400000, Date: "2026-12-10"}); err != nil {
		t.Fatal(err)
	}
	txs, _ := s.ListTransactions(ctx, goal.ID, 0)
	for _, tx := range txs {
		if tx.AllocationID != nil && tx.Date != "2026-12-10" {
			t.Fatalf("linked deposit date = %s", tx.Date)
		}
		if tx.AllocationID != nil {
			if err := s.DeleteTransaction(ctx, tx.ID); !isConflict(err) {
				t.Fatalf("expected conflict deleting linked tx, got %v", err)
			}
		}
	}

	if err := s.DeleteIncome(ctx, inc.ID); !isConflict(err) {
		t.Fatalf("expected conflict deleting income, got %v", err)
	}
	if _, err := s.CreateTransaction(ctx, goal.ID, models.SavingsTransactionInput{Kind: "deposit", Amount: 50000, Date: "2026-12-16"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteIncome(ctx, inc.ID); err != nil {
		t.Fatal(err)
	}
	g, _ = s.GetGoal(ctx, goal.ID)
	if g.Balance != 0 {
		t.Fatalf("goal balance after income delete = %d", g.Balance)
	}
}

func TestAnalyticsAndProfile(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	goal, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Vacation"})
	for i, d := range []string{"2026-11-01", "2026-11-15", "2026-12-01"} {
		inc, err := s.CreateIncome(ctx, models.IncomeInput{Title: "Pay", Amount: 100000, Date: d})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
			{Kind: "expense", Title: "Rent", Amount: 50000, CategoryID: ptr(1)},
			{Kind: "savings", Amount: int64(10000 * (i + 1)), SavingsGoalID: &goal.ID},
		}); err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.Analytics(ctx, 0, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatal(err)
	}
	if a.Breakdown.Received != 200000 || a.Breakdown.Planned != 100000 || a.Breakdown.Saved != 30000 {
		t.Fatalf("breakdown = %+v", a.Breakdown)
	}
	if len(a.Comparison) != 2 || a.Comparison[0].Date != "2026-11-01" || a.Comparison[1].SavingsRate != 20 {
		t.Fatalf("comparison = %+v", a.Comparison)
	}
	if len(a.ByCategory) != 1 || a.ByCategory[0].Amount != 100000 {
		t.Fatalf("by category = %+v", a.ByCategory)
	}
	last := a.SavingsGrowth[len(a.SavingsGrowth)-1]
	if last.Balance != 30000 {
		t.Fatalf("growth = %+v", a.SavingsGrowth)
	}

	p := ProfileFromDeposits(60000, 1)
	if p.Level != 3 || p.LevelXPStart != 400 || p.LevelXPNext != 900 {
		t.Fatalf("profile = %+v", p)
	}
	if ProfileFromDeposits(0, 1).Level != 1 || ProfileFromDeposits(10000, 1).Level != 2 || ProfileFromDeposits(5913800, 100).Level != 3 {
		t.Fatal("level boundaries wrong")
	}
}

func TestPlannedExpenses(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	paid, unpaid := true, false
	created, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "Ипотека", Amount: 40000, Paid: &paid},
		{Kind: "expense", Title: "Продукты", Amount: 30000, Paid: &unpaid, GroupName: "Еда"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetIncome(ctx, inc.ID)
	if got.Spent != 40000 || got.Planned != 30000 || got.Remaining != 30000 {
		t.Fatalf("spent %d planned %d remaining %d", got.Spent, got.Planned, got.Remaining)
	}
	if created[1].GroupName != "Еда" || created[1].Paid {
		t.Fatalf("created = %+v", created[1])
	}
	if _, err := s.SetAllocationPaid(ctx, created[1].ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetIncome(ctx, inc.ID)
	if got.Spent != 70000 || got.Planned != 0 || got.Remaining != 30000 {
		t.Fatalf("after paid: spent %d planned %d remaining %d", got.Spent, got.Planned, got.Remaining)
	}
	sum, _ := s.Summary(ctx, mustDate("2026-12-20"))
	if sum.ThisMonth.Spent != 70000 || sum.ThisMonth.Remaining != 30000 {
		t.Fatalf("summary = %+v", sum.ThisMonth)
	}
}

func mustDate(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestShortTermGoalsAndTxEdit(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	long, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подушка", Kind: models.GoalLong})
	if err != nil {
		t.Fatal(err)
	}
	short, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подарки", Kind: models.GoalShort, DueDate: "2026-12-31"})
	if err != nil {
		t.Fatal(err)
	}
	inc, err := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: models.KindSavings, Title: "a", Amount: 30000, SavingsGoalID: &long.ID},
		{Kind: models.KindSavings, Title: "b", Amount: 20000, SavingsGoalID: &short.ID},
	}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetIncome(ctx, inc.ID)
	if got.Saved != 30000 || got.Reserved != 20000 || got.Remaining != 50000 {
		t.Fatalf("saved/reserved/remaining = %d/%d/%d", got.Saved, got.Reserved, got.Remaining)
	}
	sum, err := s.Summary(ctx, mustDate("2026-12-20"))
	if err != nil {
		t.Fatal(err)
	}
	if sum.SavingsBalance != 30000 || sum.ReserveBalance != 20000 || sum.Profile.XP != 300 || sum.ThisMonth.Reserved != 20000 {
		t.Fatalf("summary %+v", sum)
	}

	tx, err := s.CreateTransaction(ctx, long.ID, models.SavingsTransactionInput{Kind: models.TxDeposit, Amount: 500, Date: "2026-12-14"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateTransaction(ctx, tx.ID, models.SavingsTransactionInput{Kind: models.TxWithdrawal, Amount: 40000, Date: "2026-12-14"}); err == nil {
		t.Fatal("withdrawal beyond balance must be refused")
	}
	if upd, err := s.UpdateTransaction(ctx, tx.ID, models.SavingsTransactionInput{Kind: models.TxDeposit, Amount: 700, Date: "2026-12-15", Note: "x"}); err != nil || upd.Amount != 700 || upd.Note != "x" {
		t.Fatalf("update: %+v %v", upd, err)
	}
	linked, _ := s.ListTransactions(ctx, short.ID, 0)
	if _, err = s.UpdateTransaction(ctx, linked[0].ID, models.SavingsTransactionInput{Kind: models.TxDeposit, Amount: 1, Date: "2026-12-14"}); err == nil {
		t.Fatal("income-linked deposit must not be editable here")
	}
}

func TestExportImport(t *testing.T) {
	ctx := context.Background()
	a := newStore(t)
	admin, err := a.Enroll(ctx, Enrollment{Phone: "+79990000000", Secret: "SECRET", Step: 1, AsAdmin: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CreateFamily(ctx, admin.ID, "Тайная семья"); err != nil {
		t.Fatal(err)
	}
	inc, _ := a.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	g, _ := a.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подушка"})
	if _, err := a.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindSavings, Title: "x", Amount: 30000, SavingsGoalID: &g.ID}}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := a.Export(ctx, &buf); err != nil {
		t.Fatal(err)
	}

	b := newStore(t)
	if _, err := b.Enroll(ctx, Enrollment{Phone: "+71110000000", Secret: "OTHER", Step: 1, AsAdmin: true}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CreateIncome(ctx, models.IncomeInput{Title: "старое", Amount: 5, Date: "2026-01-01"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Import(ctx, bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	incs, _ := b.ListIncomes(ctx, IncomeFilter{})
	if len(incs) != 1 || incs[0].Title != "ЗП" || incs[0].Saved != 30000 {
		t.Fatalf("incomes after import: %+v", incs)
	}
	if _, err := b.UserByPhone(ctx, "+71110000000"); err != nil {
		t.Fatal("own account lost after import")
	}
	if _, err := b.UserByPhone(ctx, "+79990000000"); err == nil {
		t.Fatal("account leaked through backup")
	}
	var families int
	if err := b.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM families`).Scan(&families); err != nil || families != 0 {
		t.Fatalf("families leaked through backup: %d %v", families, err)
	}
	if err := b.Import(ctx, strings.NewReader(strings.Repeat("x", 2000))); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestGameRewardsAndChest(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	now := mustDate("2026-12-20")
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	g, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Подушка"})
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindSavings, Title: "x", Amount: 100000, SavingsGoalID: &g.ID}}); err != nil {
		t.Fatal(err)
	}
	st, err := s.Game(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.NewRewards) < 4 || st.Gems < 400 {
		t.Fatalf("rewards %+v gems %d", st.NewRewards, st.Gems)
	}
	again, _ := s.Game(ctx, now)
	if len(again.NewRewards) != 0 || again.Gems != st.Gems {
		t.Fatal("rewards must be granted once")
	}
	res, err := s.OpenChest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Gems != st.Gems-100+res.Refund {
		t.Fatalf("gems after chest %d", res.Gems)
	}
	if err := s.Equip(ctx, res.Item.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Equip(ctx, "skin_king"); err == nil && res.Item.ID != "skin_king" {
		t.Fatal("equipping an unowned item must fail")
	}
}

func TestTakeFromAnotherItem(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	inc, _ := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 100000, Date: "2026-12-14"})
	g, _ := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Вклад"})
	paid := true
	created, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: models.KindExpense, Title: "Аренда", Amount: 40000, Paid: &paid},
		{Kind: models.KindSavings, Title: "Вклад", Amount: 60000, SavingsGoalID: &g.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	rent, alfa := created[0].ID, created[1].ID
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindExpense, Title: "Такси", Amount: 5000}}); err == nil {
		t.Fatal("over-allocation without source accepted")
	}
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindExpense, Title: "Такси", Amount: 5000, TakeFromID: &rent}}); err == nil {
		t.Fatal("took money from a paid expense")
	}
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindExpense, Title: "Такси", Amount: 5000, TakeFromID: &alfa}}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetIncome(ctx, inc.ID)
	goal, _ := s.GetGoal(ctx, g.ID)
	if got.Remaining != 0 || got.Saved != 55000 || goal.Balance != 55000 {
		t.Fatalf("remaining %d saved %d goal %d", got.Remaining, got.Saved, goal.Balance)
	}
	if _, err := s.CreateTransaction(ctx, g.ID, models.SavingsTransactionInput{Kind: models.TxWithdrawal, Amount: 54000, Date: "2026-12-15"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{{Kind: models.KindExpense, Title: "Кафе", Amount: 5000, TakeFromID: &alfa}}); err == nil {
		t.Fatal("took already withdrawn savings")
	}
}

func TestGoalInitialBalance(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	g, err := s.CreateGoal(ctx, models.SavingsGoalInput{Name: "Вклад", InitialBalance: 5_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if g.Balance != 5_000_000 {
		t.Fatalf("balance %d", g.Balance)
	}
	txs, _ := s.ListTransactions(ctx, g.ID, 10)
	if len(txs) != 1 || txs[0].Note != "Начальный остаток" || txs[0].AllocationID != nil {
		t.Fatalf("txs %+v", txs)
	}
	in := models.SavingsGoalInput{Name: "Вклад", InitialBalance: 100}
	if _, err := s.UpdateGoal(ctx, g.ID, in); err != nil {
		t.Fatal(err)
	}
	if g2, _ := s.GetGoal(ctx, g.ID); g2.Balance != 5_000_000 {
		t.Fatalf("update changed balance: %d", g2.Balance)
	}
}
