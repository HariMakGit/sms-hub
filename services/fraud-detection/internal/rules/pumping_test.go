package rules

import (
	"context"
	"testing"

	"github.com/smshub/fraud-detection/internal/model"
)

// mockPumpingStore satisfies store.RuleStore for pumping tests.
type mockPumpingStore struct {
	count int64
}

func (m *mockPumpingStore) Increment(_ context.Context, _ string, _ int) (int64, error) {
	return m.count, nil
}
func (m *mockPumpingStore) IsMember(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *mockPumpingStore) AddMember(_ context.Context, _, _ string) error  { return nil }
func (m *mockPumpingStore) RemMember(_ context.Context, _, _ string) error  { return nil }
func (m *mockPumpingStore) Members(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func TestPumpingRule(t *testing.T) {
	tests := []struct {
		name      string
		count     int64
		limit     int
		wantBlock bool
	}{
		{"under limit", 499, 500, false},
		{"at limit", 500, 500, false},
		{"over limit", 501, 500, true},
	}

	env := model.MessageEnvelope{
		TenantID:        "tenant-1",
		DestinationAddr: "447700900000",
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := NewPumpingRule(&mockPumpingStore{count: tc.count}, tc.limit)
			decision, blocked := rule.Evaluate(context.Background(), env)
			if blocked != tc.wantBlock {
				t.Errorf("blocked=%v, want %v", blocked, tc.wantBlock)
			}
			if blocked {
				if decision.Action != "BLOCK" {
					t.Errorf("action=%q, want BLOCK", decision.Action)
				}
				if decision.Reason != "PUMPING" {
					t.Errorf("reason=%q, want PUMPING", decision.Reason)
				}
				if decision.Score != 70 {
					t.Errorf("score=%d, want 70", decision.Score)
				}
			}
		})
	}
}

func TestDestPrefix(t *testing.T) {
	tests := []struct {
		addr string
		n    int
		want string
	}{
		{"447700900000", 6, "447700"},
		{"+447700900000", 6, "447700"},
		{"4412", 6, ""},
		{"441234", 4, "4412"},
	}
	for _, tc := range tests {
		got := destPrefix(tc.addr, tc.n)
		if got != tc.want {
			t.Errorf("destPrefix(%q, %d) = %q, want %q", tc.addr, tc.n, got, tc.want)
		}
	}
}
