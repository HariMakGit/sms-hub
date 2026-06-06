package rules

import (
	"context"
	"testing"

	"github.com/smshub/fraud-detection/internal/model"
)

// mockVelocityStore satisfies store.RuleStore for velocity tests.
type mockVelocityStore struct {
	count int64
}

func (m *mockVelocityStore) Increment(_ context.Context, _ string, _ int) (int64, error) {
	return m.count, nil
}
func (m *mockVelocityStore) IsMember(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *mockVelocityStore) AddMember(_ context.Context, _, _ string) error  { return nil }
func (m *mockVelocityStore) RemMember(_ context.Context, _, _ string) error  { return nil }
func (m *mockVelocityStore) Members(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func TestVelocityRule(t *testing.T) {
	tests := []struct {
		name      string
		count     int64
		limit     int
		wantBlock bool
	}{
		{"under limit", 999, 1000, false},
		{"at limit", 1000, 1000, false},
		{"over limit", 1001, 1000, true},
	}

	env := model.MessageEnvelope{
		TenantID:   "tenant-1",
		SourceAddr: "447700900000",
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := NewVelocityRule(&mockVelocityStore{count: tc.count}, tc.limit)
			decision, blocked := rule.Evaluate(context.Background(), env)
			if blocked != tc.wantBlock {
				t.Errorf("blocked=%v, want %v", blocked, tc.wantBlock)
			}
			if blocked {
				if decision.Action != "BLOCK" {
					t.Errorf("action=%q, want BLOCK", decision.Action)
				}
				if decision.Reason != "VELOCITY" {
					t.Errorf("reason=%q, want VELOCITY", decision.Reason)
				}
				if decision.Score != 90 {
					t.Errorf("score=%d, want 90", decision.Score)
				}
			}
		})
	}
}
