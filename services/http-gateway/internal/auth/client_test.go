package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestServer(t *testing.T, status int, body interface{}) (*httptest.Server, *int) {
	t.Helper()
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if body != nil {
			json.NewEncoder(w).Encode(body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestValidate_CacheHit(t *testing.T) {
	srv, hits := newTestServer(t, http.StatusOK, map[string]string{
		"tenant_id": "tenant-abc",
		"scopes":    "send",
	})

	client := NewClient(srv.URL, 10*time.Second)

	claims1, err := client.Validate(context.Background(), "key-1")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	claims2, err := client.Validate(context.Background(), "key-1")
	if err != nil {
		t.Fatalf("second call: %v", err)
	}
	if *hits != 1 {
		t.Errorf("expected 1 server hit, got %d", *hits)
	}
	if claims1.TenantID != "tenant-abc" || claims2.TenantID != "tenant-abc" {
		t.Errorf("unexpected tenant: %s / %s", claims1.TenantID, claims2.TenantID)
	}
}

func TestValidate_InvalidKey(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusUnauthorized, nil)

	client := NewClient(srv.URL, 10*time.Second)
	_, err := client.Validate(context.Background(), "bad-key")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if err != ErrInvalidAPIKey {
		t.Errorf("expected ErrInvalidAPIKey, got %v", err)
	}
}

func TestValidate_ServiceDown(t *testing.T) {
	// Point to a port nothing is listening on.
	client := NewClient("http://127.0.0.1:19999", 10*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := client.Validate(ctx, "any-key")
	if err == nil {
		t.Fatal("expected error when service is down, got nil")
	}
}

func TestValidate_CacheTTL(t *testing.T) {
	srv, hits := newTestServer(t, http.StatusOK, map[string]string{
		"tenant_id": "tenant-xyz",
		"scopes":    "send",
	})

	// Very short TTL so the entry expires quickly.
	client := NewClient(srv.URL, 10*time.Millisecond)

	_, err := client.Validate(context.Background(), "key-ttl")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	if *hits != 1 {
		t.Errorf("expected 1 hit after first call, got %d", *hits)
	}

	// Wait for TTL to expire.
	time.Sleep(20 * time.Millisecond)

	_, err = client.Validate(context.Background(), "key-ttl")
	if err != nil {
		t.Fatalf("second call after TTL: %v", err)
	}
	if *hits != 2 {
		t.Errorf("expected 2 server hits after TTL expiry, got %d", *hits)
	}
}
