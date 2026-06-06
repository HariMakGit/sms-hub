package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/smshub/carrier-firewall/internal/metrics"
	"github.com/smshub/carrier-firewall/internal/model"
	"github.com/smshub/carrier-firewall/internal/publisher"
	"github.com/smshub/carrier-firewall/internal/rules"
)

type Consumer struct {
	consumer pulsar.Consumer
	engine   *rules.Engine
	pub      *publisher.Publisher
	sem      chan struct{}
	wg       sync.WaitGroup
}

func New(client pulsar.Client, topic, sub string, maxConcurrency int, engine *rules.Engine, pub *publisher.Publisher) (*Consumer, error) {
	c, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:            topic,
		SubscriptionName: sub,
		Type:             pulsar.Shared,
		DLQ: &pulsar.DLQPolicy{
			MaxDeliveries:   3,
			DeadLetterTopic: topic + "-dlq",
		},
	})
	if err != nil {
		return nil, err
	}
	return &Consumer{
		consumer: c,
		engine:   engine,
		pub:      pub,
		sem:      make(chan struct{}, maxConcurrency),
	}, nil
}

func (c *Consumer) Run(ctx context.Context) {
	defer c.wg.Wait()
	for {
		msg, err := c.consumer.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("carrier-firewall: receive error", "err", err)
			time.Sleep(time.Second)
			continue
		}
		c.sem <- struct{}{}
		c.wg.Add(1)
		go func(m pulsar.Message) {
			defer func() {
				<-c.sem
				c.wg.Done()
			}()
			c.process(ctx, m)
		}(msg)
	}
}

func (c *Consumer) process(ctx context.Context, msg pulsar.Message) {
	start := time.Now()
	var env model.MessageEnvelope
	if err := json.Unmarshal(msg.Payload(), &env); err != nil {
		slog.Error("carrier-firewall: unmarshal error", "err", err)
		c.consumer.Ack(msg)
		return
	}

	action, reason := c.engine.Evaluate(env)
	elapsed := time.Since(start).Seconds()
	metrics.MessagesEvaluatedTotal.WithLabelValues(env.TenantID, action).Inc()
	metrics.ProcessingSeconds.WithLabelValues(action).Observe(elapsed)

	if action == "BLOCK" {
		ruleType := reason
		if idx := strings.Index(reason, ":"); idx > 0 {
			ruleType = reason[:idx]
		}
		metrics.RuleMatchTotal.WithLabelValues(ruleType).Inc()
		slog.Info("carrier-firewall: blocked", "uuid", env.MessageUUID, "reason", reason, "protocol", env.Protocol)
		c.consumer.Ack(msg)
		return
	}

	if err := c.pub.Publish(ctx, env); err != nil {
		slog.Error("carrier-firewall: publish error", "err", err)
		c.consumer.Nack(msg)
		return
	}
	c.consumer.Ack(msg)
}
