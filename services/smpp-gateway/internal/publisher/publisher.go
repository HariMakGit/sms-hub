package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"
)

// MessageEnvelope mirrors proto/messages.proto MessageEnvelope — serialised as
// JSON for now; a proto binary encoding can be swapped in later.
type MessageEnvelope struct {
	MessageUUID      string            `json:"message_uuid"`
	TenantID         string            `json:"tenant_id"`
	SourceAddr       string            `json:"source_addr"`
	DestinationAddr  string            `json:"destination_addr"`
	ShortMessage     string            `json:"short_message"`
	UserData         []byte            `json:"user_data,omitempty"`
	Encoding         string            `json:"encoding"`
	Protocol         string            `json:"protocol"`
	ReceivedAtMs     int64             `json:"received_at_ms"`
	CarrierSessionID string            `json:"carrier_session_id"`
	Metadata         map[string]string `json:"metadata"`
}

// Publisher sends MessageEnvelopes to a Pulsar topic.
type Publisher struct {
	client   pulsar.Client
	producer pulsar.Producer
}

// New creates a Publisher connected to the given Pulsar broker and topic.
func New(url, topic string) (*Publisher, error) {
	client, err := pulsar.NewClient(pulsar.ClientOptions{
		URL:               url,
		OperationTimeout:  10 * time.Second,
		ConnectionTimeout: 10 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("pulsar client: %w", err)
	}

	producer, err := client.CreateProducer(pulsar.ProducerOptions{
		Topic:                   topic,
		CompressionType:         pulsar.LZ4,
		SendTimeout:             5 * time.Second,
		BatchingMaxMessages:     100,
		BatchingMaxPublishDelay: 5 * time.Millisecond,
	})
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("pulsar producer for %s: %w", topic, err)
	}

	return &Publisher{client: client, producer: producer}, nil
}

// Publish serialises env as JSON and sends it to Pulsar.
// The message key is "tenantID:destinationAddr" to preserve per-destination ordering.
func (p *Publisher) Publish(ctx context.Context, env MessageEnvelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	_, err = p.producer.Send(ctx, &pulsar.ProducerMessage{
		Payload: payload,
		Key:     env.TenantID + ":" + env.DestinationAddr,
		Properties: map[string]string{
			"tenant_id":    env.TenantID,
			"message_uuid": env.MessageUUID,
		},
	})
	return err
}

// Close flushes buffered messages and closes the connection.
func (p *Publisher) Close() {
	p.producer.Close()
	p.client.Close()
}
