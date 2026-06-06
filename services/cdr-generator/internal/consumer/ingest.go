package consumer

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/smshub/cdr-generator/internal/config"
	"github.com/smshub/cdr-generator/internal/metrics"
	"github.com/smshub/cdr-generator/internal/model"
	"github.com/smshub/cdr-generator/internal/store"
)

type IngestConsumer struct {
	consumer pulsar.Consumer
	store    *store.Store
	sem      chan struct{}
	wg       sync.WaitGroup
}

func NewIngest(client pulsar.Client, cfg *config.Config, st *store.Store) (*IngestConsumer, error) {
	c, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:            cfg.IngestTopic,
		SubscriptionName: cfg.IngestSub,
		Type:             pulsar.Shared,
		DLQ: &pulsar.DLQPolicy{
			MaxDeliveries:   3,
			DeadLetterTopic: cfg.IngestTopic + "-cdr-DLQ",
		},
	})
	if err != nil {
		return nil, err
	}
	return &IngestConsumer{
		consumer: c,
		store:    st,
		sem:      make(chan struct{}, cfg.MaxConcurrency),
	}, nil
}

func (c *IngestConsumer) Run(ctx context.Context) {
	defer c.wg.Wait()
	for {
		msg, err := c.consumer.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("ingest consumer receive error", "err", err)
			time.Sleep(time.Second)
			continue
		}

		c.sem <- struct{}{}
		c.wg.Add(1)
		go func(m pulsar.Message) {
			defer c.wg.Done()
			defer func() { <-c.sem }()
			c.handle(m)
		}(msg)
	}
}

func (c *IngestConsumer) handle(msg pulsar.Message) {
	start := time.Now()
	var env model.MessageEnvelope
	if err := json.Unmarshal(msg.Payload(), &env); err != nil {
		slog.Warn("ingest: malformed message, dropping", "err", err)
		c.consumer.Ack(msg)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.store.RecordSubmit(ctx, env); err != nil {
		slog.Warn("ingest: RecordSubmit failed, nacking", "msg_uuid", env.MessageUUID, "err", err)
		metrics.StoreErrorsTotal.WithLabelValues("submit").Inc()
		c.consumer.Nack(msg)
		return
	}

	metrics.IngestTotal.WithLabelValues(env.TenantID).Inc()
	metrics.ProcessingSeconds.WithLabelValues("submit").Observe(time.Since(start).Seconds())
	c.consumer.Ack(msg)
	slog.Debug("CDR submit recorded", "msg_uuid", env.MessageUUID)
}

func (c *IngestConsumer) Close() { c.consumer.Close() }
