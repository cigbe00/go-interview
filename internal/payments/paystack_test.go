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

func TestPaystackInitialize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/transaction/initialize" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-secret" {
			t.Fatalf("unexpected authorization header %q", got)
		}
		var body struct {
			Email, Plan, Reference string
			Amount                 int64
			Metadata               string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		var metadata map[string]string
		if err := json.Unmarshal([]byte(body.Metadata), &metadata); err != nil {
			t.Fatalf("metadata is not stringified JSON: %v", err)
		}
		if body.Plan != "PLN_x" || metadata["maoni_user_id"] != "user_1" {
			t.Fatalf("correlation data not sent: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":true,"data":{"authorization_url":"https://pay.test","access_code":"code","reference":"ref_1"}}`))
	}))
	defer server.Close()

	client := payments.PaystackClient{SecretKey: "test-secret", BaseURL: server.URL, HTTPClient: &http.Client{Timeout: time.Second}}
	response, err := client.Initialize(context.Background(), payments.InitializeRequest{UserID: "user_1", Email: "u@example.com", Amount: 5000, PlanCode: "PLN_x", Reference: "ref_1"})
	if err != nil || response.Reference != "ref_1" {
		t.Fatalf("unexpected result: %+v, %v", response, err)
	}
}

func TestPaystackInitializeRejectsBadResponses(t *testing.T) {
	tests := []struct {
		name, body string
		status     int
	}{
		{"http error", `{}`, http.StatusBadGateway},
		{"provider failure", `{"status":false,"message":"declined"}`, http.StatusOK},
		{"malformed JSON", `{`, http.StatusOK},
		{"missing data", `{"status":true,"data":{}}`, http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			client := payments.PaystackClient{SecretKey: "secret", BaseURL: server.URL, HTTPClient: server.Client()}
			_, err := client.Initialize(context.Background(), payments.InitializeRequest{UserID: "u", Email: "e@example.com", Amount: 1, Reference: "ref"})
			if !errors.Is(err, payments.ErrProvider) {
				t.Fatalf("expected provider error, got %v", err)
			}
		})
	}
}

func TestPaystackWebhookSignatureAndParsing(t *testing.T) {
	body := []byte(`{"event":"charge.success","data":{"id":42,"reference":"ref_1","status":"success","customer":{"email":"u@example.com"},"plan":{"plan_code":"PLN_x"},"metadata":{"maoni_user_id":"user_1"}}}`)
	mac := hmac.New(sha512.New, []byte("secret"))
	_, _ = mac.Write(body)
	signature := hex.EncodeToString(mac.Sum(nil))
	client := payments.PaystackClient{SecretKey: "secret"}
	if err := client.VerifyWebhookSignature(body, signature); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(client.VerifyWebhookSignature(body, "bad"), payments.ErrInvalidSignature) {
		t.Fatal("expected invalid signature")
	}
	event, err := client.ParseWebhook(body)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != "charge.success:42" || event.UserID != "user_1" || event.Status != "active" {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestPaystackWebhookRejectsUnsafePayloads(t *testing.T) {
	client := payments.PaystackClient{}
	for _, body := range []string{
		`{`,
		`{"event":"subscription.disable","data":{}}`,
		`{"event":"charge.success","data":{"id":1,"reference":"ref"}}`,
	} {
		if _, err := client.ParseWebhook([]byte(body)); !errors.Is(err, payments.ErrProvider) {
			t.Fatalf("expected provider error for %s, got %v", body, err)
		}
	}
}
