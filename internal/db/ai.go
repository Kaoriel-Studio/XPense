package db

import (
	"context"
	"strings"

	"xpense/internal/models"
)

type AIConfig struct {
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"-"`
	Model        string `json:"model"`
	SystemPrompt string `json:"system_prompt"`
	AllowPrivate bool   `json:"-"`
}

type AIMessage struct {
	ID         int64  `json:"id"`
	Role       string `json:"role"`
	Content    string `json:"content"`
	ToolCalls  string `json:"tool_calls"`
	ToolCallID string `json:"tool_call_id"`
	Author     string `json:"author"`
	CreatedAt  string `json:"created_at"`
}

func (s *Store) AIConfig(ctx context.Context) (AIConfig, error) {
	var c AIConfig
	err := s.DB.QueryRowContext(ctx, `SELECT base_url, api_key, model, system_prompt, allow_private FROM ai_config WHERE id = 1`).
		Scan(&c.BaseURL, &c.APIKey, &c.Model, &c.SystemPrompt, &c.AllowPrivate)
	return c, err
}

func (s *Store) SaveAIConfig(ctx context.Context, c AIConfig, key *string, trusted bool) error {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL != "" && !strings.HasPrefix(c.BaseURL, "http://") && !strings.HasPrefix(c.BaseURL, "https://") {
		return models.Invalid("адрес API должен начинаться с http:// или https://")
	}
	if len(c.BaseURL) > 300 || len(c.Model) > 200 || len(c.SystemPrompt) > 20000 {
		return models.Invalid("слишком длинное значение")
	}
	q := `UPDATE ai_config SET allow_private = CASE WHEN ? THEN 1 WHEN base_url = ? THEN allow_private ELSE 0 END,
		base_url = ?, model = ?, system_prompt = ?`
	args := []any{trusted, c.BaseURL, c.BaseURL, strings.TrimSpace(c.Model), c.SystemPrompt}
	if key != nil {
		q += `, api_key = ?`
		args = append(args, strings.TrimSpace(*key))
	}
	q += ` WHERE id = 1`
	_, err := s.DB.ExecContext(ctx, q, args...)
	return err
}

func (s *Store) AddAIMessage(ctx context.Context, m AIMessage) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_messages (role, content, tool_calls, tool_call_id, author) VALUES (?, ?, ?, ?, ?)`,
		m.Role, m.Content, m.ToolCalls, m.ToolCallID, m.Author)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AIMessages(ctx context.Context, afterID int64, limit int) ([]AIMessage, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, role, content, tool_calls, tool_call_id, author, created_at FROM (
		SELECT * FROM ai_messages WHERE id > ? ORDER BY id DESC LIMIT ?) ORDER BY id`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIMessage{}
	for rows.Next() {
		var m AIMessage
		if err := rows.Scan(&m.ID, &m.Role, &m.Content, &m.ToolCalls, &m.ToolCallID, &m.Author, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ClearAIMessages(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM ai_messages`)
	return err
}
