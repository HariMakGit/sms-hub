package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/smshub/http-gateway/internal/config"
	"github.com/smshub/http-gateway/internal/limiter"
	"github.com/smshub/http-gateway/internal/model"
	"github.com/smshub/http-gateway/internal/publisher"
)

// mockPublisher satisfies the Publisher interface for tests.
type mockPublisher struct {
	published []publisher.MessageEnvelope
	err       error
}

func (m *mockPublisher) Publish(_ context.Context, env publisher.MessageEnvelope) error {
	if m.err != nil {
		return m.err
	}
	m.published = append(m.published, env)
	return nil
}

// newTestHandler creates a Handler with no auth (dev bypass) and a default config.
func newTestHandler(pub Publisher) *Handler {
	cfg := &config.Config{
		AuthServiceURL:  "", // dev bypass
		DefaultTenantID: "tenant-test",
		MaxBatchSize:    100,
		DefaultTPS:      1000,
	}
	lim := limiter.NewMap(cfg.DefaultTPS)
	return New(pub, nil, lim, cfg)
}

func TestSend_MissingTo(t *testing.T) {
	h := newTestHandler(&mockPublisher{})

	body := `{"from":"SENDER","text":"hello"}`
	req := httptest.NewRequest(http.MethodPost, "/v2/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Send(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSend_TextTooLong(t *testing.T) {
	h := newTestHandler(&mockPublisher{})

	longText := strings.Repeat("x", 1601)
	body, _ := json.Marshal(model.SendRequest{To: "447700900001", From: "SENDER", Text: longText})
	req := httptest.NewRequest(http.MethodPost, "/v2/messages", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Send(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSend_Valid(t *testing.T) {
	mp := &mockPublisher{}
	h := newTestHandler(mp)

	body, _ := json.Marshal(model.SendRequest{To: "447700900001", From: "SENDER", Text: "hello world"})
	req := httptest.NewRequest(http.MethodPost, "/v2/messages", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.Send(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("expected 202, got %d — body: %s", w.Code, w.Body.String())
	}

	var resp model.SendResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.MessageUUID == "" {
		t.Error("expected non-empty message_uuid in response")
	}
	if resp.Status != "queued" {
		t.Errorf("expected status 'queued', got %q", resp.Status)
	}
	if len(mp.published) != 1 {
		t.Errorf("expected 1 published envelope, got %d", len(mp.published))
	}
}

func TestSendBatch_Empty(t *testing.T) {
	h := newTestHandler(&mockPublisher{})

	body := `{"messages":[]}`
	req := httptest.NewRequest(http.MethodPost, "/v2/messages/batch", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.SendBatch(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSendBatch_TooLarge(t *testing.T) {
	h := newTestHandler(&mockPublisher{})

	msgs := make([]model.SendRequest, 101)
	for i := range msgs {
		msgs[i] = model.SendRequest{To: "447700900001", From: "SENDER", Text: "hi"}
	}
	body, _ := json.Marshal(model.BatchSendRequest{Messages: msgs})
	req := httptest.NewRequest(http.MethodPost, "/v2/messages/batch", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.SendBatch(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestSendBatch_Valid(t *testing.T) {
	mp := &mockPublisher{}
	h := newTestHandler(mp)

	msgs := []model.SendRequest{
		{To: "447700900001", From: "SENDER", Text: "msg 1"},
		{To: "447700900002", From: "SENDER", Text: "msg 2"},
		{To: "447700900003", From: "SENDER", Text: "msg 3"},
	}
	body, _ := json.Marshal(model.BatchSendRequest{Messages: msgs})
	req := httptest.NewRequest(http.MethodPost, "/v2/messages/batch", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	h.SendBatch(w, req)

	if w.Code != http.StatusAccepted {
		t.Errorf("expected 202, got %d — body: %s", w.Code, w.Body.String())
	}

	var resp model.BatchSendResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Results) != len(msgs) {
		t.Errorf("expected %d results, got %d", len(msgs), len(resp.Results))
	}
	for i, r := range resp.Results {
		if r.MessageUUID == "" {
			t.Errorf("result[%d]: empty message_uuid", i)
		}
		if r.Status != "queued" {
			t.Errorf("result[%d]: expected status 'queued', got %q", i, r.Status)
		}
	}
	if len(mp.published) != len(msgs) {
		t.Errorf("expected %d published envelopes, got %d", len(msgs), len(mp.published))
	}
}
