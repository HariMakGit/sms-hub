package rules

import (
	"context"
	"fmt"

	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/store"
)

const pumpingWindowSec = 3600

// PumpingRule detects SMS pumping by counting unique traffic volumes per
// destination prefix (first 6 digits) per tenant within an hourly window.
type PumpingRule struct {
	store store.RuleStore
	limit int
}

// NewPumpingRule creates a PumpingRule with the given RuleStore and limit.
func NewPumpingRule(s store.RuleStore, limit int) *PumpingRule {
	return &PumpingRule{store: s, limit: limit}
}

// Evaluate returns (BLOCK, PUMPING, 70) when the per-tenant destination-prefix
// volume exceeds the limit; otherwise returns (ALLOW, "", 0).
func (r *PumpingRule) Evaluate(ctx context.Context, env model.MessageEnvelope) (model.FraudDecision, bool) {
	prefix := destPrefix(env.DestinationAddr, 6)
	if prefix == "" {
		return model.FraudDecision{}, false
	}

	key := fmt.Sprintf("fraud:pumping:%s:%s", env.TenantID, prefix)
	count, err := r.store.Increment(ctx, key, pumpingWindowSec)
	if err != nil {
		return model.FraudDecision{}, false
	}

	if count > int64(r.limit) {
		return model.FraudDecision{
			Action: "BLOCK",
			Reason: "PUMPING",
			Score:  70,
		}, true
	}
	return model.FraudDecision{}, false
}
