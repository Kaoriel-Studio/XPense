package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

const (
	maxRounds  = 10
	historyLen = 40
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
}

type Agent struct {
	Store   *db.Store
	Client  *http.Client
	Now     func() time.Time
	Author  string
	Members []string
}

func New(store *db.Store) *Agent {
	return &Agent{Store: store, Client: TrustedClient, Now: time.Now}
}

var ErrNotConfigured = models.Invalid("помощник не настроен — укажите адрес API и модель")

func (a *Agent) complete(ctx context.Context, cfg db.AIConfig, msgs []message, withTools bool) (message, error) {
	body := map[string]any{"model": cfg.Model, "messages": msgs, "temperature": 0.2}
	if withTools {
		body["tools"] = toolDefs
		body["tool_choice"] = "auto"
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	}
	client := a.Client
	if !cfg.AllowPrivate {
		client = PublicClient
	}
	res, err := client.Do(req)
	if err != nil {
		return message{}, models.Invalid("не удалось связаться с API: %v", err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 300 {
			snippet = snippet[:300] + "…"
		}
		return message{}, models.Invalid("API ответило %d: %s", res.StatusCode, snippet)
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return message{}, models.Invalid("API вернуло неожиданный ответ — это точно OpenAI-совместимый /chat/completions?")
	}
	return out.Choices[0].Message, nil
}

func (a *Agent) Test(ctx context.Context) (string, error) {
	cfg, err := a.Store.AIConfig(ctx)
	if err != nil {
		return "", err
	}
	if cfg.BaseURL == "" || cfg.Model == "" {
		return "", ErrNotConfigured
	}
	m, err := a.complete(ctx, cfg, []message{{Role: "user", Content: "Ответь одним словом: готов?"}}, false)
	return strings.TrimSpace(m.Content), err
}

const errorPrefix = "⚠ "

const DefaultSystemPrompt = `You are the assistant inside XPense, a personal finance app. Reply in the user's language (Russian unless they write otherwise), briefly and to the point.

How the app works:
- An income (a paycheck) is split into items. An item is either an expense or a transfer into a savings goal (kind=savings).
- An expense has a paid flag: false means it is still "in its envelope" (planned), true means the money is already spent.
- Items can be grouped (group), e.g. by bank or account.
- Goals are long-term (kind=long, real savings that earn XP) or short-term (kind=short, a reserve for upcoming spending such as gifts or subscriptions). A short-term goal may have a due_date.
- A template is a set of items for a new paycheck. A row with fill_rest=true takes everything left after the other rows.
- An income can never be allocated beyond its amount. If it is already fully allocated and a new item is needed, pass take_from_id: the shortfall is taken from another item of the same income (prefer savings or an unspent envelope; ask if it is not obvious).

Rules:
- All amounts in tools are in major currency units, not cents.
- Look the data up first (get_overview, list_incomes), then act. Never invent ids.
- When asked to split, sort or fix items, do it with tools and briefly list what you changed.
- Before deleting anything or making bulk changes the user did not explicitly ask for, ask first.
- Categories and goals can be referenced by name.`

func EffectivePrompt(cfg db.AIConfig) string {
	if p := strings.TrimSpace(cfg.SystemPrompt); p != "" {
		return p
	}
	return DefaultSystemPrompt
}

func (a *Agent) systemPrompt(ctx context.Context, cfg db.AIConfig) string {
	settings, _ := a.Store.GetSettings(ctx)
	prompt := fmt.Sprintf("%s\n\nContext:\n- Today: %s\n- Currency: %s", EffectivePrompt(cfg), a.Now().Format("2006-01-02"), settings["currency"])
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
		msg := message{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID}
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
	if len(text) > 8000 {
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
	msgs := append([]message{{Role: "system", Content: a.systemPrompt(ctx, cfg)}}, history(stored)...)
	tools := &toolbox{store: a.Store, now: a.Now}

	for round := 0; round < maxRounds; round++ {
		reply, err := a.complete(ctx, cfg, msgs, true)
		if err != nil {
			if _, serr := save(db.AIMessage{Role: "assistant", Content: errorPrefix + errorText(err)}); serr != nil {
				return res, serr
			}
			return collect()
		}
		calls := ""
		if len(reply.ToolCalls) > 0 {
			for i := range reply.ToolCalls {
				if reply.ToolCalls[i].Type == "" {
					reply.ToolCalls[i].Type = "function"
				}
			}
			raw, _ := json.Marshal(reply.ToolCalls)
			calls = string(raw)
		}
		if _, err := save(db.AIMessage{Role: "assistant", Content: reply.Content, ToolCalls: calls}); err != nil {
			return res, err
		}
		msgs = append(msgs, message{Role: "assistant", Content: reply.Content, ToolCalls: reply.ToolCalls})
		if len(reply.ToolCalls) == 0 {
			return collect()
		}
		for _, c := range reply.ToolCalls {
			out, changed := tools.run(ctx, c.Function.Name, c.Function.Arguments)
			res.Changed = res.Changed || changed
			if _, err := save(db.AIMessage{Role: "tool", Content: out, ToolCallID: c.ID}); err != nil {
				return res, err
			}
			msgs = append(msgs, message{Role: "tool", Content: out, ToolCallID: c.ID})
		}
	}
	if _, err := save(db.AIMessage{Role: "assistant", Content: "Я сделал много шагов подряд и остановился. Напишите, продолжить ли."}); err != nil {
		return res, err
	}
	return collect()
}

func errorText(err error) string {
	var v *models.ValidationError
	if errors.As(err, &v) {
		return v.Msg
	}
	var c *models.ConflictError
	if errors.As(err, &c) {
		return c.Msg
	}
	if errors.Is(err, models.ErrNotFound) {
		return "не найдено"
	}
	return err.Error()
}
