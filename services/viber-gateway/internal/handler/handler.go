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
	"github.com/smshub/viber-gateway/internal/config"
	"github.com/smshub/viber-gateway/internal/metrics"
	"github.com/smshub/viber-gateway/internal/model"
	"github.com/smshub/viber-gateway/internal/publisher"
)

const viberAPIBase = "https://chatapi.viber.com/pa"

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

// ReceiveWebhook handles POST /webhook — inbound Viber Business Messages callbacks.
func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	var cb model.ViberCallback
	if err := json.Unmarshal(body, &cb); err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	// Only process text messages from real users.
	if cb.Event != "message" || cb.Message.Type != "text" || cb.Message.Text == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	env := model.MessageEnvelope{
		MessageUUID:     uuid.New().String(),
		TenantID:        h.cfg.DefaultTenantID,
		SourceAddr:      cb.Sender.ID,
		DestinationAddr: h.cfg.BotName,
		ShortMessage:    cb.Message.Text,
		Encoding:        "GSM7",
		Protocol:        "VIBER",
		ReceivedAtMs:    time.Now().UnixMilli(),
		Metadata:        map[string]string{"viber_msg_token": fmt.Sprintf("%d", cb.MessageToken)},
	}
	if err := h.pub.Publish(r.Context(), env); err != nil {
		slog.Error("viber: publish failed", "err", err)
		metrics.PublishErrorsTotal.Inc()
	} else {
		metrics.InboundTotal.WithLabelValues(env.TenantID, cb.Event).Inc()
	}
	w.WriteHeader(http.StatusOK)
}

// SendMessage handles POST /api/viber/send — sends a text message via Viber REST API.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To      string `json:"to"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.To == "" || req.Message == "" {
		http.Error(w, "to and message required", http.StatusBadRequest)
		return
	}

	if err := h.sendTextMessage(r.Context(), req.To, req.Message); err != nil {
		slog.Error("viber: send failed", "err", err)
		metrics.OutboundTotal.WithLabelValues("error").Inc()
		http.Error(w, "send failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	metrics.OutboundTotal.WithLabelValues("ok").Inc()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"sent": true})
}

func (h *Handler) sendTextMessage(ctx context.Context, to, text string) error {
	if h.cfg.AuthToken == "" {
		slog.Warn("viber: no auth token, mock send", "to", to)
		return nil
	}
	payload, _ := json.Marshal(map[string]any{
		"receiver": to,
		"min_api_version": 1,
		"sender": map[string]string{
			"name": h.cfg.BotName,
		},
		"type": "text",
		"text": text,
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		viberAPIBase+"/send_message", bytes.NewReader(payload))
	req.Header.Set("X-Viber-Auth-Token", h.cfg.AuthToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}
	if status, ok := result["status"].(float64); ok && status != 0 {
		return fmt.Errorf("viber API status %v: %v", status, result["status_message"])
	}
	return nil
}
