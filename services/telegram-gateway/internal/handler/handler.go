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
	"github.com/smshub/telegram-gateway/internal/config"
	"github.com/smshub/telegram-gateway/internal/metrics"
	"github.com/smshub/telegram-gateway/internal/model"
	"github.com/smshub/telegram-gateway/internal/publisher"
)

const telegramAPIBase = "https://api.telegram.org/bot"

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

// ReceiveWebhook handles POST /webhook — inbound Telegram Bot API updates.
// The optional X-Telegram-Bot-Api-Secret-Token header is checked when configured.
func (h *Handler) ReceiveWebhook(w http.ResponseWriter, r *http.Request) {
	if h.cfg.WebhookSecret != "" {
		if r.Header.Get("X-Telegram-Bot-Api-Secret-Token") != h.cfg.WebhookSecret {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	var update model.TelegramUpdate
	if err := json.Unmarshal(body, &update); err != nil || update.Message == nil {
		w.WriteHeader(http.StatusOK)
		return
	}

	msg := update.Message
	if msg.Text == "" {
		w.WriteHeader(http.StatusOK)
		return
	}

	senderID := strconv.FormatInt(msg.From.ID, 10)
	chatID := strconv.FormatInt(msg.Chat.ID, 10)

	env := model.MessageEnvelope{
		MessageUUID:     uuid.New().String(),
		TenantID:        h.cfg.DefaultTenantID,
		SourceAddr:      senderID,
		DestinationAddr: chatID,
		ShortMessage:    msg.Text,
		Encoding:        "GSM7",
		Protocol:        "TELEGRAM",
		ReceivedAtMs:    time.Now().UnixMilli(),
		Metadata: map[string]string{
			"tg_update_id": strconv.FormatInt(update.UpdateID, 10),
			"tg_msg_id":    strconv.FormatInt(msg.MessageID, 10),
			"tg_username":  msg.From.Username,
		},
	}
	if err := h.pub.Publish(r.Context(), env); err != nil {
		slog.Error("telegram: publish failed", "err", err)
		metrics.PublishErrorsTotal.Inc()
	} else {
		metrics.InboundTotal.WithLabelValues(env.TenantID).Inc()
	}
	w.WriteHeader(http.StatusOK)
}

// SendMessage handles POST /api/telegram/send — sends a text message via Bot API sendMessage.
func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChatID  string `json:"chat_id"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ChatID == "" || req.Message == "" {
		http.Error(w, "chat_id and message required", http.StatusBadRequest)
		return
	}

	result, err := h.sendText(r.Context(), req.ChatID, req.Message)
	if err != nil {
		slog.Error("telegram: send failed", "err", err)
		metrics.OutboundTotal.WithLabelValues("error").Inc()
		http.Error(w, "send failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	metrics.OutboundTotal.WithLabelValues("ok").Inc()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (h *Handler) sendText(ctx context.Context, chatID, text string) (map[string]any, error) {
	if h.cfg.BotToken == "" {
		slog.Warn("telegram: no bot token, mock send", "chat_id", chatID)
		return map[string]any{"ok": true, "mock": true}, nil
	}
	payload, _ := json.Marshal(map[string]any{
		"chat_id": chatID,
		"text":    text,
	})
	url := fmt.Sprintf("%s%s/sendMessage", telegramAPIBase, h.cfg.BotToken)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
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
	if ok, _ := result["ok"].(bool); !ok {
		return nil, fmt.Errorf("telegram API error: %v", result["description"])
	}
	return result, nil
}
