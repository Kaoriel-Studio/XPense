package ai

import (
	"testing"

	"xpense/internal/db"
)

func TestHistoryDropsBrokenTurns(t *testing.T) {
	stored := []db.AIMessage{
		{Role: "tool", Content: "orphan", ToolCallID: "x"},
		{Role: "user", Content: "first"},
		{Role: "assistant", ToolCalls: `[{"id":"a","type":"function","function":{"name":"get_overview","arguments":"{}"}}]`},
		{Role: "tool", Content: "ok", ToolCallID: "a"},
		{Role: "assistant", Content: "done"},
		{Role: "user", Content: "second"},
		{Role: "assistant", ToolCalls: `[{"id":"b","type":"function","function":{"name":"get_overview","arguments":"{}"}}]`},
		{Role: "assistant", Content: errorPrefix + "timeout"},
		{Role: "user", Content: "third"},
	}
	got := history(stored)
	roles := make([]string, 0, len(got))
	for _, m := range got {
		roles = append(roles, m.Role)
	}
	want := []string{"user", "assistant", "tool", "assistant", "user", "user"}
	if len(roles) != len(want) {
		t.Fatalf("roles = %v, want %v", roles, want)
	}
	for i := range want {
		if roles[i] != want[i] {
			t.Fatalf("roles = %v, want %v", roles, want)
		}
	}
}
