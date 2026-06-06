package rules

import (
	"context"

	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/store"
)

const greyRouteSetKey = "fraud:grey_routes"

// GreyRouteRule blocks messages destined for known grey-route prefixes.
// The prefix used for matching is the first 4 digits of the destination address.
type GreyRouteRule struct {
	store store.RuleStore
}

// NewGreyRouteRule creates a GreyRouteRule backed by the given RuleStore.
func NewGreyRouteRule(s store.RuleStore) *GreyRouteRule {
	return &GreyRouteRule{store: s}
}

// Evaluate returns (BLOCK, GREY_ROUTE, 80) when the destination 4-digit prefix
// is in the grey-route set; otherwise returns (ALLOW, "", 0).
func (r *GreyRouteRule) Evaluate(ctx context.Context, env model.MessageEnvelope) (model.FraudDecision, bool) {
	prefix := destPrefix(env.DestinationAddr, 4)
	if prefix == "" {
		return model.FraudDecision{}, false
	}

	ok, err := r.store.IsMember(ctx, greyRouteSetKey, prefix)
	if err != nil || !ok {
		return model.FraudDecision{}, false
	}

	return model.FraudDecision{
		Action: "BLOCK",
		Reason: "GREY_ROUTE",
		Score:  80,
	}, true
}

// destPrefix returns the first n digits of addr, stripping any leading '+'.
// Returns "" if addr has fewer than n digits.
func destPrefix(addr string, n int) string {
	digits := make([]byte, 0, n)
	for i := 0; i < len(addr) && len(digits) < n; i++ {
		c := addr[i]
		if c == '+' && i == 0 {
			continue
		}
		if c >= '0' && c <= '9' {
			digits = append(digits, c)
		}
	}
	if len(digits) < n {
		return ""
	}
	return string(digits)
}
