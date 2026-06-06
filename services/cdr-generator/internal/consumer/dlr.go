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

type DLRConsumer struct {
	consumer pulsar.Consumer
	store    *store.Store
	sem      chan struct{}
	wg       sync.WaitGroup
}

func NewDLR(client pulsar.Client, cfg *config.Config, st *store.Store) (*DLRConsumer, error) {
	c, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:            cfg.DLRTopic,
		SubscriptionName: cfg.DLRSub,
		Type:             pulsar.Shared,
		DLQ: &pulsar.DLQPolicy{
			MaxDeliveries:   3,
			DeadLetterTopic: cfg.DLRTopic + "-cdr-DLQ",
		},
	})
	if err != nil {
		return nil, err
	}
	return &DLRConsumer{
		consumer: c,
		store:    st,
		sem:      make(chan struct{}, cfg.MaxConcurrency),
	}, nil
}

func (c *DLRConsumer) Run(ctx context.Context) {
	defer c.wg.Wait()
	for {
		msg, err := c.consumer.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("dlr consumer receive error", "err", err)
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

func (c *DLRConsumer) handle(msg pulsar.Message) {
	start := time.Now()
	var ev model.DLREvent
	if err := json.Unmarshal(msg.Payload(), &ev); err != nil {
		slog.Warn("dlr: malformed message, dropping", "err", err)
		c.consumer.Ack(msg)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := c.store.RecordDLR(ctx, ev); err != nil {
		slog.Warn("dlr: RecordDLR failed, nacking", "msg_uuid", ev.MessageUUID, "err", err)
		metrics.StoreErrorsTotal.WithLabelValues("dlr").Inc()
		c.consumer.Nack(msg)
		return
	}

	metrics.DLRTotal.WithLabelValues(ev.TenantID, ev.Status).Inc()
	metrics.ProcessingSeconds.WithLabelValues("dlr").Observe(time.Since(start).Seconds())
	c.consumer.Ack(msg)
	slog.Info("CDR updated",
		"msg_uuid", ev.MessageUUID,
		"status", ev.Status,
		"carrier", ev.CarrierID,
	)
}

func (c *DLRConsumer) Close() { c.consumer.Close() }
