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

	"github.com/smshub/delivery-manager/internal/carrier"
	"github.com/smshub/delivery-manager/internal/config"
	"github.com/smshub/delivery-manager/internal/metrics"
	"github.com/smshub/delivery-manager/internal/model"
	"github.com/smshub/delivery-manager/internal/publisher"
	"github.com/smshub/delivery-manager/internal/store"
)

// Consumer reads RoutingDecisions from Pulsar, submits them to the carrier via SMPP,
// and stores a pending DLR record in PostgreSQL for later correlation.
type Consumer struct {
	consumer pulsar.Consumer
	pool     *carrier.Pool
	store    *store.Store
	pub      *publisher.Publisher
	sem      chan struct{}
	wg       sync.WaitGroup
	dlrTTL   time.Duration
}

func New(
	client pulsar.Client,
	cfg *config.Config,
	pool *carrier.Pool,
	st *store.Store,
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
		consumer: c,
		pool:     pool,
		store:    st,
		pub:      pub,
		sem:      make(chan struct{}, cfg.MaxConcurrency),
		dlrTTL:   time.Duration(cfg.DLRTTLHours) * time.Hour,
	}, nil
}

// Run processes routing decisions until ctx is cancelled, then waits for all
// in-flight workers to finish before returning.
func (c *Consumer) Run(ctx context.Context) {
	slog.Info("delivery-manager consumer started")
	defer c.wg.Wait()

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
		c.sem <- struct{}{}
		c.wg.Add(1)
		go func(m pulsar.Message) {
			defer c.wg.Done()
			defer func() { <-c.sem }()
			c.process(ctx, m)
		}(msg)
	}
}

func (c *Consumer) process(ctx context.Context, msg pulsar.Message) {
	var decision model.RoutingDecision
	if err := json.Unmarshal(msg.Payload(), &decision); err != nil {
		slog.Error("malformed routing decision, dropping", "err", err)
		c.ack(msg)
		return
	}

	pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	session, err := c.pool.Get(pctx, decision.CarrierID, decision.CarrierSMPPHost, decision.CarrierSMPPPort)
	if err != nil {
		slog.Warn("carrier unavailable, will retry",
			"msg_uuid", decision.MessageUUID,
			"carrier", decision.CarrierID,
			"err", err,
		)
		metrics.SubmitErrorsTotal.WithLabelValues(decision.CarrierID, "unavailable").Inc()
		c.consumer.Nack(msg)
		return
	}

	msgBytes, dataCoding := carrier.EncodeMessage(decision.ShortMessage, decision.Encoding)

	start := time.Now()
	carrierMsgID, err := session.Submit(pctx, decision.SourceAddr, decision.DestinationAddr, msgBytes, dataCoding)
	metrics.DispatchLatency.WithLabelValues(decision.CarrierID).Observe(time.Since(start).Seconds())

	if err != nil {
		if errors.Is(err, carrier.ErrThrottled) {
			slog.Warn("carrier throttled, will retry", "carrier", decision.CarrierID)
			metrics.SubmitErrorsTotal.WithLabelValues(decision.CarrierID, "throttled").Inc()
		} else {
			slog.Error("submit failed, will retry",
				"msg_uuid", decision.MessageUUID,
				"carrier", decision.CarrierID,
				"err", err,
			)
			metrics.SubmitErrorsTotal.WithLabelValues(decision.CarrierID, "error").Inc()
		}
		c.consumer.Nack(msg)
		return
	}

	// Store DLR correlation record so the DLR handler can recover the full event context.
	if err := c.store.Save(pctx, store.PendingDLR{
		CarrierMsgID:     carrierMsgID,
		MessageUUID:      decision.MessageUUID,
		TenantID:         decision.TenantID,
		CarrierID:        decision.CarrierID,
		CarrierSessionID: decision.CarrierSessionID,
		SourceAddr:       decision.SourceAddr,
		DestinationAddr:  decision.DestinationAddr,
		ExpiresAt:        time.Now().Add(c.dlrTTL),
	}); err != nil {
		slog.Warn("pending_dlr save failed", "msg_uuid", decision.MessageUUID, "err", err)
		// Non-fatal: ack anyway to avoid re-submitting the same SMS to the carrier.
	}

	c.ack(msg)
	metrics.DispatchedTotal.WithLabelValues(decision.CarrierID).Inc()
	slog.Info("dispatched",
		"msg_uuid", decision.MessageUUID,
		"carrier", decision.CarrierID,
		"carrier_msg_id", carrierMsgID,
		"dest", decision.DestinationAddr,
	)
}

func (c *Consumer) ack(msg pulsar.Message) {
	if err := c.consumer.Ack(msg); err != nil {
		slog.Warn("ack error", "err", err)
	}
}
