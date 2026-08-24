package payments_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/payments"
)

func TestPaystackInitializeSendsAuthPlanAndUserMetadata(t *testing.T) {
	var (
		gotAuth string
		gotPath string
		payload map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %s", r.Header.Get("Content-Type"))
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": true,
			"data": map[string]any{
				"authorization_url": "https://checkout.paystack.com/abc",
				"access_code":       "code_1",
				"reference":         "maoni_user_1_1",
			},
		})
	}))
	defer srv.Close()

	c := &payments.PaystackClient{SecretKey: "sk_test", BaseURL: srv.URL, HTTPClient: srv.Client()}
	resp, err := c.Initialize(context.Background(), payments.InitializeRequest{
		UserID:    "user_1",
		Email:     "user@example.com",
		Amount:    500000,
		PlanCode:  "PLN_mock",
		Reference: "maoni_user_1_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer sk_test" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotPath != "/transaction/initialize" {
		t.Fatalf("path = %q", gotPath)
	}
	if payload["email"] != "user@example.com" || payload["plan"] != "PLN_mock" || payload["reference"] != "maoni_user_1_1" {
		t.Fatalf("payload %+v", payload)
	}
	meta, _ := payload["metadata"].(map[string]any)
	if meta["user_id"] != "user_1" {
		t.Fatalf("metadata %+v", payload["metadata"])
	}
	if resp.AuthorizationURL == "" || resp.AccessCode != "code_1" || resp.Reference != "maoni_user_1_1" {
		t.Fatalf("unexpected %+v", resp)
	}
}

func TestPaystackInitializeProviderFailures(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"http 500", http.StatusInternalServerError, `{"status":false}`},
		{"declared failure", http.StatusOK, `{"status":false,"message":"Invalid key"}`},
		{"malformed json", http.StatusOK, `{`},
		{"missing data", http.StatusOK, `{"status":true,"data":{}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			c := &payments.PaystackClient{SecretKey: "sk_test", BaseURL: srv.URL, HTTPClient: srv.Client()}
			_, err := c.Initialize(context.Background(), payments.InitializeRequest{Email: "a@b.com", Amount: 1, Reference: "r1"})
			if !errors.Is(err, payments.ErrProvider) {
				t.Fatalf("got %v, want ErrProvider", err)
			}
		})
	}
}

func TestPaystackInitializeNetworkFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	client := srv.Client()
	client.Timeout = 200 * time.Millisecond
	c := &payments.PaystackClient{SecretKey: "sk_test", BaseURL: srv.URL, HTTPClient: client}
	srv.Close()
	_, err := c.Initialize(context.Background(), payments.InitializeRequest{Email: "a@b.com", Amount: 1, Reference: "r1"})
	if !errors.Is(err, payments.ErrProvider) {
		t.Fatalf("got %v, want ErrProvider", err)
	}
}

func TestPaystackVerifyWebhookSignature(t *testing.T) {
	body := []byte(`{"event":"charge.success","data":{"reference":"ref_1"}}`)
	secret := "sk_test"
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))

	c := &payments.PaystackClient{SecretKey: secret}
	if err := c.VerifyWebhookSignature(body, sig); err != nil {
		t.Fatal(err)
	}
	if err := c.VerifyWebhookSignature(body, "deadbeef"); !errors.Is(err, payments.ErrInvalidSignature) {
		t.Fatalf("got %v, want ErrInvalidSignature", err)
	}
	if err := c.VerifyWebhookSignature(body, ""); !errors.Is(err, payments.ErrInvalidSignature) {
		t.Fatalf("empty sig: %v", err)
	}
}

func TestPaystackParseWebhookChargeSuccess(t *testing.T) {
	c := &payments.PaystackClient{}
	body := []byte(`{
		"event":"charge.success",
		"data":{
			"id": 42,
			"reference":"maoni_user_1_1",
			"status":"success",
			"customer":{"email":"payer@example.com"},
			"plan":{"plan_code":"PLN_mock"},
			"metadata":{"user_id":"user_1"}
		}
	}`)
	event, err := c.ParseWebhook(body)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != "42" || event.Type != "charge.success" || event.Reference != "maoni_user_1_1" {
		t.Fatalf("unexpected %+v", event)
	}
	if event.UserID != "user_1" {
		t.Fatalf("user id = %q, want metadata user_id not email", event.UserID)
	}
	if event.Email != "payer@example.com" || event.PlanCode != "PLN_mock" || event.Status != "success" {
		t.Fatalf("unexpected %+v", event)
	}
}

func TestPaystackParseWebhookRejectsMalformedPayload(t *testing.T) {
	c := &payments.PaystackClient{}
	if _, err := c.ParseWebhook([]byte(`{`)); !errors.Is(err, payments.ErrProvider) {
		t.Fatalf("got %v, want ErrProvider", err)
	}
	if _, err := c.ParseWebhook([]byte(`{"event":"charge.success","data":{}}`)); !errors.Is(err, payments.ErrProvider) {
		t.Fatalf("missing reference: %v", err)
	}
}
