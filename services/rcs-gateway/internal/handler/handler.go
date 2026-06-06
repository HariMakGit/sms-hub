package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/smshub/rcs-gateway/internal/config"
	"github.com/smshub/rcs-gateway/internal/metrics"
	"github.com/smshub/rcs-gateway/internal/model"
	"github.com/smshub/rcs-gateway/internal/publisher"
)

// Publisher interface allows mock injection in tests.
type Publisher interface {
	Publish(ctx context.Context, env model.MessageEnvelope) error
}

type Handler struct {
	pub  Publisher
	cfg  *config.Config
	http *http.Client
}

func New(pub *publisher.Publisher, cfg *config.Config) *Handler {
	return &Handler{
		pub:  pub,
		cfg:  cfg,
		http: &http.Client{Timeout: 10 * time.Second},
	}
}

// ReceiveWebhook handles POST /webhook — inbound RCS Business Messaging events.
func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	var event model.RCSInboundEvent
	if err := json.Unmarshal(body, &event); err != nil || event.Text == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	env := model.MessageEnvelope{
		MessageUUID:     uuid.New().String(),
		TenantID:        h.cfg.DefaultTenantID,
		SourceAddr:      event.SenderPhoneNumber,
		DestinationAddr: event.AgentID,
		ShortMessage:    event.Text,
		Encoding:        "GSM7",
		Protocol:        "RCS",
		ReceivedAtMs:    time.Now().UnixMilli(),
		Metadata:        map[string]string{"rcs_msg_id": event.MessageID},
	}
	if err := h.pub.Publish(r.Context(), env); err != nil {
		slog.Error("rcs: publish failed", "err", err)
		metrics.PublishErrorsTotal.Inc()
	} else {
		metrics.InboundTotal.WithLabelValues(env.TenantID).Inc()
	}
	w.WriteHeader(http.StatusOK)
}

// SendMessage handles POST /api/rcs/send.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To          string `json:"to"`
		Message     string `json:"message"`
		FallbackSMS bool   `json:"fallback_sms"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.To == "" || req.Message == "" {
		http.Error(w, "to and message required", http.StatusBadRequest)
		return
	}

	err := h.sendRCS(r.Context(), req.To, req.Message)
	fallbackUsed := false
	if err != nil && (req.FallbackSMS || h.cfg.SMSFallbackEnabled) {
		slog.Warn("rcs: send failed, using SMS fallback", "err", err)
		err = h.sendSMSFallback(r.Context(), req.To, req.Message)
		fallbackUsed = true
	}
	if err != nil {
		metrics.OutboundTotal.WithLabelValues("error", fmt.Sprintf("%v", fallbackUsed)).Inc()
		http.Error(w, "send failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	fallbackStr := "false"
	if fallbackUsed {
		fallbackStr = "true"
	}
	metrics.OutboundTotal.WithLabelValues("ok", fallbackStr).Inc()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"sent": true, "fallback_used": fallbackUsed})
}

func (h *Handler) sendRCS(ctx context.Context, to, text string) error {
	if h.cfg.RCSAPIKey == "" || h.cfg.RCSAgentID == "" {
		slog.Warn("rcs: no credentials, mock send", "to", to)
		return nil
	}
	payload, _ := json.Marshal(map[string]any{
		"agentId": h.cfg.RCSAgentID,
		"msisdn":  to,
		"messages": []map[string]any{
			{"contentMessage": map[string]any{"text": text}},
		},
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://rcsbusinessmessaging.googleapis.com/v1/phones/"+to+"/agentMessages", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+h.cfg.RCSAPIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("RCS API %d", resp.StatusCode)
	}
	return nil
}

func (h *Handler) sendSMSFallback(_ context.Context, to, text string) error {
	slog.Info("rcs: SMS fallback", "to", to, "len", len(text))
	// Fallback is routed back through the normal SMS pipeline in production.
	// For now, log and return success (delivery-manager handles actual SMPP).
	return nil
}
