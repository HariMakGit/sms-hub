package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"

	"github.com/smshub/routing-engine/internal/config"
	"github.com/smshub/routing-engine/internal/metrics"
	"github.com/smshub/routing-engine/internal/model"
	"github.com/smshub/routing-engine/internal/publisher"
	"github.com/smshub/routing-engine/internal/router"
)

// Consumer reads MessageEnvelopes from Pulsar, routes them, and publishes
// RoutingDecisions to the outbound topic.
type Consumer struct {
	consumer  pulsar.Consumer
	router    *router.Router
	publisher *publisher.Publisher
	strategy  string
	sem       chan struct{} // bounds concurrent in-flight messages
	wg        sync.WaitGroup
}

func New(
	client pulsar.Client,
	cfg *config.Config,
	r *router.Router,
	pub *publisher.Publisher,
) (*Consumer, error) {
	c, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:             cfg.InboundTopic,
		SubscriptionName:  cfg.SubscriptionName,
		Type:              pulsar.Shared,
		ReceiverQueueSize: 200,
		DLQ: &pulsar.DLQPolicy{
			MaxDeliveries:   3,
			DeadLetterTopic: cfg.InboundTopic + "-DLQ",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", cfg.InboundTopic, err)
	}

	return &Consumer{
		consumer:  c,
		router:    r,
		publisher: pub,
		strategy:  cfg.Strategy,
		sem:       make(chan struct{}, cfg.MaxConcurrency),
	}, nil
}

// Run processes messages until ctx is cancelled, then waits for all in-flight
// workers to finish before returning.
func (c *Consumer) Run(ctx context.Context) {
	slog.Info("consumer started", "strategy", c.strategy)
	defer c.wg.Wait() // drain in-flight workers on shutdown

	for {
		msg, err := c.consumer.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				slog.Info("consumer stopping, draining in-flight messages")
				return
			}
			slog.Error("receive error", "err", err)
			time.Sleep(time.Second)
			continue
		}

		c.sem <- struct{}{} // acquire concurrency slot
		c.wg.Add(1)
		go func(m pulsar.Message) {
			defer c.wg.Done()
			defer func() { <-c.sem }()
			c.process(ctx, m)
		}(msg)
	}
}

func (c *Consumer) process(ctx context.Context, msg pulsar.Message) {
	var env model.MessageEnvelope
	if err := json.Unmarshal(msg.Payload(), &env); err != nil {
		slog.Error("malformed message, dropping", "err", err)
		_ = c.consumer.Ack(msg)
		return
	}

	start := time.Now()

	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	decision, err := c.router.Select(pctx, env, c.strategy)

	metrics.ProcessingSeconds.WithLabelValues(env.TenantID).Observe(time.Since(start).Seconds())

	if err != nil {
		if errors.Is(err, router.ErrNoRoute) {
			slog.Warn("no route — dropping message",
				"msg_uuid", env.MessageUUID,
				"dest", env.DestinationAddr,
				"tenant", env.TenantID,
			)
			metrics.NoRouteTotal.WithLabelValues(env.TenantID).Inc()
			_ = c.consumer.Ack(msg)
			return
		}
		if errors.Is(err, router.ErrAllThrottled) {
			slog.Warn("all carriers throttled, will retry",
				"msg_uuid", env.MessageUUID,
				"dest", env.DestinationAddr,
				"tenant", env.TenantID,
			)
			metrics.ThrottledTotal.WithLabelValues(env.TenantID).Inc()
			c.consumer.Nack(msg)
			return
		}
		// Unexpected error (e.g. Valkey unreachable) — retry via Pulsar.
		slog.Warn("routing error, will retry", "msg_uuid", env.MessageUUID, "err", err)
		c.consumer.Nack(msg)
		return
	}

	// Carry the session ID forward so smpp-gateway can match the DLR.
	decision.CarrierSessionID = env.CarrierSessionID

	if err := c.publisher.Publish(pctx, decision); err != nil {
		slog.Error("publish failed, will retry", "msg_uuid", env.MessageUUID, "err", err)
		metrics.PublishErrorsTotal.WithLabelValues(env.TenantID).Inc()
		c.consumer.Nack(msg)
		return
	}

	_ = c.consumer.Ack(msg)
	metrics.RoutedTotal.WithLabelValues(env.TenantID, decision.Strategy, decision.CarrierID).Inc()

	slog.Info("routed",
		"msg_uuid", env.MessageUUID,
		"dest", env.DestinationAddr,
		"carrier", decision.CarrierID,
		"route", decision.RouteID,
		"strategy", decision.Strategy,
		"cost", decision.CostPerMessage,
	)
}
