package handlers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunningChatIsProtectedAndSurvivesDisconnect(t *testing.T) {
	started, release := make(chan struct{}, 1), make(chan struct{})
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		started <- struct{}{}
		<-release
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"готово"}}]}`)
	}))
	t.Cleanup(llm.Close)
	c := newServer(t, Options{})
	register(t, c, "")
	c.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL, "model": "m", "system_prompt": ""})
	_, created := c.do("POST", "/api/ai/chats", map[string]string{"title": "Первый"})
	path := fmt.Sprintf("/api/ai/chats/%.0f", created["id"])
	body := map[string]any{"chat_id": created["id"], "message": "привет"}

	ctx, hangUp := context.WithCancel(context.Background())
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		c.abandon(ctx, "/api/ai/chat", fmt.Sprintf(`{"chat_id":%.0f,"message":"привет"}`, created["id"]))
	}()
	<-started
	hangUp()
	<-gone
	if code, _ := c.do("DELETE", path, nil); code != http.StatusConflict {
		t.Errorf("running chat deleted: %d", code)
	}
	if code, _ := c.do("POST", "/api/ai/chat", body); code != http.StatusConflict {
		t.Errorf("second run started: %d", code)
	}
	close(release)

	deadline := time.Now().Add(5 * time.Second)
	for {
		var chats []map[string]any
		c.json("GET", "/api/ai/chats", nil, &chats)
		if len(chats) == 1 && chats[0]["busy"] == false {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("chat stuck: %v", chats)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var msgs []map[string]any
	c.json("GET", path+"/messages", nil, &msgs)
	if len(msgs) != 2 || msgs[1]["content"] != "готово" {
		t.Fatalf("answer lost after disconnect: %v", msgs)
	}
	if code, _ := c.do("DELETE", path, nil); code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if _, next := c.do("POST", "/api/ai/chats", map[string]string{"title": "Второй"}); next["id"] == created["id"] {
		t.Fatal("deleted chat id reused")
	}
}

func (c *client) abandon(ctx context.Context, path, body string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Error(err)
		return
	}
	if res, err := c.c.Do(req); err == nil {
		res.Body.Close()
		c.t.Error("request was not abandoned")
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("app"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := newServer(t, Options{StaticDir: dir})
	if code, _ := c.raw("GET", "/assets/old-123.js", "", nil); code != http.StatusNotFound {
		t.Fatalf("missing asset = %d", code)
	}
	if code, body := c.raw("GET", "/some/page", "", nil); code != http.StatusOK || string(body) != "app" {
		t.Fatalf("page = %d %s", code, body)
	}
}

func TestAssistantUsesTheUsersTimeZone(t *testing.T) {
	var prompts []string
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_, after, _ := strings.Cut(string(body), "Today: ")
		prompts = append(prompts, after[:10])
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"готово"}}]}`)
	}))
	t.Cleanup(llm.Close)
	c := newServer(t, Options{})
	register(t, c, "")
	c.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL, "model": "m", "system_prompt": ""})
	for _, zone := range []string{"Pacific/Kiritimati", "Etc/GMT+12", "Nowhere/Bad"} {
		if code, out := c.do("POST", "/api/ai/chat", map[string]any{"message": "привет", "tz": zone}); code != http.StatusOK {
			t.Fatalf("%s: %d %v", zone, code, out)
		}
	}
	if prompts[0] <= prompts[1] {
		t.Fatalf("dates ignore the time zone: %v", prompts)
	}
}
