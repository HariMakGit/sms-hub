package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"

	"github.com/smshub/delivery-manager/internal/model"
)

// Publisher sends DLREvents to the delivery.dlr Pulsar topic.
type Publisher struct {
	producer pulsar.Producer
}

// New creates a producer on the given topic using an already-open Pulsar client.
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

// Publish serialises event as JSON and sends it to Pulsar.
func (p *Publisher) Publish(ctx context.Context, event model.DLREvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	_, err = p.producer.Send(ctx, &pulsar.ProducerMessage{
		Payload: payload,
		Key:     event.TenantID + ":" + event.MessageUUID,
		Properties: map[string]string{
			"tenant_id":    event.TenantID,
			"message_uuid": event.MessageUUID,
			"status":       event.Status,
		},
	})
	return err
}

// Close flushes buffered messages and shuts down the producer.
func (p *Publisher) Close() {
	p.producer.Close()
}
