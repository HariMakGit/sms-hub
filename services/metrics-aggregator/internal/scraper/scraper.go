package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Sample is a single time-series data point from a Prometheus instant query.
type Sample struct {
	Labels    map[string]string
	Value     float64
	Timestamp int64
}

// Scraper queries Prometheus instant-query API.
type Scraper struct {
	prometheusURL string
	client        *http.Client
}

func New(prometheusURL string) *Scraper {
	return &Scraper{
		prometheusURL: prometheusURL,
		client:        &http.Client{Timeout: 10 * time.Second},
	}
}

// QueryInstant executes a PromQL instant query and returns all vector samples.
func (s *Scraper) QueryInstant(ctx context.Context, query string) ([]Sample, error) {
	endpoint := s.prometheusURL + "/api/v1/query"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("query", query)
	req.URL.RawQuery = q.Encode()

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("prometheus query: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("prometheus returned %d", resp.StatusCode)
	}

	var apiResp struct {
		Status string `json:"status"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []struct {
				Metric map[string]string `json:"metric"`
				Value  [2]json.RawMessage `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode prometheus response: %w", err)
	}
	if apiResp.Status != "success" {
		return nil, fmt.Errorf("prometheus status: %s", apiResp.Status)
	}

	samples := make([]Sample, 0, len(apiResp.Data.Result))
	for _, r := range apiResp.Data.Result {
		var ts float64
		_ = json.Unmarshal(r.Value[0], &ts)
		var valStr string
		_ = json.Unmarshal(r.Value[1], &valStr)
		val, _ := strconv.ParseFloat(valStr, 64)
		samples = append(samples, Sample{
			Labels:    r.Metric,
			Value:     val,
			Timestamp: int64(ts),
		})
	}
	return samples, nil
}
