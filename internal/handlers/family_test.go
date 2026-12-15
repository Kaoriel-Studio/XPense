package handlers

import (
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xpense/internal/auth"
)

func (c *client) fresh() *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		c.t.Fatal(err)
	}
	return &client{t: c.t, base: c.base, c: &http.Client{Jar: jar}, header: http.Header{}}
}

func join(t *testing.T, c *client, invite, name, phone string) {
	t.Helper()
	code, out := c.do("POST", "/api/auth/setup", map[string]string{"name": name, "phone": phone, "invite": invite})
	if code != http.StatusOK {
		t.Fatalf("setup with invite: %d %v", code, out)
	}
	secret := out["secret"].(string)
	code, out = c.do("POST", "/api/auth/setup/confirm", map[string]string{"pending_id": out["pending_id"].(string), "code": auth.Code(secret, time.Now())})
	if code != http.StatusOK || out["authenticated"] != true {
		t.Fatalf("confirm with invite: %d %v", code, out)
	}
}

func token(t *testing.T, c *client, path string) string {
	t.Helper()
	code, out := c.do("POST", path, nil)
	if code != http.StatusOK || out["token"] == nil {
		t.Fatalf("%s: %d %v", path, code, out)
	}
	return out["token"].(string)
}

func incomeTitles(c *client, budget string) []string {
	c.header.Set("X-Budget", budget)
	defer c.header.Del("X-Budget")
	var incs []map[string]any
	if code := c.json("GET", "/api/incomes", nil, &incs); code != http.StatusOK {
		c.t.Fatalf("incomes in %s: %d", budget, code)
	}
	titles := make([]string, 0, len(incs))
	for _, i := range incs {
		titles = append(titles, i["title"].(string))
	}
	return titles
}

func addIncome(c *client, budget, title string) {
	c.header.Set("X-Budget", budget)
	defer c.header.Del("X-Budget")
	if code, out := c.do("POST", "/api/incomes", map[string]any{"title": title, "amount": 1000, "date": "2026-12-01"}); code != http.StatusCreated && code != http.StatusOK {
		c.t.Fatalf("add income %s: %d %v", title, code, out)
	}
}

func TestUsersAndFamilies(t *testing.T) {
	admin := newServer(t, Options{SetupToken: "tok"})
	register(t, admin, "tok")
	addIncome(admin, "personal", "зарплата админа")

	wife := admin.fresh()
	if code, _ := wife.do("POST", "/api/auth/setup", map[string]string{"name": "Аня", "phone": "+79990000001", "setup_token": "tok"}); code != http.StatusConflict {
		t.Fatal("second admin setup allowed")
	}
	if code, _ := wife.do("POST", "/api/auth/setup", map[string]string{"name": "Аня", "phone": "+79990000001", "invite": "nope"}); code != http.StatusBadRequest {
		t.Fatal("fake invite accepted")
	}
	invite := token(t, admin, "/api/admin/invites")
	if code, out := wife.do("GET", "/api/auth/invite/"+invite, nil); code != http.StatusOK || out["kind"] != "register" {
		t.Fatalf("invite info: %d %v", code, out)
	}
	join(t, wife, invite, "Аня", "+79990000001")
	if code, _ := admin.fresh().do("POST", "/api/auth/setup", map[string]string{"name": "Ещё", "phone": "+79990000009", "invite": invite}); code != http.StatusBadRequest {
		t.Fatal("register invite reused")
	}

	if got := incomeTitles(wife, "personal"); len(got) != 0 {
		t.Fatalf("personal budgets are shared: %v", got)
	}
	addIncome(wife, "personal", "зарплата Ани")
	if got := incomeTitles(admin, "personal"); len(got) != 1 || got[0] != "зарплата админа" {
		t.Fatalf("admin sees %v", got)
	}

	for _, path := range []string{"/api/admin/users", "/api/admin/update"} {
		if code, _ := wife.do("GET", path, nil); code != http.StatusForbidden {
			t.Fatalf("%s open to non-admin: %d", path, code)
		}
	}
	if code, _ := wife.do("POST", "/api/admin/update/apply", nil); code != http.StatusForbidden {
		t.Fatal("non-admin can update")
	}

	wife.header.Set("X-Budget", "family")
	if code, _ := wife.do("GET", "/api/summary", nil); code != http.StatusForbidden {
		t.Fatal("family budget without a family")
	}
	wife.header.Del("X-Budget")
	if code, out := wife.do("POST", "/api/family", map[string]string{"name": "Ивановы"}); code != http.StatusOK {
		t.Fatalf("create family: %d %v", code, out)
	}
	famInvite := token(t, wife, "/api/family/invite")
	if code, out := admin.do("POST", "/api/family/join", map[string]string{"invite": famInvite}); code != http.StatusOK {
		t.Fatalf("join family: %d %v", code, out)
	}
	son := admin.fresh()
	join(t, son, famInvite, "Петя", "+79990000002")

	addIncome(wife, "family", "общий бюджет")
	for _, c := range []*client{admin, wife, son} {
		if got := incomeTitles(c, "family"); len(got) != 1 || got[0] != "общий бюджет" {
			t.Fatalf("family budget not shared: %v", got)
		}
	}
	var st statusView
	son.json("GET", "/api/auth/status", nil, &st)
	if st.Family == nil || len(st.Family.Members) != 3 || st.Family.Role != "member" || st.User.IsAdmin {
		t.Fatalf("son status: %+v", st)
	}

	if code, _ := son.do("DELETE", "/api/family/members/1", nil); code != http.StatusBadRequest {
		t.Fatal("member removed someone")
	}
	if code, _ := wife.do("DELETE", "/api/family/members/3", nil); code != http.StatusOK {
		t.Fatal("owner could not remove member")
	}
	son.header.Set("X-Budget", "family")
	if code, _ := son.do("GET", "/api/incomes", nil); code != http.StatusForbidden {
		t.Fatal("removed member still sees family budget")
	}
	son.header.Del("X-Budget")

	if code, _ := wife.do("POST", "/api/family/leave", nil); code != http.StatusNoContent {
		t.Fatal("owner could not leave")
	}
	admin.json("GET", "/api/auth/status", nil, &st)
	if st.Family == nil || st.Family.Role != "owner" {
		t.Fatalf("ownership not passed on: %+v", st.Family)
	}
	if got := incomeTitles(admin, "family"); len(got) != 1 {
		t.Fatal("family data lost when owner left")
	}

	resetLink := token(t, admin, "/api/admin/users/2/reset")
	if code, _ := wife.do("GET", "/api/summary", nil); code != http.StatusUnauthorized {
		t.Fatal("reset did not end sessions")
	}
	join(t, wife, resetLink, "", "+79990000011")
	if got := incomeTitles(wife, "personal"); len(got) != 1 || got[0] != "зарплата Ани" {
		t.Fatalf("data lost on reset: %v", got)
	}

	if code, _ := admin.do("DELETE", "/api/admin/users/1", nil); code != http.StatusBadRequest {
		t.Fatal("admin deleted himself")
	}
	if code, _ := admin.do("DELETE", "/api/admin/users/3", nil); code != http.StatusNoContent {
		t.Fatal("delete user failed")
	}
	var users []map[string]any
	admin.json("GET", "/api/admin/users", nil, &users)
	if len(users) != 2 {
		t.Fatalf("users: %v", users)
	}
}

