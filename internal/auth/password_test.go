package auth

import "testing"

func TestPasswordHash(t *testing.T) {
	a, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	b, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("hashes are not salted")
	}
	if !CheckPassword(a, "correct horse") {
		t.Fatal("right password rejected")
	}
	for _, bad := range []struct{ hash, password string }{{a, "wrong horse"}, {a, ""}, {"", ""}, {"junk", "junk"}} {
		if CheckPassword(bad.hash, bad.password) {
			t.Fatalf("accepted %q for %q", bad.password, bad.hash)
		}
	}
}
