package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var ErrInvalidSignature = errors.New("invalid webhook signature")
var ErrProvider = errors.New("payment provider error")

type InitializeRequest struct {
	UserID    string `json:"-"`
	Email     string `json:"email"`
	Amount    int64  `json:"amount"`
	PlanCode  string `json:"plan,omitempty"`
	Reference string `json:"reference"`
}
type InitializeResponse struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
}
type WebhookEvent struct {
	ID        string
	Type      string
	Reference string
	UserID    string
	Email     string
	PlanCode  string
	Status    string
}
type Provider interface {
	Initialize(context.Context, InitializeRequest) (InitializeResponse, error)
	VerifyWebhookSignature([]byte, string) error
	ParseWebhook([]byte) (WebhookEvent, error)
}

type PaystackClient struct {
	SecretKey  string
	BaseURL    string
	HTTPClient *http.Client
}

func (p *PaystackClient) Initialize(ctx context.Context, request InitializeRequest) (InitializeResponse, error) {
	secretKey := strings.TrimSpace(p.SecretKey)
	if secretKey == "" || strings.TrimSpace(p.BaseURL) == "" {
		return InitializeResponse{}, fmt.Errorf("%w: client is not configured", ErrProvider)
	}
	metadata, err := json.Marshal(map[string]string{"maoni_user_id": request.UserID})
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: encode metadata: %v", ErrProvider, err)
	}
	payload := struct {
		Email     string `json:"email"`
		Amount    int64  `json:"amount"`
		Plan      string `json:"plan,omitempty"`
		Reference string `json:"reference"`
		Metadata  string `json:"metadata"`
	}{
		request.Email, 
		request.Amount, 
		request.PlanCode, 
		request.Reference, 
		string(metadata),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: encode request: %v", ErrProvider, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.BaseURL, "/")+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: create request: %v", ErrProvider, err)
	}
	req.Header.Set("Authorization", "Bearer "+secretKey)
	req.Header.Set("Content-Type", "application/json")
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: initialize transaction: %v", ErrProvider, err)
	}
	defer res.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: read response: %v", ErrProvider, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(responseBody, &failure)
		if strings.TrimSpace(failure.Message) != "" {
			return InitializeResponse{}, fmt.Errorf("%w: Paystack returned HTTP %d: %s", ErrProvider, res.StatusCode, failure.Message)
		}
		return InitializeResponse{}, fmt.Errorf("%w: Paystack returned HTTP %d", ErrProvider, res.StatusCode)
	}
	var envelope struct {
		Status  bool               `json:"status"`
		Message string             `json:"message"`
		Data    InitializeResponse `json:"data"`
	}
	if err := json.Unmarshal(responseBody, &envelope); err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: malformed response: %v", ErrProvider, err)
	}
	if !envelope.Status {
		return InitializeResponse{}, fmt.Errorf("%w: %s", ErrProvider, envelope.Message)
	}
	if envelope.Data.AuthorizationURL == "" || envelope.Data.AccessCode == "" || envelope.Data.Reference == "" {
		return InitializeResponse{}, fmt.Errorf("%w: incomplete initialization response", ErrProvider)
	}
	if envelope.Data.Reference != request.Reference {
		return InitializeResponse{}, fmt.Errorf("%w: initialization reference mismatch", ErrProvider)
	}
	return envelope.Data, nil
}
func (p *PaystackClient) VerifyWebhookSignature(body []byte, signature string) error {
	provided, err := hex.DecodeString(strings.TrimSpace(signature))
	secretKey := strings.TrimSpace(p.SecretKey)
	if err != nil || len(provided) == 0 || secretKey == "" {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha512.New, []byte(secretKey))
	_, _ = mac.Write(body)
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return ErrInvalidSignature
	}
	return nil
}
func (p *PaystackClient) ParseWebhook(body []byte) (WebhookEvent, error) {
	var payload struct {
		Event string `json:"event"`
		Data  struct {
			ID        json.Number `json:"id"`
			Reference string      `json:"reference"`
			Status    string      `json:"status"`
			Customer  struct {
				Email string `json:"email"`
			} `json:"customer"`
			Plan struct {
				PlanCode string `json:"plan_code"`
			} `json:"plan"`
			Metadata struct {
				UserID string `json:"maoni_user_id"`
			} `json:"metadata"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: malformed webhook: %v", ErrProvider, err)
	}
	if payload.Event != "charge.success" {
		return WebhookEvent{}, fmt.Errorf("%w: unsupported webhook event %q", ErrProvider, payload.Event)
	}
	event := WebhookEvent{
		ID: "charge.success:" + payload.Data.ID.String(), Type: payload.Event,
		Reference: payload.Data.Reference, UserID: payload.Data.Metadata.UserID,
		Email: payload.Data.Customer.Email, PlanCode: payload.Data.Plan.PlanCode,
		Status: "active",
	}
	if payload.Data.ID.String() == "" || event.Reference == "" || event.UserID == "" || event.PlanCode == "" {
		return WebhookEvent{}, fmt.Errorf("%w: incomplete charge.success webhook", ErrProvider)
	}
	return event, nil
}
