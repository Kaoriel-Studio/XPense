package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xpense/internal/ai"
	"xpense/internal/auth"
	"xpense/internal/db"
)

type client struct {
	t      *testing.T
	base   string
	c      *http.Client
	header http.Header
}

func (c *client) raw(method, path, contentType string, body io.Reader) (int, []byte) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range c.header {
		req.Header[k] = v
	}
	res, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return res.StatusCode, data
}

func (c *client) json(method, path string, body, out any) int {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	code, data := c.raw(method, path, "application/json", rd)
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, data)
		}
	}
	return code
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var out map[string]any
	return c.json(method, path, body, &out), out
}

func newServer(t *testing.T, opt Options) *client {
	store, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := httptest.NewServer(NewRouter(db.NewBudgets(store, filepath.Join(t.TempDir(), "budgets")), opt))
	t.Cleanup(srv.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, base: srv.URL, c: &http.Client{Jar: jar}, header: http.Header{}}
}

func register(t *testing.T, c *client, token string) string {
	code, out := c.do("POST", "/api/auth/setup", map[string]string{"phone": "8 999 123-45-67", "setup_token": token})
	if code != http.StatusOK {
		t.Fatalf("setup: %d %v", code, out)
	}
	secret := out["secret"].(string)
	if !strings.HasPrefix(out["qr"].(string), "data:image/png;base64,") {
		t.Fatal("no QR")
	}
	code, out = c.do("POST", "/api/auth/setup/confirm", map[string]string{"pending_id": out["pending_id"].(string), "code": auth.Code(secret, time.Now())})
	if code != http.StatusOK || out["phone"] != "+79991234567" {
		t.Fatalf("confirm: %d %v", code, out)
	}
	return secret
}

func TestAuthFlow(t *testing.T) {
	c := newServer(t, Options{SetupToken: "tok"})
	if code, _ := c.do("GET", "/api/summary", nil); code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated summary = %d", code)
	}
	if code, _ := c.do("POST", "/api/auth/setup", map[string]string{"phone": "+79991234567", "setup_token": "bad"}); code != http.StatusBadRequest {
		t.Fatal("wrong setup token accepted")
	}
	secret := register(t, c, "tok")
	if code, _ := c.do("GET", "/api/summary", nil); code != http.StatusOK {
		t.Fatal("session not working after setup")
	}
	if code, _ := c.do("POST", "/api/auth/setup", map[string]string{"phone": "+71112223344", "setup_token": "tok"}); code != http.StatusConflict {
		t.Fatal("second setup allowed")
	}
	if code, _ := c.do("POST", "/api/auth/logout", nil); code != http.StatusNoContent {
		t.Fatalf("logout = %d", code)
	}
	if code, _ := c.do("GET", "/api/summary", nil); code != http.StatusUnauthorized {
		t.Fatal("logout did not end session")
	}
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": "+7 999 123 45 67", "code": auth.Code(secret, time.Now())}); code != http.StatusUnauthorized {
		t.Fatal("replayed code accepted")
	}
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": "+7 999 123 45 67", "code": auth.Code(secret, time.Now().Add(30*time.Second))}); code != http.StatusOK {
		t.Fatal("next code rejected")
	}
	if code, out := c.do("GET", "/api/auth/status", nil); code != http.StatusOK || out["authenticated"] != true {
		t.Fatalf("status %v", out)
	}
}

func TestLoginRateLimit(t *testing.T) {
	c := newServer(t, Options{})
	register(t, c, "")
	c.do("POST", "/api/auth/logout", nil)
	for i := 0; i < failsPerIP; i++ {
		c.do("POST", "/api/auth/login", map[string]string{"phone": "+79991234567", "code": "000000"})
	}
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": "+79991234567", "code": "000000"}); code != http.StatusTooManyRequests {
		t.Fatalf("no lockout, got %d", code)
	}
}

func TestProxyHeadersCannotDodgeRateLimit(t *testing.T) {
	c := newServer(t, Options{TrustProxy: true})
	register(t, c, "")
	c.do("POST", "/api/auth/logout", nil)
	for i := 0; i <= failsPerIP; i++ {
		c.header.Set("X-Forwarded-For", fmt.Sprintf("203.0.113.%d, 198.51.100.7", i+1))
		c.header.Set("X-Real-IP", fmt.Sprintf("192.0.2.%d", i+1))
		code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": "+79991234567", "code": "000000"})
		if i == failsPerIP && code != http.StatusTooManyRequests {
			t.Fatalf("spoofed client IPs dodged the limit: %d", code)
		}
	}
	c.header.Set("X-Forwarded-For", "198.51.100.8")
	if code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": "+79991234567", "code": "000000"}); code != http.StatusUnauthorized {
		t.Fatalf("another real client was locked out: %d", code)
	}
}

