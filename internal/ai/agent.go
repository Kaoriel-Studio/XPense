package ai

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"xpense/internal/db"
	"xpense/internal/models"
)

const (
	maxRounds  = 20
	historyLen = 80
)

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Reasoning  string     `json:"reasoning_content,omitempty"`
}

type Agent struct {
	Store   *db.Store
	Client  *http.Client
	Now     func() time.Time
	Author  string
	Members []string

	RetryDelay time.Duration
}

func New(store *db.Store) *Agent {
	return &Agent{Store: store, Client: TrustedClient, Now: time.Now, RetryDelay: time.Second}
}

var ErrNotConfigured = models.Invalid("помощник не настроен — укажите адрес API и модель")

func (a *Agent) Test(ctx context.Context) (string, error) {
	cfg, err := a.Store.AIConfig(ctx)
	if err != nil {
		return "", err
	}
	if cfg.BaseURL == "" || cfg.Model == "" {
		return "", ErrNotConfigured
	}
	m, err := a.complete(ctx, cfg, []message{{Role: "user", Content: "Ответь одним словом: готов?"}}, "")
	return strings.TrimSpace(m.Content), err
}

const errorPrefix = "⚠ "

func EffectivePrompt(cfg db.AIConfig) string {
	if p := strings.TrimSpace(cfg.SystemPrompt); p != "" {
		return p
	}
	return DefaultSystemPrompt
}

func (a *Agent) systemPrompt(ctx context.Context, cfg db.AIConfig) string {
	settings, _ := a.Store.GetSettings(ctx)
	prompt := fmt.Sprintf("%s\n\nContext:\n- Today: %s\n- Currency: %s", EffectivePrompt(cfg), a.Now().Format("2006-01-02 (Monday)"), settings["currency"])
	if len(a.Members) > 0 {
		prompt += fmt.Sprintf("\n- This is a shared family budget. Members: %s. Each user message starts with the author's name in square brackets; any member may change the budget.", strings.Join(a.Members, ", "))
	}
	return prompt
}

func history(stored []db.AIMessage) []message {
	start := 0
	for i, m := range stored {
		if m.Role == "user" {
			start = i
			break
		}
	}
	stored = stored[start:]
	answered := map[string]bool{}
	for _, m := range stored {
		if m.Role == "tool" {
			answered[m.ToolCallID] = true
		}
	}
	kept := map[string]bool{}
	out := make([]message, 0, len(stored))
	for _, m := range stored {
		switch {
		case m.Role == "assistant" && strings.HasPrefix(m.Content, errorPrefix):
			continue
		case m.Role == "tool":
			if !kept[m.ToolCallID] {
				continue
			}
		}
		msg := message{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID, Reasoning: m.Reasoning}
		if m.Role == "user" && m.Author != "" {
			msg.Content = "[" + m.Author + "] " + m.Content
		}
		if m.ToolCalls != "" {
			if err := json.Unmarshal([]byte(m.ToolCalls), &msg.ToolCalls); err != nil {
				continue
			}
			complete := true
			for _, c := range msg.ToolCalls {
				complete = complete && answered[c.ID]
			}
			if !complete {
				continue
			}
			for _, c := range msg.ToolCalls {
				kept[c.ID] = true
			}
		}
		out = append(out, msg)
	}
	return out
}

type Result struct {
	ChatID   int64          `json:"chat_id"`
	Messages []db.AIMessage `json:"messages"`
	Changed  bool           `json:"changed"`
}

