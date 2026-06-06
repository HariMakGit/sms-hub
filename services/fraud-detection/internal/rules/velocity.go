package rules

import (
	"context"
	"fmt"

	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/store"
)

const velocityWindowSec = 60

// VelocityRule blocks sources that exceed a per-tenant message rate within a rolling window.
type VelocityRule struct {
	store store.RuleStore
	limit int
}

// NewVelocityRule creates a VelocityRule with the given RuleStore and limit.
func NewVelocityRule(s store.RuleStore, limit int) *VelocityRule {
	return &VelocityRule{store: s, limit: limit}
}

// Evaluate returns (BLOCK, VELOCITY, 90) when the counter exceeds the limit;
// otherwise returns (ALLOW, "", 0).
func (r *VelocityRule) Evaluate(ctx context.Context, env model.MessageEnvelope) (model.FraudDecision, bool) {
	key := fmt.Sprintf("fraud:velocity:%s:%s", env.TenantID, env.SourceAddr)
	count, err := r.store.Increment(ctx, key, velocityWindowSec)
	if err != nil {
		// On store error, allow the message through to avoid blocking all traffic.
		return model.FraudDecision{}, false
	}
	if count > int64(r.limit) {
		return model.FraudDecision{
			Action: "BLOCK",
			Reason: "VELOCITY",
			Score:  90,
		}, true
	}
	return model.FraudDecision{}, false
}
