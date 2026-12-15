package db

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOldMessagesBecomeAChat(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	all := migrations
	added := slices.IndexFunc(all, func(m string) bool { return strings.Contains(m, "CREATE TABLE ai_chats") })
	migrations = all[:added]
	defer func() { migrations = all }()
	old, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.DB.ExecContext(ctx, `INSERT INTO ai_messages (role, content) VALUES ('user', 'старый вопрос'), ('assistant', 'старый ответ')`); err != nil {
		t.Fatal(err)
	}
	old.Close()

	migrations = all
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chats, err := s.AIChats(ctx)
	if err != nil || len(chats) != 1 || chats[0].Title != "Прежний чат" {
		t.Fatalf("chats: %v %+v", err, chats)
	}
	msgs, err := s.AIMessages(ctx, chats[0].ID, 0, 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("messages lost: %v %+v", err, msgs)
	}
	if fresh, _ := newStore(t).AIChats(ctx); len(fresh) != 0 {
		t.Fatalf("empty database got a chat: %+v", fresh)
	}
}
