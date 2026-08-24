package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/auth"
)

func TestGoogleVerifier_Verify(t *testing.T) {
	const testClientID = "my-google-client-id.apps.googleusercontent.com"

	tests := []struct {
		name           string
		idToken        string
		serverResponse int
		serverBody     string
		delay          time.Duration
		cancelCtx      bool
		wantErr        error
		wantIdentity   *auth.Identity
	}{
		{
			name:           "Success - Valid Token and Claims",
			idToken:        "valid-token",
			serverResponse: http.StatusOK,
			serverBody: `{
				"aud": "` + testClientID + `",
				"iss": "https://accounts.google.com",
				"sub": "google-user-12345",
				"email": "user@example.com",
				"email_verified": "true",
				"name": "Jane Doe",
				"exp": "` + strconv.FormatInt(time.Now().Add(1*time.Hour).Unix(), 10) + `"
			}`,
			wantErr: nil,
			wantIdentity: &auth.Identity{
				Subject: "google-user-12345",
				Email:   "user@example.com",
				Name:    "Jane Doe",
			},
		},
		{
			name:    "Error - Empty Token",
			idToken: "   ",
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:           "Error - Provider Returns 400 Bad Token",
			idToken:        "invalid-token",
			serverResponse: http.StatusBadRequest,
			serverBody:     `{"error": "invalid_token", "error_description": "Invalid Value"}`,
			wantErr:        auth.ErrInvalidToken,
		},
		{
			name:           "Error - Mismatched Audience",
			idToken:        "wrong-aud-token",
			serverResponse: http.StatusOK,
			serverBody: `{
				"aud": "wrong-client-id",
				"iss": "https://accounts.google.com",
				"sub": "12345",
				"email": "user@example.com",
				"email_verified": true,
				"exp": "` + strconv.FormatInt(time.Now().Add(1*time.Hour).Unix(), 10) + `"
			}`,
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:           "Error - Expired Token",
			idToken:        "expired-token",
			serverResponse: http.StatusOK,
			serverBody: `{
				"aud": "` + testClientID + `",
				"iss": "https://accounts.google.com",
				"sub": "12345",
				"email": "user@example.com",
				"email_verified": true,
				"exp": "` + strconv.FormatInt(time.Now().Add(-1*time.Hour).Unix(), 10) + `"
			}`,
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:           "Error - Unverified Email",
			idToken:        "unverified-email-token",
			serverResponse: http.StatusOK,
			serverBody: `{
				"aud": "` + testClientID + `",
				"iss": "https://accounts.google.com",
				"sub": "12345",
				"email": "user@example.com",
				"email_verified": false,
				"exp": "` + strconv.FormatInt(time.Now().Add(1*time.Hour).Unix(), 10) + `"
			}`,
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:           "Error - Missing Subject (sub)",
			idToken:        "no-sub-token",
			serverResponse: http.StatusOK,
			serverBody: `{
				"aud": "` + testClientID + `",
				"iss": "https://accounts.google.com",
				"sub": "",
				"email": "user@example.com",
				"email_verified": true,
				"exp": "` + strconv.FormatInt(time.Now().Add(1*time.Hour).Unix(), 10) + `"
			}`,
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:           "Error - Provider 500 Server Error",
			idToken:        "valid-token",
			serverResponse: http.StatusInternalServerError,
			serverBody:     `Internal Error`,
			wantErr:        auth.ErrProviderUnavailable,
		},
		{
			name:           "Error - Request Timeout / Context Canceled",
			idToken:        "timeout-token",
			serverResponse: http.StatusOK,
			serverBody:     `{}`,
			delay:          100 * time.Millisecond,
			cancelCtx:      true,
			wantErr:        auth.ErrProviderUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var serverURL string
			var httpClient *http.Client

			if tt.serverResponse != 0 {
				ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tt.delay > 0 {
						time.Sleep(tt.delay)
					}
					w.WriteHeader(tt.serverResponse)
					_, _ = w.Write([]byte(tt.serverBody))
				}))
				defer ts.Close()

				serverURL = ts.URL
				httpClient = ts.Client()
			}

			verifier := &auth.GoogleVerifier{
				ClientID:     testClientID,
				TokenInfoURL: serverURL,
				HTTPClient:   httpClient,
			}

			ctx := context.Background()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
			}

			identity, err := verifier.Verify(ctx, tt.idToken)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error wrapping %v, got %v", tt.wantErr, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				// Compare dereferenced values instead of pointer memory addresses
				if (identity == nil && tt.wantIdentity != nil) || (identity != nil && tt.wantIdentity == nil) {
					t.Fatalf("got identity %v, want %v", identity, tt.wantIdentity)
				}
				if identity != nil && tt.wantIdentity != nil && *identity != *tt.wantIdentity {
					t.Errorf("got identity %+v, want %+v", *identity, *tt.wantIdentity)
				}
			}
		})
	}
}
