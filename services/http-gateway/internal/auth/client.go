package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ErrInvalidAPIKey is returned when the auth service rejects the key.
var ErrInvalidAPIKey = errors.New("invalid API key")

// Claims holds the tenant and scope information returned by the auth service.
type Claims struct {
	TenantID string
	Scopes   string
}

type cacheEntry struct {
	claims    Claims
	expiresAt time.Time
}

// Client validates API keys against the auth service with an in-process cache.
type Client struct {
	baseURL string
	ttl     time.Duration
	mu      sync.RWMutex
	cache   map[string]cacheEntry
	http    *http.Client
}

// NewClient creates a new auth Client.
// baseURL is the base URL of the auth service (e.g. "http://auth-service:8080").
// ttl is how long a successful validation result is cached.
func NewClient(baseURL string, ttl time.Duration) *Client {
	return &Client{
		baseURL: baseURL,
		ttl:     ttl,
		cache:   make(map[string]cacheEntry),
		http:    &http.Client{Timeout: 5 * time.Second},
	}
}

// Validate checks the given API key against the auth service.
// Results are cached for the configured TTL. Returns ErrInvalidAPIKey on 401.
func (c *Client) Validate(ctx context.Context, apiKey string) (Claims, error) {
	// Fast path: check cache under read lock.
	c.mu.RLock()
	entry, found := c.cache[apiKey]
	c.mu.RUnlock()
	if found && time.Now().Before(entry.expiresAt) {
		return entry.claims, nil
	}

	// Slow path: call the auth service.
	claims, err := c.fetchFromService(ctx, apiKey)
	if err != nil {
		return Claims{}, err
	}

	// Store result under write lock.
	c.mu.Lock()
	c.cache[apiKey] = cacheEntry{
		claims:    claims,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()

	return claims, nil
}

type validateRequest struct {
	APIKey string `json:"api_key"`
}

type validateResponse struct {
	TenantID string `json:"tenant_id"`
	Scopes   string `json:"scopes"`
}

func (c *Client) fetchFromService(ctx context.Context, apiKey string) (Claims, error) {
	body, err := json.Marshal(validateRequest{APIKey: apiKey})
	if err != nil {
		return Claims{}, fmt.Errorf("marshal auth request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/api/api-keys/validate", bytes.NewReader(body))
	if err != nil {
		return Claims{}, fmt.Errorf("create auth request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return Claims{}, fmt.Errorf("auth service request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return Claims{}, ErrInvalidAPIKey
	}
	if resp.StatusCode != http.StatusOK {
		return Claims{}, fmt.Errorf("auth service returned status %d", resp.StatusCode)
	}

	var result validateResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Claims{}, fmt.Errorf("decode auth response: %w", err)
	}

	return Claims{TenantID: result.TenantID, Scopes: result.Scopes}, nil
}
