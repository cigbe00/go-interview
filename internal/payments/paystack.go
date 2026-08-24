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

const (
	defaultPaystackTimeout = 5 * time.Second
	maxPaystackBody        = 64 << 10
)

type initializePayload struct {
	Email     string         `json:"email"`
	Amount    int64          `json:"amount"`
	Reference string         `json:"reference"`
	Plan      string         `json:"plan,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type initializeAPIResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		AuthorizationURL string `json:"authorization_url"`
		AccessCode       string `json:"access_code"`
		Reference        string `json:"reference"`
	} `json:"data"`
}

type webhookPayload struct {
	Event string `json:"event"`
	Data  struct {
		ID        json.Number `json:"id"`
		Reference string      `json:"reference"`
		Status    string      `json:"status"`
		Customer  struct {
			Email string `json:"email"`
		} `json:"customer"`
		Plan     json.RawMessage `json:"plan"`
		PlanCode string          `json:"plan_code"`
		Metadata json.RawMessage `json:"metadata"`
	} `json:"data"`
}

func (p *PaystackClient) Initialize(ctx context.Context, req InitializeRequest) (InitializeResponse, error) {
	if strings.TrimSpace(p.SecretKey) == "" {
		return InitializeResponse{}, fmt.Errorf("%w: missing secret key", ErrProvider)
	}

	payload := initializePayload{
		Email:     req.Email,
		Amount:    req.Amount,
		Reference: req.Reference,
		Plan:      req.PlanCode,
	}
	if req.UserID != "" {
		payload.Metadata = map[string]any{"user_id": req.UserID}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}

	endpoint := strings.TrimRight(p.baseURL(), "/") + "/transaction/initialize"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.SecretKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient().Do(httpReq)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPaystackBody+1))
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}
	if len(raw) > maxPaystackBody {
		return InitializeResponse{}, ErrProvider
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return InitializeResponse{}, fmt.Errorf("%w: unexpected status %d", ErrProvider, resp.StatusCode)
	}

	var parsed initializeAPIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: malformed response", ErrProvider)
	}
	if !parsed.Status {
		msg := parsed.Message
		if msg == "" {
			msg = "provider declared failure"
		}
		return InitializeResponse{}, fmt.Errorf("%w: %s", ErrProvider, msg)
	}
	if parsed.Data.AuthorizationURL == "" || parsed.Data.AccessCode == "" || parsed.Data.Reference == "" {
		return InitializeResponse{}, fmt.Errorf("%w: missing required response data", ErrProvider)
	}
	return InitializeResponse{
		AuthorizationURL: parsed.Data.AuthorizationURL,
		AccessCode:       parsed.Data.AccessCode,
		Reference:        parsed.Data.Reference,
	}, nil
}

func (p *PaystackClient) VerifyWebhookSignature(body []byte, sig string) error {
	if strings.TrimSpace(p.SecretKey) == "" || strings.TrimSpace(sig) == "" {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha512.New, []byte(p.SecretKey))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.ToLower(expected)), []byte(strings.ToLower(sig))) {
		return ErrInvalidSignature
	}
	return nil
}

func (p *PaystackClient) ParseWebhook(body []byte) (WebhookEvent, error) {
	var payload webhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return WebhookEvent{}, fmt.Errorf("%w: malformed webhook", ErrProvider)
	}
	if strings.TrimSpace(payload.Event) == "" || strings.TrimSpace(payload.Data.Reference) == "" {
		return WebhookEvent{}, fmt.Errorf("%w: missing required webhook fields", ErrProvider)
	}
	id := strings.TrimSpace(payload.Data.ID.String())
	if id == "" {
		id = payload.Event + ":" + payload.Data.Reference
	}
	return WebhookEvent{
		ID:        id,
		Type:      payload.Event,
		Reference: payload.Data.Reference,
		UserID:    metadataUserID(payload.Data.Metadata),
		Email:     payload.Data.Customer.Email,
		PlanCode:  webhookPlanCode(payload.Data.Plan, payload.Data.PlanCode),
		Status:    payload.Data.Status,
	}, nil
}

func (p *PaystackClient) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return &http.Client{Timeout: defaultPaystackTimeout}
}

func (p *PaystackClient) baseURL() string {
	if u := strings.TrimSpace(p.BaseURL); u != "" {
		return u
	}
	return "https://api.paystack.co"
}

func metadataUserID(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var meta struct {
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return ""
	}
	return meta.UserID
}

func webhookPlanCode(plan json.RawMessage, fallback string) string {
	if fallback != "" {
		return fallback
	}
	if len(plan) == 0 {
		return ""
	}
	var asString string
	if err := json.Unmarshal(plan, &asString); err == nil {
		return asString
	}
	var asObj struct {
		PlanCode string `json:"plan_code"`
	}
	if err := json.Unmarshal(plan, &asObj); err == nil {
		return asObj.PlanCode
	}
	return ""
}