func TestForwardedIP(t *testing.T) {
	cases := []struct {
		xff, real, want string
	}{
		{"1.1.1.1, 10.0.0.2", "", "10.0.0.2"},
		{"", "10.0.0.3", "10.0.0.3"},
		{"garbage", "10.0.0.4", "10.0.0.4"},
		{"", "", ""},
	}
	for _, tc := range cases {
		h := http.Header{}
		if tc.xff != "" {
			h.Set("X-Forwarded-For", tc.xff)
		}
		if tc.real != "" {
			h.Set("X-Real-IP", tc.real)
		}
		if got := forwardedIP(h); got != tc.want {
			t.Errorf("forwardedIP(%q, %q) = %q, want %q", tc.xff, tc.real, got, tc.want)
		}
	}
}

func TestSettings(t *testing.T) {
	c := newServer(t, Options{})
	register(t, c, "")
	for _, bad := range []map[string]string{{"currency": "rub"}, {"currency": "RUBL"}, {"xp_unit": "0"}, {"xp_unit": "01"}, {"theme": "x"}} {
		if code, _ := c.do("PUT", "/api/settings", bad); code != http.StatusBadRequest {
			t.Fatalf("accepted %v", bad)
		}
	}
	if code, _ := c.do("PUT", "/api/settings", map[string]string{"currency": "KZT", "xp_unit": ""}); code != http.StatusOK {
		t.Fatal("valid settings refused")
	}
	var sum struct {
		Profile struct {
			XPUnit     int64 `json:"xp_unit"`
			XPUnitAuto int64 `json:"xp_unit_auto"`
		} `json:"profile"`
	}
	c.json("GET", "/api/summary", nil, &sum)
	if sum.Profile.XPUnit != 500 || sum.Profile.XPUnitAuto != 500 {
		t.Fatalf("auto unit: %+v", sum.Profile)
	}
	c.do("PUT", "/api/settings", map[string]string{"xp_unit": "42"})
	c.json("GET", "/api/summary", nil, &sum)
	if sum.Profile.XPUnit != 42 || sum.Profile.XPUnitAuto != 500 {
		t.Fatalf("custom unit: %+v", sum.Profile)
	}
}

func TestBackupRoundTrip(t *testing.T) {
	c := newServer(t, Options{})
	register(t, c, "")
	c.do("POST", "/api/incomes", map[string]any{"title": "ЗП", "amount": 100000, "date": "2026-12-14", "note": ""})
	code, data := c.raw("GET", "/api/backup", "", nil)
	if code != http.StatusOK {
		t.Fatalf("export: %d", code)
	}

	d := newServer(t, Options{})
	register(t, d, "")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "x.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	if code, body := d.raw("POST", "/api/backup", mw.FormDataContentType(), &buf); code != http.StatusOK {
		t.Fatalf("import: %d %s", code, body)
	}
	var incs []map[string]any
	d.json("GET", "/api/incomes", nil, &incs)
	if len(incs) != 1 || incs[0]["title"] != "ЗП" {
		t.Fatalf("after import: %v", incs)
	}
	if code, _ := d.do("GET", "/api/summary", nil); code != http.StatusOK {
		t.Fatal("import broke the session")
	}
}

