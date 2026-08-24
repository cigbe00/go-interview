package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/auth"
)

const testClientID = "test-google-client-id"

func TestGoogleVerifierAcceptsValidToken(t *testing.T) {
	var gotToken string
	v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.URL.Query().Get("id_token")
		writeJSON(w, http.StatusOK, validTokenInfo(nil))
	})

	id, err := v.Verify(context.Background(), "id-token")
	if err != nil {
		t.Fatal(err)
	}
	if gotToken != "id-token" {
		t.Fatalf("id_token query = %q", gotToken)
	}
	if id.Subject != "google-sub-1" || id.Email != "user@example.com" || id.Name != "Test User" {
		t.Fatalf("unexpected identity %+v", id)
	}
}

func TestGoogleVerifierRejectsEmptyToken(t *testing.T) {
	v := &auth.GoogleVerifier{ClientID: testClientID, TokenInfoURL: "http://127.0.0.1:1", HTTPClient: &http.Client{Timeout: time.Second}}
	_, err := v.Verify(context.Background(), "  ")
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("got %v, want ErrInvalidToken", err)
	}
}

func TestGoogleVerifierValidationErrors(t *testing.T) {
	tests := []struct {
		name string
		mod  func(map[string]any)
	}{
		{"wrong audience", func(m map[string]any) { m["aud"] = "other-client" }},
		{"wrong issuer", func(m map[string]any) { m["iss"] = "https://evil.example" }},
		{"expired", func(m map[string]any) { m["exp"] = strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10) }},
		{"missing exp", func(m map[string]any) { delete(m, "exp") }},
		{"missing sub", func(m map[string]any) { m["sub"] = "" }},
		{"missing email", func(m map[string]any) { m["email"] = "" }},
		{"unverified email", func(m map[string]any) { m["email_verified"] = "false" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusOK, validTokenInfo(tt.mod))
			})
			_, err := v.Verify(context.Background(), "id-token")
			if !errors.Is(err, auth.ErrInvalidToken) {
				t.Fatalf("got %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestGoogleVerifierAcceptsIssuerWithoutScheme(t *testing.T) {
	v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, validTokenInfo(func(m map[string]any) {
			m["iss"] = "accounts.google.com"
		}))
	})
	if _, err := v.Verify(context.Background(), "id-token"); err != nil {
		t.Fatal(err)
	}
}

func TestGoogleVerifierAcceptsBoolEmailVerified(t *testing.T) {
	v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, validTokenInfo(func(m map[string]any) {
			m["email_verified"] = true
		}))
	})
	if _, err := v.Verify(context.Background(), "id-token"); err != nil {
		t.Fatal(err)
	}
}

func TestGoogleVerifierInvalidTokenStatus(t *testing.T) {
	v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"invalid_token"}`, http.StatusBadRequest)
	})
	_, err := v.Verify(context.Background(), "id-token")
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("got %v, want ErrInvalidToken", err)
	}
}

func TestGoogleVerifierProviderFailureStatus(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusTooManyRequests, http.StatusRequestTimeout} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "unavailable", status)
			})
			_, err := v.Verify(context.Background(), "id-token")
			if !errors.Is(err, auth.ErrProviderUnavailable) {
				t.Fatalf("status %d: got %v, want ErrProviderUnavailable", status, err)
			}
		})
	}
}

func TestGoogleVerifierMalformedJSON(t *testing.T) {
	v := newVerifier(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{"))
	})
	_, err := v.Verify(context.Background(), "id-token")
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("got %v, want ErrInvalidToken", err)
	}
}

func TestGoogleVerifierNetworkFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	client := srv.Client()
	client.Timeout = 200 * time.Millisecond
	v := &auth.GoogleVerifier{ClientID: testClientID, TokenInfoURL: srv.URL, HTTPClient: client}
	srv.Close()

	_, err := v.Verify(context.Background(), "id-token")
	if !errors.Is(err, auth.ErrProviderUnavailable) {
		t.Fatalf("got %v, want ErrProviderUnavailable", err)
	}
}

func TestGoogleVerifierMissingClientID(t *testing.T) {
	v := &auth.GoogleVerifier{TokenInfoURL: "http://127.0.0.1:1"}
	_, err := v.Verify(context.Background(), "id-token")
	if !errors.Is(err, auth.ErrProviderUnavailable) {
		t.Fatalf("got %v, want ErrProviderUnavailable", err)
	}
}

func newVerifier(t *testing.T, h http.HandlerFunc) *auth.GoogleVerifier {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &auth.GoogleVerifier{
		ClientID:     testClientID,
		TokenInfoURL: srv.URL,
		HTTPClient:   srv.Client(),
	}
}

func validTokenInfo(mod func(map[string]any)) map[string]any {
	m := map[string]any{
		"aud":            testClientID,
		"iss":            "https://accounts.google.com",
		"sub":            "google-sub-1",
		"email":          "user@example.com",
		"email_verified": "true",
		"name":           "Test User",
		"exp":            strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10),
	}
	if mod != nil {
		mod(m)
	}
	return m
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
