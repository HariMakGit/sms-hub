package consumer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"

	"github.com/smshub/fraud-detection/internal/metrics"
	"github.com/smshub/fraud-detection/internal/model"
	"github.com/smshub/fraud-detection/internal/publisher"
	"github.com/smshub/fraud-detection/internal/rules"
)

// Consumer reads MessageEnvelopes from Pulsar, evaluates fraud rules,
// and publishes FraudDecisions to the decisions topic.
type Consumer struct {
	consumer  pulsar.Consumer
	engine    *rules.Engine
	publisher *publisher.Publisher
	sem       chan struct{} // bounds concurrent in-flight messages
	wg        sync.WaitGroup
}

// New creates and subscribes a Pulsar consumer for the ingest topic.
func New(
	client pulsar.Client,
	topic, subscription string,
	maxConcurrency int,
	engine *rules.Engine,
	pub *publisher.Publisher,
) (*Consumer, error) {
	c, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:             topic,
		SubscriptionName:  subscription,
		Type:              pulsar.Shared,
		ReceiverQueueSize: 200,
		DLQ: &pulsar.DLQPolicy{
			MaxDeliveries:   3,
			DeadLetterTopic: topic + "-DLQ",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", topic, err)
	}

	return &Consumer{
		consumer:  c,
		engine:    engine,
		publisher: pub,
		sem:       make(chan struct{}, maxConcurrency),
	}, nil
}

// Run processes messages until ctx is cancelled, then waits for all in-flight
// workers to finish before returning.
func (c *Consumer) Run(ctx context.Context) {
	slog.Info("fraud consumer started")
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

	decision := c.engine.Evaluate(pctx, env)

	elapsed := time.Since(start).Seconds()
	metrics.EvaluationSeconds.WithLabelValues(decision.Action).Observe(elapsed)
	metrics.MessagesEvaluated.WithLabelValues(env.TenantID, decision.Action).Inc()
	if decision.Action == "BLOCK" {
		metrics.RuleTriggered.WithLabelValues(decision.Reason).Inc()
	}

	if err := c.publisher.Publish(pctx, decision); err != nil {
		slog.Error("publish failed, will retry",
			"msg_uuid", env.MessageUUID,
			"err", err,
		)
		c.consumer.Nack(msg)
		return
	}

	_ = c.consumer.Ack(msg)

	slog.Info("fraud evaluated",
		"msg_uuid", env.MessageUUID,
		"tenant", env.TenantID,
		"action", decision.Action,
		"reason", decision.Reason,
		"score", decision.Score,
	)
}
