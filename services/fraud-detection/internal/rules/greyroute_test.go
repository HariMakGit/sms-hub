package rules

import (
	"context"
	"testing"

	"github.com/smshub/fraud-detection/internal/model"
)

// mockGreyStore satisfies store.RuleStore for grey-route tests.
type mockGreyStore struct {
	members map[string]bool
}

func (m *mockGreyStore) Increment(_ context.Context, _ string, _ int) (int64, error) {
	return 0, nil
}
func (m *mockGreyStore) IsMember(_ context.Context, _, member string) (bool, error) {
	return m.members[member], nil
}
func (m *mockGreyStore) AddMember(_ context.Context, _, member string) error {
	if m.members == nil {
		m.members = make(map[string]bool)
	}
	m.members[member] = true
	return nil
}
func (m *mockGreyStore) RemMember(_ context.Context, _, member string) error {
	delete(m.members, member)
	return nil
}
func (m *mockGreyStore) Members(_ context.Context, _ string) ([]string, error) {
	keys := make([]string, 0, len(m.members))
	for k := range m.members {
		keys = append(keys, k)
	}
	return keys, nil
}

func TestGreyRouteRule(t *testing.T) {
	tests := []struct {
		name      string
		members   map[string]bool
		destAddr  string
		wantBlock bool
	}{
		{
			name:      "prefix not in set",
			members:   map[string]bool{"4477": true},
			destAddr:  "441234567890",
			wantBlock: false,
		},
		{
			name:      "prefix in set",
			members:   map[string]bool{"4412": true},
			destAddr:  "441234567890",
			wantBlock: true,
		},
		{
			name:      "prefix with leading plus",
			members:   map[string]bool{"4412": true},
			destAddr:  "+441234567890",
			wantBlock: true,
		},
		{
			name:      "destination too short",
			members:   map[string]bool{"441": true},
			destAddr:  "441",
			wantBlock: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := NewGreyRouteRule(&mockGreyStore{members: tc.members})
			env := model.MessageEnvelope{
				TenantID:        "tenant-1",
				DestinationAddr: tc.destAddr,
			}
			decision, blocked := rule.Evaluate(context.Background(), env)
			if blocked != tc.wantBlock {
				t.Errorf("blocked=%v, want %v", blocked, tc.wantBlock)
			}
			if blocked {
				if decision.Action != "BLOCK" {
					t.Errorf("action=%q, want BLOCK", decision.Action)
				}
				if decision.Reason != "GREY_ROUTE" {
					t.Errorf("reason=%q, want GREY_ROUTE", decision.Reason)
				}
				if decision.Score != 80 {
					t.Errorf("score=%d, want 80", decision.Score)
				}
			}
		})
	}
}
