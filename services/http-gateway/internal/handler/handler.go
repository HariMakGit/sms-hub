package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/smshub/http-gateway/internal/auth"
	"github.com/smshub/http-gateway/internal/config"
	"github.com/smshub/http-gateway/internal/limiter"
	"github.com/smshub/http-gateway/internal/metrics"
	"github.com/smshub/http-gateway/internal/model"
	"github.com/smshub/http-gateway/internal/publisher"
)

// Publisher is the interface the handler uses to publish messages.
// The concrete *publisher.Publisher satisfies this interface; tests inject a mock.
type Publisher interface {
	Publish(ctx context.Context, env publisher.MessageEnvelope) error
}

// Handler holds shared dependencies for all HTTP handlers.
type Handler struct {
	pub     Publisher
	auth    *auth.Client
	lim     *limiter.Map
	cfg     *config.Config
	httpCli *http.Client
}

// New creates a Handler. auth may be nil when AUTH_SERVICE_URL is empty.
func New(pub Publisher, authClient *auth.Client, lim *limiter.Map, cfg *config.Config) *Handler {
	return &Handler{
		pub:     pub,
		auth:    authClient,
		lim:     lim,
		cfg:     cfg,
		httpCli: &http.Client{Timeout: 10 * time.Second},
	}
}

// authAndLimit authenticates the request and checks the rate limit.
// On success it returns the tenantID and true. On failure it writes an
// appropriate HTTP response and returns "", false.
func (h *Handler) authAndLimit(w http.ResponseWriter, r *http.Request) (tenantID string, ok bool) {
	if h.cfg.AuthServiceURL == "" {
		// Dev bypass: no auth service configured.
		return h.cfg.DefaultTenantID, true
	}

	apiKey := r.Header.Get("X-API-Key")
	if apiKey == "" {
		metrics.AuthFailuresTotal.Inc()
		writeError(w, http.StatusUnauthorized, "missing X-API-Key header")
		return "", false
	}

	claims, err := h.auth.Validate(r.Context(), apiKey)
	if err != nil {
		metrics.AuthFailuresTotal.Inc()
		if errors.Is(err, auth.ErrInvalidAPIKey) {
			writeError(w, http.StatusUnauthorized, "invalid API key")
			return "", false
		}
		slog.Error("auth service error", "err", err)
		writeError(w, http.StatusServiceUnavailable, "auth service unavailable")
		return "", false
	}

	if !h.lim.Allow(apiKey) {
		metrics.RateLimitedTotal.WithLabelValues(claims.TenantID).Inc()
		writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return "", false
	}

	return claims.TenantID, true
}

// Send handles POST /v2/messages — send a single SMS.
func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	const endpoint = "send"
	start := time.Now()

	var req model.SendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	if err := validateSendRequest(req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	tenantID, ok := h.authAndLimit(w, r)
	if !ok {
		return
	}

	msgUUID := uuid.New().String()
	encoding := req.Encoding
	if encoding == "" {
		encoding = "GSM7"
	}

	env := publisher.MessageEnvelope{
		MessageUUID:      msgUUID,
		TenantID:         tenantID,
		SourceAddr:       req.From,
		DestinationAddr:  req.To,
		ShortMessage:     req.Text,
		Encoding:         encoding,
		Protocol:         "HTTP",
		ReceivedAtMs:     time.Now().UnixMilli(),
		CarrierSessionID: "",
		Metadata:         req.Metadata,
	}

	if err := h.pub.Publish(r.Context(), env); err != nil {
		slog.Error("publish error", "endpoint", endpoint, "err", err)
		metrics.PublishErrorsTotal.WithLabelValues(endpoint).Inc()
		writeError(w, http.StatusInternalServerError, "failed to queue message")
		metrics.RequestsTotal.WithLabelValues(endpoint, "500").Inc()
		return
	}

	metrics.RequestDuration.WithLabelValues(endpoint).Observe(time.Since(start).Seconds())
	metrics.RequestsTotal.WithLabelValues(endpoint, "202").Inc()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(model.SendResponse{
		MessageUUID: msgUUID,
		Status:      "queued",
	})
}