func fakeLLM(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer sk-test" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []any `json:"tools"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		last := req.Messages[len(req.Messages)-1]
		var msg map[string]any
		switch {
		case strings.Contains(req.Messages[0].Content, "PIRATE"):
			msg = map[string]any{"role": "assistant", "content": "arr"}
		case last.Role == "user" && len(req.Tools) > 0:
			msg = map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{
				"id": "call_1", "type": "function",
				"function": map[string]any{"name": "create_income", "arguments": `{"title":"ЗП","amount":1000.5,"date":"2026-12-28"}`},
			}}}
		default:
			msg = map[string]any{"role": "assistant", "content": "Готово: добавил ЗП. " + last.Content[:min(20, len(last.Content))]}
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": msg}}}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAIChat(t *testing.T) {
	llm := fakeLLM(t)
	c := newServer(t, Options{})
	register(t, c, "")
	if code, _ := c.do("POST", "/api/ai/chat", map[string]string{"message": "привет"}); code != http.StatusBadRequest {
		t.Fatal("unconfigured assistant must refuse")
	}
	code, cfg := c.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL + "/v1/", "model": "m", "system_prompt": "", "api_key": "sk-test"})
	if code != http.StatusOK || cfg["has_key"] != true || cfg["key_hint"] != "…test" {
		t.Fatalf("config: %d %v", code, cfg)
	}
	if _, ok := cfg["api_key"]; ok {
		t.Fatal("key leaked")
	}
	if cfg["system_prompt"] != ai.DefaultSystemPrompt || cfg["custom_prompt"] != false {
		t.Fatalf("default prompt not reported: %v", cfg["custom_prompt"])
	}
	code, out := c.do("POST", "/api/ai/chat", map[string]string{"message": "добавь зарплату"})
	if code != http.StatusOK || out["changed"] != true {
		t.Fatalf("chat: %d %v", code, out)
	}
	if msgs := out["messages"].([]any); len(msgs) != 4 {
		t.Fatalf("messages: %v", msgs)
	}
	var incs []map[string]any
	c.json("GET", "/api/incomes", nil, &incs)
	if len(incs) != 1 || incs[0]["amount"].(float64) != 100050 {
		t.Fatalf("tool did not create income: %v", incs)
	}
	first := out["chat_id"].(float64)
	if code, out := c.do("POST", "/api/ai/chat", map[string]any{"message": "новый разговор"}); code != http.StatusOK || out["chat_id"] == first {
		t.Fatalf("second chat: %d %v", code, out)
	}
	var chats, msgs []map[string]any
	c.json("GET", "/api/ai/chats", nil, &chats)
	if len(chats) != 2 || chats[1]["title"] != "добавь зарплату" {
		t.Fatalf("chats: %v", chats)
	}
	path := fmt.Sprintf("/api/ai/chats/%.0f", first)
	if c.json("GET", path+"/messages", nil, &msgs); len(msgs) != 4 {
		t.Fatalf("history mixed between chats: %v", msgs)
	}
	if code, _ := c.do("DELETE", path, nil); code != http.StatusNoContent {
		t.Fatalf("delete chat = %d", code)
	}
	if code, _ := c.do("POST", "/api/ai/chat", map[string]any{"chat_id": first, "message": "hi"}); code != http.StatusNotFound {
		t.Fatalf("deleted chat accepted: %d", code)
	}
}

func TestAIPromptIsEditable(t *testing.T) {
	llm := fakeLLM(t)
	c := newServer(t, Options{})
	register(t, c, "")
	_, cfg := c.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL + "/v1", "model": "m", "system_prompt": "You are a PIRATE.", "api_key": "sk-test"})
	if cfg["custom_prompt"] != true || cfg["system_prompt"] != "You are a PIRATE." {
		t.Fatalf("custom prompt not saved: %v", cfg)
	}
	if code, out := c.do("POST", "/api/ai/chat", map[string]string{"message": "hi"}); code != http.StatusOK || !strings.Contains(fmt.Sprint(out["messages"]), "arr") {
		t.Fatalf("custom prompt not used: %d %v", code, out)
	}
	_, cfg = c.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL + "/v1", "model": "m", "system_prompt": "  " + ai.DefaultSystemPrompt + "\n"})
	if cfg["custom_prompt"] != false {
		t.Fatal("saving the default text must not pin a custom prompt")
	}
}

func TestGoalSpendingEndpoints(t *testing.T) {
	c := newServer(t, Options{})
	register(t, c, "")
	call := func(want int, method, path string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, body)
		if code != want {
			t.Fatalf("%s %s: %d %v", method, path, code, out)
		}
		return out
	}
	inc := call(201, "POST", "/api/incomes", map[string]any{"title": "ЗП", "amount": 1000, "date": "2026-12-14"})
	goal := call(201, "POST", "/api/savings/goals", map[string]any{"name": "Копилка", "initial_balance": 1000})
	goalPath := fmt.Sprintf("/api/savings/goals/%.0f", goal["id"])
	call(201, "POST", goalPath+"/to-income", map[string]any{"income_id": inc["id"], "new_envelope": "MacBook", "paid": true, "category_id": 1, "amount": 300, "date": "2026-12-27", "note": ""})
	call(400, "POST", goalPath+"/to-income", map[string]any{"income_id": inc["id"], "paid": true, "amount": 300, "date": "2026-12-27"})
	tx := call(201, "POST", goalPath+"/transactions", map[string]any{"kind": "withdrawal", "amount": 200, "date": "2026-12-27"})
	link := fmt.Sprintf("/api/savings/transactions/%.0f/link", tx["id"])
	call(200, "POST", link, map[string]any{"income_id": inc["id"], "title": "Чехол", "category_id": nil})
	call(409, "POST", link, map[string]any{"income_id": inc["id"], "title": "Чехол"})
	after := call(200, "GET", fmt.Sprintf("/api/incomes/%.0f", inc["id"]), nil)
	if after["spent"] != 500.0 || after["topup"] != 500.0 || after["amount"] != 1000.0 || after["remaining"] != 1000.0 {
		t.Fatalf("income = %v", after)
	}
}
