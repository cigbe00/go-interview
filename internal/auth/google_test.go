package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"fmt"

	"github.com/maoni/backend-takehome/internal/auth"
)

func TestGoogleVerifier_ValidToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"sub":            "12345",
			"email":          "user@example.com",
			"email_verified": "true",
			"aud":            "my-client-id",
			"iss":            "https://accounts.google.com",
			"exp":            fmt.Sprintf("%d", time.Now().Add(time.Hour).Unix()),
			"name":           "Test User",
		})
	}))
	defer srv.Close()

	v := &auth.GoogleVerifier{
		ClientID:     "my-client-id",
		TokenInfoURL: srv.URL,
		HTTPClient:   srv.Client(),
	}

	id, err := v.Verify(context.Background(), "some-token")
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if id.Subject != "12345" {
		t.Fatalf("unexpected subject: %s", id.Subject)
	}
}

func TestGoogleVerifier_WrongAudience(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"sub":            "12345",
			"email":          "user@example.com",
			"email_verified": "true",
			"aud":            "wrong-client-id",
			"iss":            "https://accounts.google.com",
			"exp":            fmt.Sprintf("%d", time.Now().Add(time.Hour).Unix()),
			"name":           "Test User",
		})
	}))
	defer srv.Close()

	v := &auth.GoogleVerifier{
		ClientID:     "my-client-id",
		TokenInfoURL: srv.URL,
		HTTPClient:   srv.Client(),
	}

	_, err := v.Verify(context.Background(), "some-token")
	if err != auth.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got: %v", err)
	}
}

func TestGoogleVerifier_ExpiredToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"sub":            "12345",
			"email":          "user@example.com",
			"email_verified": "true",
			"aud":            "my-client-id",
			"iss":            "https://accounts.google.com",
			"exp":            fmt.Sprintf("%d", time.Now().Add(-time.Hour).Unix()),
			"name":           "Test User",
		})
	}))
	defer srv.Close()

	v := &auth.GoogleVerifier{
		ClientID:     "my-client-id",
		TokenInfoURL: srv.URL,
		HTTPClient:   srv.Client(),
	}

	_, err := v.Verify(context.Background(), "some-token")
	if err != auth.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got: %v", err)
	}
}
