package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

func newToolbox(t *testing.T) *toolbox {
	t.Helper()
	a, _ := newAgent(t, func(int, llmRequest) (int, message) { return 200, say("ок") })
	return &toolbox{store: a.Store, now: time.Now}
}

func must(t *testing.T, r toolResult) map[string]any {
	t.Helper()
	if r.err != "" {
		t.Fatalf("tool failed: %s", r.out)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(r.out), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNormalizeArgs(t *testing.T) {
	for _, c := range []struct{ tool, in, want string }{
		{"spend_from_envelope", `{"envelope_id":"41","amount":"1 596,50","title":7,"paid":"true"}`, `{"amount":1596.5,"envelope_id":41,"paid":true,"title":"7"}`},
		{"add_allocations", `{"income_id":1,"items":"[{\"kind\":\"Expense\",\"title\":\"a\",\"amount\":1}]"}`, `{"income_id":1,"items":[{"amount":1,"kind":"expense","title":"a"}]}`},
		{"add_allocations", `{"income_id":1,"items":{"kind":"expense","amount":1}}`, `{"income_id":1,"items":[{"amount":1,"kind":"expense"}]}`},
		{"search_allocations", `{"query":"такси","kind":"","paid":null,"limit":""}`, `{"query":"такси"}`},
		{"update_allocation", `{"id":1,"category":""}`, `{"category":"","id":1}`},
		{"get_overview", `{"random_string":"x"}`, `{}`},
		{"get_overview", ``, `{}`},
		{"get_overview", `null`, `{}`},
	} {
		if got, err := normalizeArgs(c.tool, c.in); err != nil || string(got) != c.want {
			t.Errorf("%s %s = %s (%v), want %s", c.tool, c.in, got, err, c.want)
		}
	}
	for _, c := range []struct{ tool, in, want string }{
		{"spend_from_envelope", `{"envelope_id":1,"amount":"1.596","title":"x"}`, "amount"},
		{"spend_from_envelope", `{"envelope_id":1,"amount":"1,596","title":"x"}`, "amount"},
		{"spend_from_envelope", `{"envelope_id":1.5,"amount":1,"title":"x"}`, "envelope_id"},
		{"spend_from_envelope", `{"amount":1,"title":"x"}`, "не хватает параметра «envelope_id»"},
		{"update_allocation", `{"id":1,"price":5}`, "неизвестный параметр «price»"},
		{"add_allocations", `{"income_id":1,"items":[{"kind":"трата","amount":1}]}`, "expense, savings"},
		{"analytics", `{"from":"2026-12-01"`, "не JSON"},
		{"drop_database", `{}`, "неизвестный инструмент"},
	} {
		if _, err := normalizeArgs(c.tool, c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %s: %v, want %q", c.tool, c.in, err, c.want)
		}
	}
}

func TestRefundReturnsMoneyToTheEnvelope(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	incomeID, env := fullIncome(t, tb.store)
	spent := must(t, tb.run(ctx, "spend_from_envelope", fmt.Sprintf(`{"envelope_id":%d,"amount":8000,"title":"Закупка"}`, env)))
	id := spent["expense"].(map[string]any)["id"].(float64)
	must(t, tb.run(ctx, "move_money", fmt.Sprintf(`{"from_id":%.0f,"new_envelope":"Продукты","amount":3000}`, id)))
	inc, _ := tb.store.GetIncome(ctx, incomeID)
	if inc.Spent != 500000 || inc.Planned != 500000 || inc.Remaining != 0 {
		t.Fatalf("spent %d planned %d remaining %d", inc.Spent, inc.Planned, inc.Remaining)
	}
	if r := tb.run(ctx, "move_money", fmt.Sprintf(`{"from_id":%.0f,"new_envelope":"Продукты","amount":9000}`, id)); !strings.Contains(r.out, "open_envelopes") {
		t.Errorf("no way out offered: %s", r.out)
	}
}

func TestGoalTools(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	must(t, tb.run(ctx, "create_goal", `{"name":"Подарки","kind":"short","initial_balance":5000}`))
	must(t, tb.run(ctx, "create_goal", `{"name":"Отпуск","kind":"long"}`))
	gift := must(t, tb.run(ctx, "goal_transaction", `{"goal":"подарки","kind":"withdrawal","amount":3000,"note":"Подарок маме"}`))
	if r := tb.run(ctx, "goal_transaction", `{"goal":"Подарки","kind":"withdrawal","amount":2001}`); !strings.Contains(r.out, `"balance":2000`) {
		t.Errorf("balance not explained: %s", r.out)
	}
	must(t, tb.run(ctx, "transfer_between_goals", `{"from_goal":"Подарки","to_goal":"Отпуск","amount":500}`))
	must(t, tb.run(ctx, "delete_goal_transaction", fmt.Sprintf(`{"id":%.0f}`, gift["transaction_id"])))
	must(t, tb.run(ctx, "update_goal", `{"goal":"Отпуск","target":100000,"archived":true}`))
	if h := must(t, tb.run(ctx, "goal_history", `{"goal":"Подарки"}`)); h["goal"].(map[string]any)["balance"] != 4500.0 || len(h["transactions"].([]any)) != 2 {
		t.Errorf("history = %v", h)
	}
	incomeID, _ := fullIncome(t, tb.store)
	if r := tb.run(ctx, "add_allocations", fmt.Sprintf(`{"income_id":%d,"items":[{"kind":"savings","goal":"Отпуск","amount":1}]}`, incomeID)); !strings.Contains(r.err, "завершена") {
		t.Errorf("finished goal accepted money: %s", r.out)
	}
}

func TestLongListsSayTheyAreIncomplete(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	for i := range 26 {
		if _, err := tb.store.CreateIncome(ctx, models.IncomeInput{Title: fmt.Sprint(i), Amount: 100, Date: "2026-12-14"}); err != nil {
			t.Fatal(err)
		}
	}
	out := must(t, tb.run(ctx, "list_incomes", `{"limit":50}`))
	if len(out["incomes"].([]any)) != 24 || out["has_more"] != true {
		t.Fatalf("got %d, has_more %v", len(out["incomes"].([]any)), out["has_more"])
	}
}

func TestUpdateIncomeKeepsItemsCovered(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	incomeID, _ := fullIncome(t, tb.store)
	if out := must(t, tb.run(ctx, "update_income", fmt.Sprintf(`{"id":%d,"amount":12000}`, incomeID))); out["remaining"] != 2000.0 || out["title"] != "ЗП" {
		t.Errorf("income = %v", out)
	}
	if r := tb.run(ctx, "update_income", fmt.Sprintf(`{"id":%d,"amount":9000}`, incomeID)); !strings.Contains(r.out, "open_envelopes") {
		t.Errorf("conflict not explained: %s", r.out)
	}
}

func TestExpenseIsNotRecordedTwiceAfterACrash(t *testing.T) {
	ctx := context.Background()
	var env, incomeID int64
	spend := func(id string) message {
		return call(id, "spend_from_envelope", fmt.Sprintf(`{"envelope_id":%d,"amount":596,"title":"Хлеб"}`, env))
	}
	down := true
	a, _ := newAgent(t, func(n int, r llmRequest) (int, message) {
		last := r.Messages[len(r.Messages)-1]
		switch {
		case last.Role == "tool" && down:
			return http.StatusBadGateway, message{}
		case last.Role == "user" && strings.Contains(last.Content, "Earlier conversation"):
			return http.StatusBadGateway, message{}
		case last.Role == "user":
			return 200, spend("same_id")
		}
		return 200, say("ок")
	})
	incomeID, env = fullIncome(t, a.Store)
	spentNow := func() int64 {
		inc, _ := a.Store.GetIncome(ctx, incomeID)
		return inc.Spent
	}
	first, err := a.Chat(ctx, 0, "внеси 596")
	if err != nil || !strings.Contains(first.Messages[len(first.Messages)-1].Content, "уже сохранена") {
		t.Fatalf("%v %+v", err, first.Messages)
	}
	down = false
	for i, want := range []int64{59600, 119200} {
		if _, err := a.Chat(ctx, first.ChatID, "внеси 596"); err != nil {
			t.Fatal(err)
		}
		if got := spentNow(); got != want {
			t.Fatalf("attempt %d: spent %d, want %d", i+2, got, want)
		}
	}
	msgs, _ := a.Store.AIMessages(ctx, first.ChatID, 0, 100)
	seen := map[string]bool{}
	for _, m := range msgs {
		if m.Role == "tool" && seen[m.ToolCallID] {
			t.Errorf("call id %q reused", m.ToolCallID)
		}
		seen[m.ToolCallID] = true
	}
}

func TestIdenticalCallsInOneReplyAreBothRecorded(t *testing.T) {
	ctx := context.Background()
	var env, incomeID int64
	a, _ := newAgent(t, func(n int, _ llmRequest) (int, message) {
		if n > 2 {
			return 200, say("ок")
		}
		m := call("", "spend_from_envelope", fmt.Sprintf(`{"envelope_id":%d,"amount":200,"title":"Кофе"}`, env))
		if n == 1 {
			m.ToolCalls = append(m.ToolCalls, m.ToolCalls[0])
		}
		return 200, m
	})
	incomeID, env = fullIncome(t, a.Store)
	if _, err := a.Chat(ctx, 0, "два кофе по 200"); err != nil {
		t.Fatal(err)
	}
	if inc, _ := a.Store.GetIncome(ctx, incomeID); inc.Spent != 40000 {
		t.Fatalf("spent %d, want two coffees", inc.Spent)
	}
}

func TestBrokenArgumentsDoNotPoisonTheChat(t *testing.T) {
	a, seen := newAgent(t, func(n int, _ llmRequest) (int, message) {
		if n == 1 {
			return 200, call("c1", "add_allocations", `{"income_id":1,"items":[{"kind":"exp`)
		}
		return 200, say("<think>хм</think>\nПовторите, пожалуйста")
	})
	res, err := a.Chat(context.Background(), 0, "добавь")
	if err != nil {
		t.Fatal(err)
	}
	second := (*seen)[1].Messages
	if args := second[2].ToolCalls[0].Function.Arguments; !json.Valid([]byte(args)) {
		t.Errorf("invalid JSON sent back: %s", args)
	}
	if !isFailure(second[3].Content) {
		t.Errorf("model not told: %s", second[3].Content)
	}
	if last := res.Messages[len(res.Messages)-1].Content; last != "Повторите, пожалуйста" {
		t.Errorf("thinking leaked: %q", last)
	}
}

func TestInterruptedCallsStopAtFinishedTurn(t *testing.T) {
	spend := `[{"id":"a","function":{"name":"spend_from_envelope","arguments":"{}"}}]`
	turn := []db.AIMessage{{Role: "user"}, {Role: "assistant", ToolCalls: spend}, {Role: "tool", ToolCallID: "a", Content: "{}"}}
	finished := append(append([]db.AIMessage{}, turn...), db.AIMessage{Role: "assistant", Content: "готово"}, db.AIMessage{Role: "user"})
	if got := interruptedCalls(finished); len(got) != 0 {
		t.Errorf("finished turn blocks repeats: %v", got)
	}
	failedTwice := append(append([]db.AIMessage{}, turn...), db.AIMessage{Role: "user"}, db.AIMessage{Role: "assistant", Content: errorPrefix + "502"}, db.AIMessage{Role: "user"})
	if got := interruptedCalls(failedTwice); len(got) != 1 {
		t.Errorf("lost the saved call: %v", got)
	}
}

func TestGoalMoneyGoesToEnvelopeAndBack(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	incomeID, env := fullIncome(t, tb.store)
	must(t, tb.run(ctx, "create_goal", `{"name":"Копилка Альфа","kind":"long","initial_balance":80685.32}`))
	before, _ := tb.store.GetAllocation(ctx, env)
	out := must(t, tb.run(ctx, "goal_to_envelope", fmt.Sprintf(`{"goal":"копилка альфа","envelope_id":%d,"amount":1413.32}`, env)))
	if out["goal"].(map[string]any)["balance"] != 79272.0 || out["envelope"].(map[string]any)["amount"] != rub(before.Amount+141332) {
		t.Fatalf("result = %v", out)
	}
	if out["income"].(map[string]any)["added_from_goals"] != 1413.32 {
		t.Fatalf("income = %v", out["income"])
	}
	must(t, tb.run(ctx, "expense_to_goal", fmt.Sprintf(`{"from_id":%d,"goal":"Копилка Альфа","amount":1413.32}`, env)))
	inc, _ := tb.store.GetIncome(ctx, incomeID)
	if after, _ := tb.store.GetAllocation(ctx, env); after.Amount != before.Amount || inc.TopUp != 0 || inc.Saved != 0 {
		t.Fatalf("not undone: %+v", inc)
	}
	must(t, tb.run(ctx, "goal_to_envelope", `{"goal":"Копилка Альфа","amount":10}`))
	if inc, _ := tb.store.GetIncome(ctx, incomeID); inc.Remaining != 1000 {
		t.Fatalf("remaining %d", inc.Remaining)
	}
	if r := tb.run(ctx, "goal_to_envelope", `{"goal":"Копилка Альфа","amount":1000000}`); !strings.Contains(r.out, `"balance"`) {
		t.Errorf("balance not explained: %s", r.out)
	}
}

func TestGoalPurchasesAreSpending(t *testing.T) {
	ctx := context.Background()
	tb := newToolbox(t)
	incomeID, _ := fullIncome(t, tb.store)
	must(t, tb.run(ctx, "create_goal", `{"name":"Копилка","kind":"long","initial_balance":1000}`))
	out := must(t, tb.run(ctx, "spend_from_goal", `{"goal":"Копилка","amount":300,"title":"MacBook","category":"Покупки"}`))
	if out["expense"].(map[string]any)["title"] != "MacBook" || out["goal"].(map[string]any)["balance"] != 700.0 {
		t.Fatalf("result = %v", out)
	}
	old := must(t, tb.run(ctx, "goal_transaction", `{"goal":"Копилка","kind":"withdrawal","amount":200}`))
	args := fmt.Sprintf(`{"id":%.0f,"title":"Чехол","category":"Покупки"}`, old["transaction_id"])
	must(t, tb.run(ctx, "link_goal_withdrawal", args))
	if r := tb.run(ctx, "link_goal_withdrawal", args); !strings.Contains(r.err, "уже учтено") {
		t.Errorf("linked twice: %s", r.out)
	}
	if inc, _ := tb.store.GetIncome(ctx, incomeID); inc.Spent != 50000 || inc.TopUp != 50000 || inc.Remaining != 0 {
		t.Fatalf("income = %+v", inc)
	}
}
