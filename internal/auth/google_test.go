package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGoogleVerifier_Verify(t *testing.T) {
	// Create a mock tokeninfo server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("id_token")
		if token == "bad-token" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error_description": "Invalid Value"})
			return
		}

		if token == "good-token" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"aud":            "my-client-id",
				"iss":            "accounts.google.com",
				"exp":            "253402300799", // Year 9999
				"email":          "test@example.com",
				"email_verified": "true",
				"sub":            "google-12345",
				"name":           "Test User",
			})
			return
		}
		
		if token == "expired-token" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"aud":            "my-client-id",
				"iss":            "accounts.google.com",
				"exp":            "1000000000", // Year 2001
				"email":          "test@example.com",
				"email_verified": "true",
				"sub":            "google-12345",
			})
			return
		}

		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	verifier := &GoogleVerifier{
		ClientID:     "my-client-id",
		TokenInfoURL: srv.URL,
		HTTPClient:   srv.Client(),
	}

	ctx := context.Background()

	t.Run("Valid Token", func(t *testing.T) {
		id, err := verifier.Verify(ctx, "good-token")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Subject != "google-12345" || id.Email != "test@example.com" {
			t.Errorf("got unexpected identity: %+v", id)
		}
	})

	t.Run("Invalid Token", func(t *testing.T) {
		_, err := verifier.Verify(ctx, "bad-token")
		if err == nil {
			t.Fatal("expected error for bad token")
		}
	})

	t.Run("Expired Token", func(t *testing.T) {
		_, err := verifier.Verify(ctx, "expired-token")
		if err == nil {
			t.Fatal("expected error for expired token")
		}
	})
	
	t.Run("Empty Token", func(t *testing.T) {
		_, err := verifier.Verify(ctx, "")
		if err == nil {
			t.Fatal("expected error for empty token")
		}
	})
}
