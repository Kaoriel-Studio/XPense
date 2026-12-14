package ai

import "testing"

func TestDenyPrivate(t *testing.T) {
	for addr, blocked := range map[string]bool{
		"127.0.0.1:80":          true,
		"10.1.2.3:443":          true,
		"192.168.0.10:11434":    true,
		"172.17.0.1:80":         true,
		"169.254.169.254:80":    true,
		"100.100.1.1:80":        true,
		"[::1]:80":              true,
		"[::ffff:127.0.0.1]:80": true,
		"[fd00::1]:80":          true,
		"0.0.0.0:80":            true,
		"1.1.1.1:443":           false,
		"[2606:4700::1111]:443": false,
	} {
		if got := denyPrivate("tcp", addr, nil) != nil; got != blocked {
			t.Errorf("%s: blocked=%v, want %v", addr, got, blocked)
		}
	}
}