func TestFamilyChatKnowsAuthor(t *testing.T) {
	llm := fakeLLM(t)
	admin := newServer(t, Options{})
	register(t, admin, "")
	if code, _ := admin.do("PUT", "/api/me", map[string]string{"name": "Рома"}); code != http.StatusOK {
		t.Fatal("rename failed")
	}
	if code, _ := admin.do("POST", "/api/family", map[string]string{"name": "Мы"}); code != http.StatusOK {
		t.Fatal("create family failed")
	}
	admin.header.Set("X-Budget", "family")
	if code, _ := admin.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL + "/v1", "model": "m", "system_prompt": ""}); code != http.StatusOK {
		t.Fatal("config failed")
	}
	code, out := admin.do("POST", "/api/ai/chat", map[string]string{"message": "привет"})
	if code != http.StatusOK {
		t.Fatalf("chat: %d %v", code, out)
	}
	var msgs []map[string]any
	admin.json("GET", fmt.Sprintf("/api/ai/chats/%.0f/messages", out["chat_id"]), nil, &msgs)
	if len(msgs) == 0 || msgs[0]["author"] != "Рома" {
		t.Fatalf("author not stored: %v", msgs)
	}
}

func TestNonAdminCannotReachPrivateNetwork(t *testing.T) {
	llm := fakeLLM(t)
	admin := newServer(t, Options{})
	register(t, admin, "")
	user := admin.fresh()
	join(t, user, token(t, admin, "/api/admin/invites"), "Гость", "+79990000003")
	if code, _ := user.do("PUT", "/api/ai/config", map[string]any{"base_url": llm.URL + "/v1", "model": "m", "system_prompt": ""}); code != http.StatusOK {
		t.Fatal("config failed")
	}
	code, out := user.do("POST", "/api/ai/test", nil)
	if code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "внутренней сети") {
		t.Fatalf("private address reachable: %d %v", code, out)
	}
}

func TestDeletedUserBudgetIsArchived(t *testing.T) {
	dir := t.TempDir()
	admin := newServer(t, Options{BackupDir: dir})
	register(t, admin, "")
	user := admin.fresh()
	join(t, user, token(t, admin, "/api/admin/invites"), "Гость", "+79990000004")
	addIncome(user, "personal", "x")
	if code, _ := admin.do("DELETE", "/api/admin/users/2", nil); code != http.StatusNoContent {
		t.Fatal("delete failed")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "deleted", "user-2-*.db"))
	if len(files) != 1 {
		t.Fatalf("archive missing: %v", files)
	}
	if info, err := os.Stat(files[0]); err != nil || info.Size() == 0 {
		t.Fatal("empty archive")
	}
}
