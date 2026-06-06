// Package dlr subscribes to the delivery.dlr Pulsar topic and dispatches
// DELIVER_SM PDUs back to the ESME sessions that originated each submission.
package dlr

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/apache/pulsar-client-go/pulsar"

	"github.com/smshub/smpp-gateway/internal/metrics"
	"github.com/smshub/smpp-gateway/internal/registry"
)

// Event mirrors the DlrEvent published by delivery-manager to delivery.dlr.
// Field names match the snake_case JSON produced by the C# service.
type Event struct {
	MessageUUID     string `json:"message_uuid"`
	TenantID        string `json:"tenant_id"`
	CarrierID       string `json:"carrier_id"`
	CarrierMsgID    string `json:"carrier_msg_id"`
	SourceAddr      string `json:"source_addr"`
	DestinationAddr string `json:"destination_addr"`
	Status          string `json:"status"`
	ErrorCode       string `json:"error_code"`
	DoneAtMs        int64  `json:"done_at_ms"`
}

// Dispatcher consumes delivery.dlr events and pushes deliver_sm PDUs to ESME sessions.
type Dispatcher struct {
	client   pulsar.Client
	consumer pulsar.Consumer
	reg      *registry.Registry
}

func New(pulsarURL, topic, subscription string, reg *registry.Registry) (*Dispatcher, error) {
	client, err := pulsar.NewClient(pulsar.ClientOptions{
		URL:               pulsarURL,
		OperationTimeout:  10 * time.Second,
		ConnectionTimeout: 10 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("pulsar client: %w", err)
	}

	consumer, err := client.Subscribe(pulsar.ConsumerOptions{
		Topic:            topic,
		SubscriptionName: subscription,
		Type:             pulsar.Shared,
	})
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("subscribe %s: %w", topic, err)
	}

	return &Dispatcher{client: client, consumer: consumer, reg: reg}, nil
}

// Run blocks consuming DLR events until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context) {
	slog.Info("DLR dispatcher running")
	for {
		msg, err := d.consumer.Receive(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("dlr receive error", "err", err)
			continue
		}

		var ev Event
		if err := json.Unmarshal(msg.Payload(), &ev); err != nil {
			slog.Warn("dlr unmarshal error", "err", err)
			_ = d.consumer.Ack(msg)
			continue
		}

		d.dispatch(ev)
		_ = d.consumer.Ack(msg)
	}
}

func (d *Dispatcher) dispatch(ev Event) {
	sess := d.reg.ResolveMessage(ev.MessageUUID)
	if sess == nil {
		metrics.DlrDroppedTotal.Inc()
		slog.Debug("dlr: session gone, dropping", "msg_uuid", ev.MessageUUID)
		return
	}

	errCode := ev.ErrorCode
	if errCode == "" {
		errCode = "000"
	}
	// Standard SMSC delivery receipt text format.
	text := fmt.Sprintf("id:%s sub:001 dlvrd:001 stat:%s err:%s",
		ev.CarrierMsgID, ev.Status, errCode)

	// deliver_sm PDU: source = original destination, dest = original source (DLR is "from" the recipient).
	if err := sess.SendDeliverSM(ev.DestinationAddr, ev.SourceAddr, text); err != nil {
		slog.Warn("dlr dispatch error", "msg_uuid", ev.MessageUUID, "session", sess.ID(), "err", err)
		return
	}

	metrics.DlrDispatchedTotal.WithLabelValues(ev.TenantID, ev.Status).Inc()
	slog.Info("dlr dispatched",
		"msg_uuid", ev.MessageUUID,
		"status", ev.Status,
		"session", sess.ID(),
	)
}

func (d *Dispatcher) Close() {
	d.consumer.Close()
	d.client.Close()
}
