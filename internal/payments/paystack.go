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
	"net/http"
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
	Metadata  map[string]any `json:"metadata,omitempty"`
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

type paystackInitResponse struct {
	Status  bool               `json:"status"`
	Message string             `json:"message"`
	Data    InitializeResponse `json:"data"`
}

func (p *PaystackClient) Initialize(ctx context.Context, req InitializeRequest) (InitializeResponse, error) {
	if req.Metadata == nil {
		req.Metadata = make(map[string]any)
	}
	req.Metadata["maoni_user_id"] = req.UserID

	body, err := json.Marshal(req)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/transaction/initialize", bytes.NewReader(body))
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.SecretKey)
	httpReq.Header.Set("Content-Type", "application/json")

	client := p.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: %v", ErrProvider, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return InitializeResponse{}, fmt.Errorf("%w: status %d", ErrProvider, resp.StatusCode)
	}

	var initResp paystackInitResponse
	if err := json.NewDecoder(resp.Body).Decode(&initResp); err != nil {
		return InitializeResponse{}, fmt.Errorf("%w: decode response: %v", ErrProvider, err)
	}

	if !initResp.Status {
		return InitializeResponse{}, fmt.Errorf("%w: provider returned false status: %s", ErrProvider, initResp.Message)
	}

	return initResp.Data, nil
}

func (p *PaystackClient) VerifyWebhookSignature(body []byte, sig string) error {
	mac := hmac.New(sha512.New, []byte(p.SecretKey))
	mac.Write(body)
	expectedMAC := hex.EncodeToString(mac.Sum(nil))

	if !hmac.Equal([]byte(sig), []byte(expectedMAC)) {
		return ErrInvalidSignature
	}
	return nil
}

type paystackWebhookPayload struct {
	Event string `json:"event"`
	Data  struct {
		ID        interface{} `json:"id"`
		Reference string      `json:"reference"`
		Status    string      `json:"status"`
		Customer  struct {
			Email string `json:"email"`
		} `json:"customer"`
		Plan struct {
			PlanCode string `json:"plan_code"`
		} `json:"plan"`
	} `json:"data"`
}

func (p *PaystackClient) ParseWebhook(body []byte) (WebhookEvent, error) {
	var payload paystackWebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return WebhookEvent{}, fmt.Errorf("parse webhook body: %w", err)
	}

	eventID := ""
	switch v := payload.Data.ID.(type) {
	case string:
		eventID = v
	case float64:
		eventID = fmt.Sprintf("%.0f", v)
	case int:
		eventID = fmt.Sprintf("%d", v)
	}
	
	if eventID == "" {
		eventID = payload.Data.Reference
	}

	// In a real implementation, we might extract metadata.maoni_user_id
	// Let's parse metadata out
	var withMeta struct {
		Data struct {
			Metadata struct {
				MaoniUserID string `json:"maoni_user_id,omitempty"` // Example if passed in initialize
			} `json:"metadata"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &withMeta)
	
	// If the user ID wasn't explicitly passed in metadata, 
	// typically you decode it from the Reference (which we set as maoni_userID_timestamp)
	// We'll just leave it empty for now and let the caller handle it if needed.
	// Oh wait, in the plan I said "extract metadata.maoni_user_id -> UserID". Let me parse metadata as a map or just extract the maoni_user_id if available.
	// We also know Reference might contain "maoni_{userID}_{timestamp}". We can extract it from there.
	userID := withMeta.Data.Metadata.MaoniUserID
	if userID == "" {
		// Try to parse from reference
		// Reference format: "maoni_%s_%d" (where %s is userID)
		// It's a bit brittle, better to rely on metadata if sent, or let's just parse it.
		// Actually, I can just leave UserID empty if we don't have it, but the subscription
		// service uses event.UserID to update the right sub. So we must have it.
		// Let me add it robustly by parsing reference.
		var uid string
		var ts int64
		_, err := fmt.Sscanf(payload.Data.Reference, "maoni_%s_%d", &uid, &ts)
		if err == nil {
			userID = uid
		}
	}

	return WebhookEvent{
		ID:        eventID,
		Type:      payload.Event,
		Reference: payload.Data.Reference,
		UserID:    userID,
		Email:     payload.Data.Customer.Email,
		PlanCode:  payload.Data.Plan.PlanCode,
		Status:    payload.Data.Status,
	}, nil
}
