package auth

import (
	"context"
	"errors"
	"net/http"
	"encoding/json"
	"net/url"
	"strings"
	"strconv"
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
	Verify(context.Context, string) (Identity, error)
}

type GoogleVerifier struct {
	ClientID     string
	TokenInfoURL string
	HTTPClient   *http.Client
}

// Verify is intentionally incomplete. See README Task 3.
func (g *GoogleVerifier) Verify(ctx context.Context, idToken string) (Identity, error) {
	if strings.TrimSpace(idToken) == "" {
		return Identity{}, ErrInvalidToken
	}

	url := g.TokenInfoURL + "?id_token=" + url.QueryEscape(idToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Identity{}, err
	}

	resp, err := g.HTTPClient.Do(req)
	if err != nil {
		return Identity{}, ErrProviderUnavailable
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Identity{}, ErrInvalidToken
	}

	var payload struct {
		Sub   string `json:"sub"`
		Email string `json:"email"`
		EmailVerified string `json:"email_verified"`
		Aud   string `json:"aud"`
		Iss  string `json:"iss"`
		Exp string `json:"exp"`
		Name  string `json:"name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Identity{}, ErrInvalidToken
	}

	expUnix, err := strconv.ParseInt(payload.Exp, 10, 64)
	if err != nil {
		return Identity{}, ErrInvalidToken
	}
	if time.Now().After(time.Unix(expUnix, 0)) {
		return Identity{}, ErrInvalidToken   
	}
	if payload.Aud != g.ClientID {
		return Identity{}, ErrInvalidToken
	}
	if payload.Iss != "https://accounts.google.com" && payload.Iss != "accounts.google.com" {
		return Identity{}, ErrInvalidToken
	}
	if payload.EmailVerified != "true" {
		return Identity{}, ErrInvalidToken
	}
	if payload.Sub == "" || payload.Email == "" {
		return Identity{}, ErrInvalidToken
	}

	return Identity{
		Subject: payload.Sub,
		Email:   payload.Email,
		Name:    payload.Name,
	}, nil
}
