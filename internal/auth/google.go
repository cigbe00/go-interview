package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid identity token")
var ErrProviderUnavailable = errors.New("identity provider unavailable")
var ErrNotImplemented = errors.New("google token verification not implemented")

type Identity struct {
	Subject string
	Email   string
	Name    string
}
type TokenVerifier interface {
	Verify(context.Context, string) (*Identity, error)
}

type GoogleVerifier struct {
	ClientID     string
	TokenInfoURL string
	HTTPClient   *http.Client
}


func (g *GoogleVerifier) Verify(ctx context.Context, idToken string) (*Identity, error) {
	idToken = strings.TrimSpace(idToken)
	if idToken == "" {
		return nil, ErrInvalidToken
	}

	if g.ClientID == "" {
		return nil, fmt.Errorf("%w: client ID not configured", ErrProviderUnavailable)
	}

	client := g.HTTPClient
	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Second,
		}
	}
	endpoint := g.TokenInfoURL
	if endpoint == "" {
		endpoint = "https://oauth2.googleapis.com/tokeninfo"
	}

	reqURL := fmt.Sprintf("%s?id_token=%s", endpoint, url.QueryEscape(idToken))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to create request", ErrProviderUnavailable)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 && resp.StatusCode < 500 {
		return nil, ErrInvalidToken
	}
	if resp.StatusCode >= 500 {
		return nil, fmt.Errorf("%w: unexpected status code %d", ErrProviderUnavailable, resp.StatusCode)
	}

	var payload struct {
		Aud           string      `json:"aud"`
		Iss           string      `json:"iss"`
		Sub           string      `json:"sub"`
		Email         string      `json:"email"`
		EmailVerified any `json:"email_verified"`
		Name          string      `json:"name"`
		Exp           any `json:"exp"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("%w: failed to decode response", ErrProviderUnavailable)
	}

	if payload.Aud != g.ClientID {
		return nil, fmt.Errorf("%w: audience mismatch", ErrInvalidToken)
	}

	if payload.Iss != "https://accounts.google.com" && payload.Iss != "accounts.google.com" {
		return nil, fmt.Errorf("%w: invalid issuer", ErrInvalidToken)
	}

	if err := validateExp(payload.Exp); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	if strings.TrimSpace(payload.Sub) == "" {
		return nil, fmt.Errorf("%w: missing subject claim", ErrInvalidToken)
	}

	if !isEmailVerified(payload.EmailVerified) || strings.TrimSpace(payload.Email) == "" {
		return nil, fmt.Errorf("%w: unverified or missing email identity", ErrInvalidToken)
	}

	return &Identity{
		Subject: payload.Sub,
		Email:   payload.Email,
		Name:    payload.Name,
	}, nil
}

func isEmailVerified(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case string:
		return strings.ToLower(val) == "true"
	default:
		return false
	}
}

func validateExp(exp any) error {
	var expUnix int64
	switch v := exp.(type) {
	case string:
		fmt.Sscanf(v, "%d", &expUnix)
	case float64:
		expUnix = int64(v)
	default:
		return errors.New("missing or invalid exp claim")
	}

	if time.Now().Unix() >= expUnix {
		return errors.New("token expired")
	}
	return nil
}
