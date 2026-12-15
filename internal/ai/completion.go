package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"xpense/internal/db"
	"xpense/internal/models"
)

const maxAttempts = 3

type apiError struct {
	error
	status int
}

func (e *apiError) Unwrap() error { return e.error }

func (e *apiError) temporary() bool {
	return e.status == 0 || e.status == http.StatusTooManyRequests || e.status >= 500
}

func historyRejected(err error) bool {
	var e *apiError
	return errors.As(err, &e) && (e.status == http.StatusBadRequest || e.status == http.StatusUnprocessableEntity || e.status >= 500)
}

func (a *Agent) complete(ctx context.Context, cfg db.AIConfig, msgs []message, toolChoice string) (message, error) {
	body := map[string]any{"model": cfg.Model, "messages": msgs, "temperature": 0.2}
	if toolChoice != "" {
		body["tools"] = toolDefs
		body["tool_choice"] = toolChoice
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return message{}, err
	}
	delay := a.RetryDelay
	for attempt := 1; ; attempt++ {
		reply, err := a.request(ctx, cfg, raw)
		var e *apiError
		if err == nil || attempt == maxAttempts || !errors.As(err, &e) || !e.temporary() {
			return reply, err
		}
		select {
		case <-ctx.Done():
			return message{}, err
		case <-time.After(delay):
		}
		delay *= 3
	}
}

func (a *Agent) request(ctx context.Context, cfg db.AIConfig, raw []byte) (message, error) {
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
		failure := models.Invalid("не удалось связаться с API: %v", err)
		var ne net.Error
		if ctx.Err() != nil || errors.Is(err, errPrivateAddress) || (errors.As(err, &ne) && ne.Timeout()) {
			return message{}, failure
		}
		return message{}, &apiError{error: failure}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return message{}, models.Invalid("ответ API оборвался: %v", err)
	}
	if res.StatusCode >= 300 {
		return message{}, &apiError{error: statusError(res.StatusCode, string(data)), status: res.StatusCode}
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Choices) == 0 {
		return message{}, models.Invalid("API вернуло неожиданный ответ — это точно OpenAI-совместимый /chat/completions?")
	}
	reply := out.Choices[0].Message
	reply.Content = thinkBlock.ReplaceAllString(reply.Content, "")
	return reply, nil
}

var thinkBlock = regexp.MustCompile(`(?s)^\s*<think>.*?</think>\s*`)

func statusError(status int, body string) error {
	snippet := []rune(strings.TrimSpace(body))
	if len(snippet) > 300 {
		snippet = append(snippet[:300], '…')
	}
	switch {
	case status == http.StatusTooManyRequests:
		return models.Invalid("провайдер модели ограничил частоту запросов (429). Подождите минуту и повторите. Ответ: %s", string(snippet))
	case status >= 500:
		return models.Invalid("провайдер модели сейчас не отвечает (%d). Я попробовал несколько раз — повторите чуть позже или выберите другую модель. Ответ: %s", status, string(snippet))
	}
	return models.Invalid("API ответило %d: %s", status, string(snippet))
}

func foldHistory(past []message) []message {
	if len(past) < 2 {
		return past
	}
	last := past[len(past)-1]
	results := map[string]string{}
	for _, m := range past {
		if m.Role == "tool" {
			results[m.ToolCallID] = m.Content
		}
	}
	var b strings.Builder
	b.WriteString("Earlier conversation, for context only (do not repeat actions that are already done):\n")
	for _, m := range past[:len(past)-1] {
		if text := strings.TrimSpace(m.Content); text != "" && m.Role != "tool" {
			fmt.Fprintf(&b, "%s: %s\n", m.Role, text)
		}
		for _, c := range m.ToolCalls {
			if out := results[c.ID]; mutating[c.Function.Name] && !isFailure(out) {
				fmt.Fprintf(&b, "done: %s %s\n", c.Function.Name, c.Function.Arguments)
			}
		}
	}
	fmt.Fprintf(&b, "\nCurrent message:\n%s", last.Content)
	return []message{{Role: "user", Content: b.String()}}
}
