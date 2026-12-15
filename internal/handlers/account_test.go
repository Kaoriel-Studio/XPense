package handlers

import (
	"net/http"
	"testing"
	"time"

	"xpense/internal/auth"
)

const testPhone = "+79991234567"

func (c *client) login(field, value string) int {
	c.t.Helper()
	code, _ := c.do("POST", "/api/auth/login", map[string]string{"phone": testPhone, field: value})
	return code
}

func TestPasswordRegistrationAndTOTP(t *testing.T) {
	c := newServer(t, Options{SetupToken: "tok"})
	setup := map[string]string{"name": "Рома", "phone": testPhone, "setup_token": "tok", "password": "short"}
	if code, _ := c.do("POST", "/api/auth/setup", setup); code != http.StatusBadRequest {
		t.Fatal("short password accepted")
	}
	setup["password"] = "password-one"
	code, out := c.do("POST", "/api/auth/setup", setup)
	if code != http.StatusOK || out["authenticated"] != true || out["setup_required"] != false {
		t.Fatalf("setup: %d %v", code, out)
	}
	c.do("POST", "/api/auth/logout", nil)
	if code := c.login("password", "password-two"); code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d", code)
	}
	if code := c.login("code", "000000"); code != http.StatusUnauthorized {
		t.Fatalf("code without authenticator = %d", code)
	}
	if code := c.login("password", "password-one"); code != http.StatusOK {
		t.Fatalf("login = %d", code)
	}

	if code, _ := c.do("POST", "/api/me/totp", map[string]string{"password": "password-two"}); code != http.StatusBadRequest {
		t.Fatal("authenticator offered without proof")
	}
	code, out = c.do("POST", "/api/me/totp", map[string]string{"password": "password-one"})
	if code != http.StatusOK {
		t.Fatalf("totp start: %d %v", code, out)
	}
	secret := out["secret"].(string)
	confirm := map[string]string{"pending_id": out["pending_id"].(string), "code": auth.Code(secret, time.Now())}
	if code, _ := c.do("POST", "/api/auth/setup/confirm", confirm); code != http.StatusBadRequest {
		t.Fatal("account pending accepted by registration")
	}
	if code, out := c.do("POST", "/api/me/totp/confirm", confirm); code != http.StatusOK {
		t.Fatalf("totp confirm: %d %v", code, out)
	}
	c.do("POST", "/api/auth/logout", nil)
	if code := c.login("code", auth.Code(secret, time.Now().Add(30*time.Second))); code != http.StatusOK {
		t.Fatalf("code login = %d", code)
	}

	other := c.fresh()
	if code := other.login("password", "password-one"); code != http.StatusOK {
		t.Fatalf("password login with authenticator = %d", code)
	}
	if code, out := c.do("PUT", "/api/me/password", map[string]string{"password": "password-one", "new_password": "password-new"}); code != http.StatusOK {
		t.Fatalf("change password: %d %v", code, out)
	}
	if code, _ := other.do("GET", "/api/summary", nil); code != http.StatusUnauthorized {
		t.Fatal("other session survived password change")
	}
	if code, _ := c.do("GET", "/api/summary", nil); code != http.StatusOK {
		t.Fatal("own session dropped")
	}
	if code, out := c.do("DELETE", "/api/me/totp", map[string]string{"password": "password-new"}); code != http.StatusOK {
		t.Fatalf("disable: %d %v", code, out)
	}
}

func TestAuthenticatorOnlyUserCanAddPassword(t *testing.T) {
	c := newServer(t, Options{})
	secret := register(t, c, "")
	if code, _ := c.do("DELETE", "/api/me/totp", map[string]string{"password": "whatever-pass"}); code != http.StatusBadRequest {
		t.Fatal("last login method removed")
	}
	if code, _ := c.do("PUT", "/api/me/password", map[string]string{"new_password": "password-one"}); code != http.StatusBadRequest {
		t.Fatal("password set without proof")
	}
	body := map[string]string{"code": auth.Code(secret, time.Now().Add(30*time.Second)), "new_password": "password-one"}
	if code, out := c.do("PUT", "/api/me/password", body); code != http.StatusOK {
		t.Fatalf("set password: %d %v", code, out)
	}
	c.do("POST", "/api/auth/logout", nil)
	if code := c.login("password", "password-one"); code != http.StatusOK {
		t.Fatalf("login = %d", code)
	}
}
