package db

import (
	"context"
	"database/sql"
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
	ChatID     int64  `json:"chat_id"`
	Role       string `json:"role"`
	Content    string `json:"content"`
	ToolCalls  string `json:"tool_calls"`
	ToolCallID string `json:"tool_call_id"`
	Author     string `json:"author"`
	Reasoning  string `json:"-"`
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

type AIChat struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updated_at"`
	Busy      bool   `json:"busy"`
}

func (s *Store) LockAIChat(id int64) (unlock func(), err error) {
	if _, busy := s.aiRuns.LoadOrStore(id, true); busy {
		return nil, models.Conflict("помощник ещё отвечает в этом чате — дождитесь ответа")
	}
	return func() { s.aiRuns.Delete(id) }, nil
}

const chatTitleLen = 60

func (s *Store) CreateAIChat(ctx context.Context, firstMessage string) (int64, error) {
	title := []rune(strings.Join(strings.Fields(firstMessage), " "))
	if len(title) > chatTitleLen {
		title = append(title[:chatTitleLen-1], '…')
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_chats (title) VALUES (?)`, string(title))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AIChatExists(ctx context.Context, id int64) error {
	ok, err := exists(ctx, s.DB, "ai_chats", id)
	if err == nil && !ok {
		err = models.ErrNotFound
	}
	return err
}

func (s *Store) AIChats(ctx context.Context) ([]AIChat, error) {
	out := []AIChat{}
	err := eachRow(ctx, s.DB, `SELECT id, title, updated_at FROM ai_chats ORDER BY updated_at DESC, id DESC`, func(rows *sql.Rows) error {
		var c AIChat
		if err := rows.Scan(&c.ID, &c.Title, &c.UpdatedAt); err != nil {
			return err
		}
		_, c.Busy = s.aiRuns.Load(c.ID)
		out = append(out, c)
		return nil
	})
	return out, err
}

func (s *Store) DeleteAIChat(ctx context.Context, id int64) error {
	unlock, err := s.LockAIChat(id)
	if err != nil {
		return err
	}
	defer unlock()
	res, err := s.DB.ExecContext(ctx, `DELETE FROM ai_chats WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return models.ErrNotFound
	}
	return nil
}

func (s *Store) AddAIMessage(ctx context.Context, m AIMessage) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO ai_messages (chat_id, role, content, tool_calls, tool_call_id, author, reasoning) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ChatID, m.Role, m.Content, m.ToolCalls, m.ToolCallID, m.Author, m.Reasoning)
	if err != nil {
		return 0, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE ai_chats SET updated_at = strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id = ?`, m.ChatID); err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AIMessages(ctx context.Context, chatID, afterID int64, limit int) ([]AIMessage, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, chat_id, role, content, tool_calls, tool_call_id, author, reasoning, created_at FROM (
		SELECT * FROM ai_messages WHERE chat_id = ? AND id > ? ORDER BY id DESC LIMIT ?) ORDER BY id`, chatID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AIMessage{}
	for rows.Next() {
		var m AIMessage
		if err := rows.Scan(&m.ID, &m.ChatID, &m.Role, &m.Content, &m.ToolCalls, &m.ToolCallID, &m.Author, &m.Reasoning, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
