package limiter

import (
	"testing"
)

func TestAllow_UnderLimit(t *testing.T) {
	m := NewMap(10)
	for i := 0; i < 5; i++ {
		if !m.Allow("key-a") {
			t.Fatalf("call %d: expected Allow=true for TPS=10", i+1)
		}
	}
}

func TestAllow_OverLimit(t *testing.T) {
	// TPS=5 means burst=5; the 6th call should be denied.
	m := NewMap(5)
	allowed := 0
	for i := 0; i < 6; i++ {
		if m.Allow("key-b") {
			allowed++
		}
	}
	if allowed != 5 {
		t.Errorf("expected exactly 5 allowed calls with burst=5, got %d", allowed)
	}
}

func TestAllow_IsolatedKeys(t *testing.T) {
	m := NewMap(3)

	// Exhaust key "a".
	for i := 0; i < 3; i++ {
		m.Allow("a")
	}
	if m.Allow("a") {
		t.Error("key 'a' should be rate-limited after exhausting burst")
	}

	// Key "b" must be unaffected.
	if !m.Allow("b") {
		t.Error("key 'b' should still be allowed; it is independent of key 'a'")
	}
}
