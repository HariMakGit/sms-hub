package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/smshub/whatsapp-gateway/internal/config"
	"github.com/smshub/whatsapp-gateway/internal/metrics"
	"github.com/smshub/whatsapp-gateway/internal/model"
	"github.com/smshub/whatsapp-gateway/internal/publisher"
)

const graphAPIBase = "https://graph.facebook.com/v19.0"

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

// VerifyWebhook handles GET /webhook — Meta webhook verification challenge.
func (h *Handler) VerifyWebhook(w http.ResponseWriter, r *http.Request) {
	mode      := r.URL.Query().Get("hub.mode")
	token     := r.URL.Query().Get("hub.verify_token")
	challenge := r.URL.Query().Get("hub.challenge")
	if mode == "subscribe" && token == h.cfg.VerifyToken {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, challenge)
		return
	}
	http.Error(w, "forbidden", http.StatusForbidden)
}

// ReceiveWebhook handles POST /webhook — processes inbound WhatsApp messages.
func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusOK) // always 200 to WhatsApp
		return
	}

	var payload model.WhatsAppInbound
	if err := json.Unmarshal(body, &payload); err != nil {
		slog.Warn("whatsapp: failed to parse webhook", "err", err)
		w.WriteHeader(http.StatusOK)
		return
	}

	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			for _, msg := range change.Value.Messages {
				if msg.Type != "text" || msg.Text == nil {
					continue
				}
				env := model.MessageEnvelope{
					MessageUUID:     uuid.New().String(),
					TenantID:        h.cfg.DefaultTenantID,
					SourceAddr:      msg.From,
					DestinationAddr: change.Value.Metadata.PhoneNumberID,
					ShortMessage:    msg.Text.Body,
					Encoding:        "GSM7",
					Protocol:        "WHATSAPP",
					ReceivedAtMs:    time.Now().UnixMilli(),
					Metadata:        map[string]string{"wa_msg_id": msg.ID},
				}
				if err := h.pub.Publish(r.Context(), env); err != nil {
					slog.Error("whatsapp: publish failed", "err", err)
					metrics.PublishErrorsTotal.Inc()
				} else {
					metrics.InboundTotal.WithLabelValues(env.TenantID, "text").Inc()
				}
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

// SendMessage handles POST /api/whatsapp/send — sends a text message via Cloud API.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To      string `json:"to"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.To == "" || req.Message == "" {
		http.Error(w, "to and message required", http.StatusBadRequest)
		return
	}

	result, err := h.sendTextViaAPI(r.Context(), req.To, req.Message)
	if err != nil {
		slog.Error("whatsapp: send failed", "err", err)
		metrics.OutboundTotal.WithLabelValues("error").Inc()
		http.Error(w, "send failed", http.StatusBadGateway)
		return
	}
	metrics.OutboundTotal.WithLabelValues("ok").Inc()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

// SendTemplate handles POST /api/whatsapp/send-template.
func (h *Handler) SendTemplate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To           string            `json:"to"`
		TemplateName string            `json:"template_name"`
		LanguageCode string            `json:"language_code"`
		Components   []json.RawMessage `json:"components,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.To == "" || req.TemplateName == "" {
		http.Error(w, "to and template_name required", http.StatusBadRequest)
		return
	}
	if req.LanguageCode == "" {
		req.LanguageCode = "en_US"
	}

	payload := map[string]any{
		"messaging_product": "whatsapp",
		"to":                req.To,
		"type":              "template",
		"template": map[string]any{
			"name":     req.TemplateName,
			"language": map[string]string{"code": req.LanguageCode},
		},
	}
	if len(req.Components) > 0 {
		payload["template"].(map[string]any)["components"] = req.Components
	}

	result, err := h.callGraphAPI(r.Context(), payload)
	if err != nil {
		metrics.OutboundTotal.WithLabelValues("error").Inc()
		http.Error(w, "send failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	metrics.OutboundTotal.WithLabelValues("ok").Inc()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *Handler) sendTextViaAPI(ctx context.Context, to, text string) (map[string]any, error) {
	return h.callGraphAPI(ctx, map[string]any{
		"messaging_product": "whatsapp",
		"to":                to,
		"type":              "text",
		"text":              map[string]string{"body": text},
	})
}

func (h *Handler) callGraphAPI(ctx context.Context, payload any) (map[string]any, error) {
	if h.cfg.AccessToken == "" || h.cfg.PhoneNumberID == "" {
		slog.Warn("whatsapp: no credentials configured, returning mock response")
		return map[string]any{"messages": []map[string]any{{"id": "mock_" + strconv.FormatInt(time.Now().UnixMilli(), 10)}}}, nil
	}

	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("%s/%s/messages", graphAPIBase, h.cfg.PhoneNumberID)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+h.cfg.AccessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("graph API %d: %v", resp.StatusCode, result)
	}
	return result, nil
}
