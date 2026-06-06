package rules

import (
	"context"
	"time"

	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/store"
)

// Engine runs all fraud rules in priority order.
// The first BLOCK result wins; if all rules pass the message is ALLOWed.
type Engine struct {
	store         store.RuleStore
	velocityLimit int
	pumpingLimit  int
}

// NewEngine creates an Engine backed by the given RuleStore.
func NewEngine(s store.RuleStore, velocityLimit, pumpingLimit int) *Engine {
	return &Engine{
		store:         s,
		velocityLimit: velocityLimit,
		pumpingLimit:  pumpingLimit,
	}
}

// Evaluate runs all three rules (velocity → grey-route → pumping) and returns
// the first BLOCK decision, or an ALLOW decision if all rules pass.
func (e *Engine) Evaluate(ctx context.Context, env model.MessageEnvelope) model.FraudDecision {
	base := model.FraudDecision{
		MessageUUID: env.MessageUUID,
		TenantID:    env.TenantID,
		SourceAddr:  env.SourceAddr,
		DestAddr:    env.DestinationAddr,
		DecidedAtMs: time.Now().UnixMilli(),
	}

	// Rule 1: Velocity
	velocity := NewVelocityRule(e.store, e.velocityLimit)
	if d, blocked := velocity.Evaluate(ctx, env); blocked {
		base.Action = d.Action
		base.Reason = d.Reason
		base.Score = d.Score
		return base
	}

	// Rule 2: Grey Route
	greyRoute := NewGreyRouteRule(e.store)
	if d, blocked := greyRoute.Evaluate(ctx, env); blocked {
		base.Action = d.Action
		base.Reason = d.Reason
		base.Score = d.Score
		return base
	}

	// Rule 3: SMS Pumping
	pumping := NewPumpingRule(e.store, e.pumpingLimit)
	if d, blocked := pumping.Evaluate(ctx, env); blocked {
		base.Action = d.Action
		base.Reason = d.Reason
		base.Score = d.Score
		return base
	}

	// All rules passed
	base.Action = "ALLOW"
	base.Reason = ""
	base.Score = 0
	return base
}
