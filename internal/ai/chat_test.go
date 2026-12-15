package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

type llmRequest struct {
	Messages   []message `json:"messages"`
	ToolChoice string    `json:"tool_choice"`
}

type script func(n int, r llmRequest) (int, message)

func newAgent(t *testing.T, play script) (*Agent, *[]llmRequest) {
	t.Helper()
	ctx := context.Background()
	store, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	var seen []llmRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llmRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		seen = append(seen, req)
		status, msg := play(len(seen), req)
		if status != http.StatusOK {
			http.Error(w, "upstream_error", status)
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	if err := store.SaveAIConfig(ctx, db.AIConfig{BaseURL: srv.URL, Model: "m"}, nil, true); err != nil {
		t.Fatal(err)
	}
	a := New(store)
	a.RetryDelay = time.Millisecond
	return a, &seen
}

func call(id, name, args string) message {
	c := toolCall{ID: id, Type: "function"}
	c.Function.Name, c.Function.Arguments = name, args
	return message{Role: "assistant", ToolCalls: []toolCall{c}}
}

func say(text string) message { return message{Role: "assistant", Content: text} }

func fullIncome(t *testing.T, s *db.Store) (incomeID, envelopeID int64) {
	t.Helper()
	ctx := context.Background()
	inc, err := s.CreateIncome(ctx, models.IncomeInput{Title: "ЗП", Amount: 1000000, Date: "2026-12-14"})
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.CreateAllocations(ctx, inc.ID, []models.AllocationInput{
		{Kind: "expense", Title: "Продукты", Amount: 800000, GroupName: "Сбер"},
		{Kind: "expense", Title: "Связь", Amount: 200000},
	})
	if err != nil {
		t.Fatal(err)
	}
	return inc.ID, items[0].ID
}

func TestSpendFromEnvelopeWhenIncomeIsFull(t *testing.T) {
	ctx := context.Background()
	var incomeID, envelopeID int64
	a, seen := newAgent(t, func(n int, _ llmRequest) (int, message) {
		switch n {
		case 1, 2:
			return 200, call(fmt.Sprint("c", n), "add_allocations", fmt.Sprintf(`{"income_id":%d,"items":[{"kind":"expense","title":"Продукты у француза","amount":596,"paid":true}]}`, incomeID))
		case 3:
			return 200, call("c3", "spend_from_envelope", fmt.Sprintf(`{"envelope_id":%d,"amount":596,"title":"Продукты у француза"}`, envelopeID))
		}
		return 200, say("Записал")
	})
	incomeID, envelopeID = fullIncome(t, a.Store)

	res, err := a.Chat(ctx, 0, "Внеси расход 596 рублей - продукты у француза, возьми их из конверта продукты")
	if err != nil || !res.Changed {
		t.Fatalf("chat: %v %+v", err, res)
	}
	second := (*seen)[1].Messages
	if help := second[len(second)-1].Content; !strings.Contains(help, "spend_from_envelope") || !strings.Contains(help, fmt.Sprintf(`"id":%d`, envelopeID)) {
		t.Errorf("error does not show the way out: %s", help)
	}
	third := (*seen)[2].Messages
	if repeat := third[len(third)-1].Content; !strings.Contains(repeat, "already failed") {
		t.Errorf("repeated call was executed: %s", repeat)
	}
	inc, _ := a.Store.GetIncome(ctx, incomeID)
	if inc.Remaining != 0 || inc.Spent != 59600 || inc.Planned != 940400 {
		t.Fatalf("remaining %d spent %d planned %d", inc.Remaining, inc.Spent, inc.Planned)
	}
}

func TestFailedCallMayBeRepeatedAfterAChange(t *testing.T) {
	ctx := context.Background()
	var incomeID, envelopeID int64
	a, _ := newAgent(t, func(n int, _ llmRequest) (int, message) {
		switch n {
		case 1, 3:
			return 200, call(fmt.Sprint("c", n), "add_allocations", fmt.Sprintf(`{"income_id":%d,"items":[{"kind":"expense","title":"Хлеб","amount":596,"paid":true}]}`, incomeID))
		case 2:
			return 200, call("c2", "update_allocation", fmt.Sprintf(`{"id":%d,"amount":7404}`, envelopeID))
		}
		return 200, say("Записал")
	})
	incomeID, envelopeID = fullIncome(t, a.Store)
	if _, err := a.Chat(ctx, 0, "сначала отними, потом создай"); err != nil {
		t.Fatal(err)
	}
	if inc, _ := a.Store.GetIncome(ctx, incomeID); inc.Spent != 59600 || inc.Remaining != 0 {
		t.Fatalf("spent %d remaining %d", inc.Spent, inc.Remaining)
	}
}

func TestStuckAgentStopsAndExplains(t *testing.T) {
	var incomeID int64
	a, seen := newAgent(t, func(n int, r llmRequest) (int, message) {
		if r.ToolChoice == "none" {
			return 200, say("Не хватает денег, из какого конверта взять?")
		}
		return 200, call(fmt.Sprint("c", n), "add_allocations", fmt.Sprintf(`{"income_id":%d,"items":[{"kind":"expense","title":"x%d","amount":596}]}`, incomeID, n))
	})
	incomeID, _ = fullIncome(t, a.Store)
	res, err := a.Chat(context.Background(), 0, "внеси расход")
	if err != nil {
		t.Fatal(err)
	}
	if len(*seen) != maxFailedRounds+1 {
		t.Errorf("requests = %d, want %d", len(*seen), maxFailedRounds+1)
	}
	if last := res.Messages[len(res.Messages)-1]; !strings.Contains(last.Content, "из какого конверта") {
		t.Errorf("last message = %q", last.Content)
	}
}

func TestTemporaryFailureIsRetried(t *testing.T) {
	a, seen := newAgent(t, func(n int, _ llmRequest) (int, message) {
		if n < maxAttempts {
			return http.StatusBadGateway, message{}
		}
		return 200, say("готово")
	})
	res, err := a.Chat(context.Background(), 0, "привет")
	if err != nil || len(*seen) != maxAttempts || res.Messages[1].Content != "готово" {
		t.Fatalf("%v requests=%d %+v", err, len(*seen), res.Messages)
	}
}

func TestPermanentFailureIsNotRetried(t *testing.T) {
	a, seen := newAgent(t, func(int, llmRequest) (int, message) { return http.StatusUnauthorized, message{} })
	res, err := a.Chat(context.Background(), 0, "привет")
	if err != nil || len(*seen) != 1 || !strings.HasPrefix(res.Messages[1].Content, errorPrefix) {
		t.Fatalf("%v requests=%d %+v", err, len(*seen), res.Messages)
	}
}

func TestRejectedHistoryIsFolded(t *testing.T) {
	ctx := context.Background()
	a, _ := newAgent(t, func(n int, r llmRequest) (int, message) {
		switch {
		case n == 1:
			return 200, call("c1", "create_category", `{"name":"Пекарня"}`)
		case n == 2:
			return 200, say("Создал")
		case len(r.Messages) > 2:
			return http.StatusBadGateway, message{}
		case !strings.Contains(r.Messages[1].Content, "done: create_category") || !strings.HasSuffix(r.Messages[1].Content, "а теперь?"):
			return http.StatusBadRequest, message{}
		}
		return 200, say("ожил")
	})
	first, err := a.Chat(ctx, 0, "создай категорию")
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.Chat(ctx, first.ChatID, "а теперь?")
	if err != nil || res.Messages[len(res.Messages)-1].Content != "ожил" {
		t.Fatalf("%v %+v", err, res.Messages)
	}
}

func TestReasoningIsReturnedToTheModel(t *testing.T) {
	ctx := context.Background()
	a, seen := newAgent(t, func(n int, _ llmRequest) (int, message) {
		if n == 1 {
			m := call("c1", "get_overview", `{}`)
			m.Reasoning = "надо посмотреть"
			return 200, m
		}
		return 200, say("ок")
	})
	first, err := a.Chat(ctx, 0, "привет")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Chat(ctx, first.ChatID, "ещё"); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 2} {
		if got := (*seen)[i].Messages[2].Reasoning; got != "надо посмотреть" {
			t.Errorf("request %d reasoning = %q", i+1, got)
		}
	}
}
