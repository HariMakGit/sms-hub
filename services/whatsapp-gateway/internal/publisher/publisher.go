package publisher

import (
	"context"
	"encoding/json"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/smshub/whatsapp-gateway/internal/model"
)

type Publisher struct{ producer pulsar.Producer }

func New(client pulsar.Client, topic string) (*Publisher, error) {
	p, err := client.CreateProducer(pulsar.ProducerOptions{
		Topic:           topic,
		CompressionType: pulsar.LZ4,
	})
	if err != nil {
		return nil, err
	}
	return &Publisher{producer: p}, nil
}

func (p *Publisher) Publish(ctx context.Context, env model.MessageEnvelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return err
	}
	_, err = p.producer.Send(ctx, &pulsar.ProducerMessage{Payload: payload})
	return err
}

func (p *Publisher) Close() { p.producer.Close() }
