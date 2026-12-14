package auth

import (
	"encoding/base32"
	"testing"
	"time"
)

func TestRFCVector(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	if got := Code(secret, time.Unix(59, 0)); got != "287082" {
		t.Fatalf("code = %s", got)
	}
	if got := Code(secret, time.Unix(1111111109, 0)); got != "081804" {
		t.Fatalf("code = %s", got)
	}
}

func TestVerifyWindow(t *testing.T) {
	s := NewSecret()
	now := time.Unix(1_800_000_000, 0)
	if _, ok := Verify(s, Code(s, now.Add(-30*time.Second)), now); !ok {
		t.Fatal("previous step must pass")
	}
	if _, ok := Verify(s, Code(s, now.Add(-90*time.Second)), now); ok {
		t.Fatal("old code must fail")
	}
	c := Code(s, now)
	if _, ok := Verify(s, c[:3]+" "+c[3:], now); !ok {
		t.Fatal("spaces must be ignored")
	}
}

func TestPhone(t *testing.T) {
	for in, want := range map[string]string{"8 (999) 123-45-67": "+79991234567", "+7 999 123 45 67": "+79991234567", "+1 415 555 0100": "+14155550100"} {
		if got, ok := NormalizePhone(in); !ok || got != want {
			t.Fatalf("%q → %q", in, got)
		}
	}
	if _, ok := NormalizePhone("123"); ok {
		t.Fatal("short number accepted")
	}
}
