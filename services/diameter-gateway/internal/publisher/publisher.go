package publisher

import (
	"context"
	"encoding/json"

	"github.com/apache/pulsar-client-go/pulsar"
	"github.com/smshub/diameter-gateway/internal/model"
)

type Publisher struct {
	prod pulsar.Producer
}

func New(client pulsar.Client, topic string) (*Publisher, error) {
	prod, err := client.CreateProducer(pulsar.ProducerOptions{
		Topic:           topic,
		CompressionType: pulsar.LZ4,
	})
	if err != nil {
		return nil, err
	}
	return &Publisher{prod: prod}, nil
}

func (p *Publisher) Publish(ctx context.Context, env model.MessageEnvelope) error {
	b, err := json.Marshal(env)
	if err != nil {
		return err
	}
	_, err = p.prod.Send(ctx, &pulsar.ProducerMessage{Payload: b})
	return err
}

func (p *Publisher) Close() { p.prod.Close() }