// SendBatch handles POST /v2/messages/batch — send up to MaxBatchSize messages.
func (h *Handler) SendBatch(w http.ResponseWriter, r *http.Request) {
	const endpoint = "send_batch"
	start := time.Now()

	var req model.BatchSendRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	if len(req.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "messages array must not be empty")
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}
	if len(req.Messages) > h.cfg.MaxBatchSize {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("batch exceeds maximum size of %d", h.cfg.MaxBatchSize))
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	tenantID, ok := h.authAndLimit(w, r)
	if !ok {
		return
	}

	results := make([]model.SendResponse, 0, len(req.Messages))
	for _, msg := range req.Messages {
		if err := validateSendRequest(msg); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
			return
		}

		msgUUID := uuid.New().String()
		encoding := msg.Encoding
		if encoding == "" {
			encoding = "GSM7"
		}

		env := publisher.MessageEnvelope{
			MessageUUID:      msgUUID,
			TenantID:         tenantID,
			SourceAddr:       msg.From,
			DestinationAddr:  msg.To,
			ShortMessage:     msg.Text,
			Encoding:         encoding,
			Protocol:         "HTTP",
			ReceivedAtMs:     time.Now().UnixMilli(),
			CarrierSessionID: "",
			Metadata:         msg.Metadata,
		}

		if err := h.pub.Publish(r.Context(), env); err != nil {
			slog.Error("publish error", "endpoint", endpoint, "err", err)
			metrics.PublishErrorsTotal.WithLabelValues(endpoint).Inc()
			writeError(w, http.StatusInternalServerError, "failed to queue message")
			metrics.RequestsTotal.WithLabelValues(endpoint, "500").Inc()
			return
		}

		results = append(results, model.SendResponse{
			MessageUUID: msgUUID,
			Status:      "queued",
		})
	}

	metrics.RequestDuration.WithLabelValues(endpoint).Observe(time.Since(start).Seconds())
	metrics.RequestsTotal.WithLabelValues(endpoint, "202").Inc()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(model.BatchSendResponse{Results: results})
}

// GetMessage handles GET /v2/messages/{uuid} — proxy to the CDR service.
func (h *Handler) GetMessage(w http.ResponseWriter, r *http.Request) {
	const endpoint = "get_message"
	start := time.Now()

	msgUUID := r.PathValue("uuid")
	if msgUUID == "" {
		writeError(w, http.StatusBadRequest, "missing message uuid")
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	url := h.cfg.CDRServiceURL + "/cdrs/" + msgUUID
	proxyReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create proxy request")
		metrics.RequestsTotal.WithLabelValues(endpoint, "500").Inc()
		return
	}

	resp, err := h.httpCli.Do(proxyReq)
	if err != nil {
		slog.Error("CDR proxy error", "err", err)
		writeError(w, http.StatusBadGateway, "CDR service unavailable")
		metrics.RequestsTotal.WithLabelValues(endpoint, "502").Inc()
		return
	}
	defer resp.Body.Close()

	// Forward headers and status code as-is.
	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)

	status := fmt.Sprintf("%d", resp.StatusCode)
	metrics.RequestDuration.WithLabelValues(endpoint).Observe(time.Since(start).Seconds())
	metrics.RequestsTotal.WithLabelValues(endpoint, status).Inc()
}

// InboundWebhook handles POST /v2/inbound — carrier MO/DLR webhook, no auth required.
func (h *Handler) InboundWebhook(w http.ResponseWriter, r *http.Request) {
	const endpoint = "inbound"
	start := time.Now()

	var req model.InboundRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		metrics.RequestsTotal.WithLabelValues(endpoint, "400").Inc()
		return
	}

	tenantID := r.Header.Get("X-Tenant-ID")
	if tenantID == "" {
		tenantID = h.cfg.DefaultTenantID
	}

	msgUUID := req.MsgID
	if msgUUID == "" {
		msgUUID = uuid.New().String()
	}

	env := publisher.MessageEnvelope{
		MessageUUID:      msgUUID,
		TenantID:         tenantID,
		SourceAddr:       req.From,
		DestinationAddr:  req.To,
		ShortMessage:     req.Text,
		Encoding:         "GSM7",
		Protocol:         "HTTP_INBOUND",
		ReceivedAtMs:     time.Now().UnixMilli(),
		CarrierSessionID: "",
	}

	if err := h.pub.Publish(r.Context(), env); err != nil {
		slog.Error("publish error", "endpoint", endpoint, "err", err)
		metrics.PublishErrorsTotal.WithLabelValues(endpoint).Inc()
		writeError(w, http.StatusInternalServerError, "failed to queue inbound message")
		metrics.RequestsTotal.WithLabelValues(endpoint, "500").Inc()
		return
	}

	metrics.RequestDuration.WithLabelValues(endpoint).Observe(time.Since(start).Seconds())
	metrics.RequestsTotal.WithLabelValues(endpoint, "200").Inc()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"message_uuid": msgUUID, "status": "received"})
}

// validateSendRequest checks required fields and length constraints.
func validateSendRequest(req model.SendRequest) error {
	req.To = strings.TrimSpace(req.To)
	req.From = strings.TrimSpace(req.From)
	req.Text = strings.TrimSpace(req.Text)

	if req.To == "" {
		return fmt.Errorf("field 'to' is required")
	}
	if req.From == "" {
		return fmt.Errorf("field 'from' is required")
	}
	if req.Text == "" {
		return fmt.Errorf("field 'text' is required")
	}
	if len(req.Text) > 1600 {
		return fmt.Errorf("field 'text' exceeds maximum length of 1600 characters")
	}
	return nil
}

// writeError writes a JSON error response.
func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