func (a *Agent) Chat(ctx context.Context, chatID int64, text string) (Result, error) {
	var res Result
	text = strings.TrimSpace(text)
	if text == "" {
		return res, models.Invalid("пустое сообщение")
	}
	if utf8.RuneCountInString(text) > 8000 {
		return res, models.Invalid("сообщение слишком длинное")
	}
	cfg, err := a.Store.AIConfig(ctx)
	if err != nil {
		return res, err
	}
	if cfg.BaseURL == "" || cfg.Model == "" {
		return res, ErrNotConfigured
	}
	if chatID == 0 {
		if chatID, err = a.Store.CreateAIChat(ctx, text); err != nil {
			return res, err
		}
	}
	unlock, err := a.Store.LockAIChat(chatID)
	if err != nil {
		return res, err
	}
	defer unlock()
	if err := a.Store.AIChatExists(ctx, chatID); err != nil {
		return res, err
	}
	res.ChatID = chatID
	saveCtx := context.WithoutCancel(ctx)
	save := func(m db.AIMessage) (int64, error) {
		m.ChatID = chatID
		return a.Store.AddAIMessage(saveCtx, m)
	}
	firstID, err := save(db.AIMessage{Role: "user", Content: text, Author: a.Author})
	if err != nil {
		return res, err
	}
	collect := func() (Result, error) {
		msgs, err := a.Store.AIMessages(saveCtx, chatID, firstID-1, 500)
		res.Messages = msgs
		return res, err
	}

	stored, err := a.Store.AIMessages(ctx, chatID, 0, historyLen)
	if err != nil {
		return res, err
	}
	system := message{Role: "system", Content: a.systemPrompt(ctx, cfg)}
	past := history(stored)
	var run []message
	folded := false
	ask := func(toolChoice string, extra ...message) (message, error) {
		send := func() (message, error) {
			return a.complete(ctx, cfg, slices.Concat([]message{system}, past, run, extra), toolChoice)
		}
		reply, err := send()
		if err != nil && !folded && len(past) > 1 && historyRejected(err) {
			folded = true
			past = foldHistory(past)
			return send()
		}
		return reply, err
	}
	fail := func(reason string) (Result, error) {
		if res.Changed {
			reason += "\n\nЧасть изменений уже сохранена — проверьте их, прежде чем повторять запрос."
		}
		if _, err := save(db.AIMessage{Role: "assistant", Content: errorPrefix + reason}); err != nil {
			return res, err
		}
		return collect()
	}
	tools := &toolbox{store: a.Store, now: a.Now}
	g := newGuard(stored)
	ids := map[string]bool{}
	for _, m := range stored {
		ids[m.ToolCallID] = true
	}

	for range maxRounds {
		reply, err := ask("auto")
		if err != nil {
			return fail(errorText(err))
		}
		if len(reply.ToolCalls) == 0 && strings.TrimSpace(reply.Content) == "" {
			return fail("Модель вернула пустой ответ. Попробуйте ещё раз.")
		}
		calls := ""
		broken := prepareCalls(reply.ToolCalls, ids)
		if len(reply.ToolCalls) > 0 {
			raw, _ := json.Marshal(reply.ToolCalls)
			calls = string(raw)
		}
		if _, err := save(db.AIMessage{Role: "assistant", Content: reply.Content, ToolCalls: calls, Reasoning: reply.Reasoning}); err != nil {
			return res, err
		}
		run = append(run, message{Role: "assistant", Content: reply.Content, ToolCalls: reply.ToolCalls, Reasoning: reply.Reasoning})
		if len(reply.ToolCalls) == 0 {
			return collect()
		}
		results := make([]toolResult, 0, len(reply.ToolCalls))
		for _, c := range reply.ToolCalls {
			var r toolResult
			if broken[c.ID] {
				r = failure("модель прислала повреждённые аргументы", map[string]any{"hint": brokenHint})
				g.last = r.err
			} else {
				var skip bool
				if r, skip = g.blocked(c); !skip {
					r = tools.run(ctx, c.Function.Name, c.Function.Arguments)
				}
				g.record(c, r)
			}
			results = append(results, r)
			res.Changed = res.Changed || r.changed
			if _, err := save(db.AIMessage{Role: "tool", Content: r.out, ToolCallID: c.ID}); err != nil {
				return res, err
			}
			run = append(run, message{Role: "tool", Content: r.out, ToolCallID: c.ID})
		}
		if g.endRound(results) {
			break
		}
	}

	reply, err := ask("none", message{Role: "user", Content: wrapUpPrompt})
	text = strings.TrimSpace(reply.Content)
	if err != nil || text == "" {
		text = "Я сделал много шагов подряд и остановился. Напишите, продолжить ли."
		if g.rounds >= maxFailedRounds {
			text = fmt.Sprintf("Не получилось выполнить запрос: %s. Уточните, что сделать, — например, из какого конверта взять деньги.", g.last)
		}
		reply.Reasoning = ""
	}
	if _, err := save(db.AIMessage{Role: "assistant", Content: text, Reasoning: reply.Reasoning}); err != nil {
		return res, err
	}
	return collect()
}

func prepareCalls(calls []toolCall, ids map[string]bool) (broken map[string]bool) {
	broken = map[string]bool{}
	for i := range calls {
		c := &calls[i]
		c.Type = "function"
		if c.ID == "" || ids[c.ID] {
			c.ID = rand.Text()[:9]
		}
		ids[c.ID] = true
		if strings.TrimSpace(c.Function.Arguments) == "" {
			c.Function.Arguments = "{}"
		} else if !json.Valid([]byte(c.Function.Arguments)) {
			c.Function.Arguments = "{}"
			broken[c.ID] = true
		}
	}
	return broken
}

const wrapUpPrompt = "[Automatic note from XPense, not from the user] You have to stop calling tools now. In the user's language, briefly say what was actually saved, what was not and why, and ask one concrete question or offer options to finish the task."

func errorText(err error) string {
	return err.Error()
}
