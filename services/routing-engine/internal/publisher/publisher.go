package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"

	"github.com/smshub/routing-engine/internal/model"
)

// Publisher sends RoutingDecisions to the routing.decisions Pulsar topic.
type Publisher struct {
	producer pulsar.Producer
}

// New creates a Producer on the given topic using an already-open Pulsar client.
func New(client pulsar.Client, topic string) (*Publisher, error) {
	producer, err := client.CreateProducer(pulsar.ProducerOptions{
		Topic:                   topic,
		CompressionType:         pulsar.LZ4,
		SendTimeout:             5 * time.Second,
		BatchingMaxMessages:     100,
		BatchingMaxPublishDelay: 5 * time.Millisecond,
	})
	if err != nil {
		return nil, fmt.Errorf("create producer for %s: %w", topic, err)
	}
	return &Publisher{producer: producer}, nil
}

// Publish serialises decision as JSON and sends it to Pulsar.
// Key is "tenantID:messageUUID" to co-locate related events on the same partition.
func (p *Publisher) Publish(ctx context.Context, decision model.RoutingDecision) error {
	payload, err := json.Marshal(decision)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	_, err = p.producer.Send(ctx, &pulsar.ProducerMessage{
		Payload: payload,
		Key:     decision.TenantID + ":" + decision.MessageUUID,
		Properties: map[string]string{
			"tenant_id":    decision.TenantID,
			"carrier_id":   decision.CarrierID,
			"message_uuid": decision.MessageUUID,
		},
	})
	return err
}

// Close flushes buffered messages and shuts down the producer.
func (p *Publisher) Close() {
	p.producer.Close()
}
