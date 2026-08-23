package payments

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPaystackClient_Initialize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		
		if body["email"] == "test@example.com" {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(paystackInitResponse{
				Status:  true,
				Message: "Authorization URL created",
				Data: InitializeResponse{
					AuthorizationURL: "https://checkout.paystack.com/xxx",
					AccessCode:       "xxx",
					Reference:        body["reference"].(string),
				},
			})
			return
		}
		
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	client := &PaystackClient{
		SecretKey:  "secret123",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	}

	ctx := context.Background()

	t.Run("Success", func(t *testing.T) {
		req := InitializeRequest{
			UserID:    "user_123",
			Email:     "test@example.com",
			Amount:    5000,
			Reference: "ref123",
		}
		
		resp, err := client.Initialize(ctx, req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if resp.Reference != "ref123" {
			t.Errorf("expected ref123, got %s", resp.Reference)
		}
	})

	t.Run("Unauthorized", func(t *testing.T) {
		badClient := &PaystackClient{
			SecretKey:  "wrong",
			BaseURL:    srv.URL,
			HTTPClient: srv.Client(),
		}
		
		req := InitializeRequest{Email: "test@example.com"}
		_, err := badClient.Initialize(ctx, req)
		if err == nil {
			t.Fatal("expected error with bad key")
		}
	})
}

func TestPaystackClient_VerifyWebhookSignature(t *testing.T) {
	client := &PaystackClient{SecretKey: "secret"}
	
	body := []byte(`{"event":"charge.success"}`)
	// HMAC SHA512 of body using key "secret"
	// Computed: 631a0e0e31e5058fcde0044bd833cd647cbf105e4fcb2b85cb79c6d482d8c97dddbdecfbf9f0f62bd405e3240e34c9c106b129840ebcf540c1737e4fb469df5d
	validSig := "631a0e0e31e5058fcde0044bd833cd647cbf105e4fcb2b85cb79c6d482d8c97dddbdecfbf9f0f62bd405e3240e34c9c106b129840ebcf540c1737e4fb469df5d"
	
	if err := client.VerifyWebhookSignature(body, validSig); err != nil {
		t.Errorf("valid signature failed: %v", err)
	}
	
	if err := client.VerifyWebhookSignature(body, "invalidsig"); err == nil {
		t.Error("invalid signature should have failed")
	}
}

func TestPaystackClient_ParseWebhook(t *testing.T) {
	client := &PaystackClient{}
	
	body := []byte(`{
		"event": "charge.success",
		"data": {
			"id": 12345,
			"reference": "maoni_user123_999999",
			"status": "success",
			"customer": {
				"email": "test@example.com"
			},
			"plan": {
				"plan_code": "PLN_xxx"
			},
			"metadata": {
				"maoni_user_id": "user_xyz"
			}
		}
	}`)
	
	evt, err := client.ParseWebhook(body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if evt.ID != "12345" {
		t.Errorf("expected ID '12345', got %s", evt.ID)
	}
	if evt.Type != "charge.success" {
		t.Errorf("expected charge.success, got %s", evt.Type)
	}
	// The explicit metadata has priority
	if evt.UserID != "user_xyz" {
		t.Errorf("expected UserID 'user_xyz', got %s", evt.UserID)
	}
	if evt.Email != "test@example.com" {
		t.Errorf("expected test@example.com, got %s", evt.Email)
	}
}
