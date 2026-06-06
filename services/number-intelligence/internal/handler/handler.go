package handler

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/smshub/number-intelligence/internal/mccmnc"
	"github.com/smshub/number-intelligence/internal/metrics"
	"github.com/smshub/number-intelligence/internal/normalise"
)

type Handler struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Handler {
	return &Handler{db: db}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/numbers/normalise", h.Normalise)
	mux.HandleFunc("GET /api/numbers/{msisdn}/network", h.NetworkLookup)
	mux.HandleFunc("POST /api/numbers/batch-normalise", h.BatchNormalise)
}

func (h *Handler) Normalise(w http.ResponseWriter, r *http.Request) {
	msisdn := r.URL.Query().Get("msisdn")
	cc := r.URL.Query().Get("country")
	if cc == "" {
		cc = "1"
	}
	e164, err := normalise.Normalise(msisdn, cc)
	if err != nil {
		metrics.NormaliseTotal.WithLabelValues("invalid").Inc()
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	metrics.NormaliseTotal.WithLabelValues("valid").Inc()
	writeJSON(w, map[string]any{
		"msisdn": msisdn,
		"e164":   e164,
		"valid":  true,
	})
}

func (h *Handler) NetworkLookup(w http.ResponseWriter, r *http.Request) {
	msisdn := r.PathValue("msisdn")

	// Look up MNP record from DB
	row := h.db.QueryRow(r.Context(),
		`SELECT mcc, mnc, network_name, country_code, ported_at IS NOT NULL as ported
		   FROM mnp_records WHERE msisdn = $1`, msisdn)

	var mcc, mnc, networkName, countryCode string
	var ported bool
	if err := row.Scan(&mcc, &mnc, &networkName, &countryCode, &ported); err != nil {
		metrics.NetworkLookupTotal.WithLabelValues("not_found").Inc()
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	info, _ := mccmnc.Lookup(mcc, mnc)

	metrics.NetworkLookupTotal.WithLabelValues("found").Inc()
	writeJSON(w, map[string]any{
		"msisdn":       msisdn,
		"mcc":          mcc,
		"mnc":          mnc,
		"network_name": coalesce(info.NetworkName, networkName),
		"country_code": coalesce(info.CountryCode, countryCode),
		"ported":       ported,
	})
}

type batchReq struct {
	Msisdns []string `json:"msisdns"`
	Country string   `json:"country"`
}

func (h *Handler) BatchNormalise(w http.ResponseWriter, r *http.Request) {
	var req batchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if len(req.Msisdns) == 0 {
		http.Error(w, "msisdns required", http.StatusBadRequest)
		return
	}
	if len(req.Msisdns) > 500 {
		http.Error(w, "max 500 msisdns per request", http.StatusBadRequest)
		return
	}
	cc := req.Country
	if cc == "" {
		cc = "1"
	}

	type result struct {
		Msisdn string  `json:"msisdn"`
		E164   *string `json:"e164,omitempty"`
		Valid  bool    `json:"valid"`
		Error  *string `json:"error,omitempty"`
	}

	results := make([]result, 0, len(req.Msisdns))
	for _, m := range req.Msisdns {
		e164, err := normalise.Normalise(m, cc)
		if err != nil {
			errStr := err.Error()
			results = append(results, result{Msisdn: m, Valid: false, Error: &errStr})
		} else {
			results = append(results, result{Msisdn: m, E164: &e164, Valid: true})
		}
	}
	writeJSON(w, map[string]any{"results": results})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func coalesce(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
