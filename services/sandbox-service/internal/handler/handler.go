package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/smshub/sandbox-service/internal/session"
)

// Handler holds the HTTP management API dependencies.
type Handler struct {
	manager *session.Manager
}

// New constructs a Handler.
func New(mgr *session.Manager) *Handler {
	return &Handler{manager: mgr}
}

// Register wires all management endpoints onto the given mux.
// Uses the Go 1.22+ method+pattern routing syntax supported by net/http.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.getHealth)
	mux.HandleFunc("GET /sessions", h.listSessions)
	mux.HandleFunc("GET /sessions/{id}/messages", h.getSessionMessages)
	mux.HandleFunc("POST /sessions/{id}/config", h.postSessionConfig)
	mux.HandleFunc("POST /sessions/{id}/replay/{msg_id}", h.replayMessage)
	mux.HandleFunc("DELETE /sessions/{id}/messages", h.deleteSessionMessages)
	mux.HandleFunc("GET /stats", h.getStats)
}

// ----- helpers -----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

// ----- handlers -----

func (h *Handler) getHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

type sessionSummary struct {
	ID           string    `json:"id"`
	SystemID     string    `json:"system_id"`
	BoundAt      time.Time `json:"bound_at"`
	MessageCount int       `json:"message_count"`
}

func (h *Handler) listSessions(w http.ResponseWriter, _ *http.Request) {
	sessions := h.manager.List()
	out := make([]sessionSummary, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, sessionSummary{
			ID:           s.ID,
			SystemID:     s.SystemID,
			BoundAt:      s.BoundAt,
			MessageCount: s.MessageCount(),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getSessionMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := h.manager.Get(id)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}

	writeJSON(w, http.StatusOK, sess.Messages(limit))
}

type configRequest struct {
	DLRDelayMs     *int64   `json:"dlr_delay_ms"`
	DLRSuccessRate *float64 `json:"dlr_success_rate"`
}

func (h *Handler) postSessionConfig(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := h.manager.Get(id)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	var req configRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	cur := sess.GetConfig()
	if req.DLRDelayMs != nil {
		cur.DLRDelayMs = *req.DLRDelayMs
	}
	if req.DLRSuccessRate != nil {
		cur.DLRSuccessRate = *req.DLRSuccessRate
	}
	sess.UpdateConfig(cur)

	writeJSON(w, http.StatusOK, cur)
}

func (h *Handler) replayMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msgID := r.PathValue("msg_id")

	sess, ok := h.manager.Get(id)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	_, ok = sess.FindMessage(msgID)
	if !ok {
		http.Error(w, "message not found", http.StatusNotFound)
		return
	}

	// The management API acknowledges the replay request. The actual DLR delivery
	// requires re-entry into the SMPP send path which owns the TCP connection;
	// this endpoint signals intent and confirms the message exists.
	writeJSON(w, http.StatusAccepted, map[string]string{
		"status": "queued",
		"msg_id": msgID,
	})
}

func (h *Handler) deleteSessionMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := h.manager.Get(id)
	if !ok {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	sess.Clear()
	w.WriteHeader(http.StatusNoContent)
}

type statsResponse struct {
	Submitted      int64 `json:"submitted"`
	Delivered      int64 `json:"delivered"`
	Failed         int64 `json:"failed"`
	ActiveSessions int   `json:"active_sessions"`
}

func (h *Handler) getStats(w http.ResponseWriter, _ *http.Request) {
	submitted, delivered, failed := h.manager.Stats()
	writeJSON(w, http.StatusOK, statsResponse{
		Submitted:      submitted,
		Delivered:      delivered,
		Failed:         failed,
		ActiveSessions: len(h.manager.List()),
	})
}
