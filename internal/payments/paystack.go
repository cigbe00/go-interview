package payments

import (
	"context"
	"errors"
	"net/http"
	"bytes"
	"encoding/json"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
)

var ErrNotImplemented = errors.New("paystack integration not implemented")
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

func (p *PaystackClient) Initialize(ctx context.Context, req InitializeRequest) (InitializeResponse, error) {
	body, err := json.Marshal(map[string]interface{}{
		"email":     req.Email,
		"amount":    req.Amount,
		"plan":      req.PlanCode,
		"reference": req.Reference,
		"metadata":  map[string]string{"user_id": req.UserID},
	})
	if err != nil {
		return InitializeResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return InitializeResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.SecretKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.HTTPClient.Do(httpReq)
	if err != nil {
		return InitializeResponse{}, ErrProvider
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return InitializeResponse{}, ErrProvider
	}

	var parsed struct {
		Status  bool `json:"status"`
		Data    struct {
			AuthorizationURL string `json:"authorization_url"`
			AccessCode       string `json:"access_code"`
			Reference        string `json:"reference"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return InitializeResponse{}, ErrProvider
	}
	if !parsed.Status {
		return InitializeResponse{}, ErrProvider
	}

	return InitializeResponse{
		AuthorizationURL: parsed.Data.AuthorizationURL,
		AccessCode:       parsed.Data.AccessCode,
		Reference:        parsed.Data.Reference,
	}, nil
}

func (p *PaystackClient) VerifyWebhookSignature(body []byte, signature string) error {
	mac := hmac.New(sha512.New, []byte(p.SecretKey))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return ErrInvalidSignature
	}
	return nil
}

func (p *PaystackClient) ParseWebhook(body []byte) (WebhookEvent, error) {
	var payload struct {
		Event string `json:"event"`
		Data  struct {
			ID        interface{} `json:"id"`
			Reference string      `json:"reference"`
			Status    string      `json:"status"`
			Customer  struct {
				Email string `json:"email"`
			} `json:"customer"`
			Metadata struct {
				UserID   string `json:"user_id"`
				PlanCode string `json:"plan_code"`
			} `json:"metadata"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return WebhookEvent{}, ErrProvider
	}

	return WebhookEvent{
		ID:        fmt.Sprintf("%v", payload.Data.ID),
		Type:      payload.Event,
		Reference: payload.Data.Reference,
		UserID:    payload.Data.Metadata.UserID,
		Email:     payload.Data.Customer.Email,
		PlanCode:  payload.Data.Metadata.PlanCode,
		Status:    payload.Data.Status,
	}, nil
}
