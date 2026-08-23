package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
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

type tokenInfoResponse struct {
	Aud           string `json:"aud"`
	Iss           string `json:"iss"`
	Exp           string `json:"exp"`
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified string `json:"email_verified"`
	Name          string `json:"name"`
	Error         string `json:"error"`
	ErrorDesc     string `json:"error_description"`
}

var validIssuers = map[string]struct{}{
	"accounts.google.com":         {},
	"https://accounts.google.com": {},
}

// Verify implements Google token verification.
// Production note: In a real system, we'd use offline JWK validation (like google.golang.org/api/idtoken)
// instead of hitting the tokeninfo endpoint on every request. We use tokeninfo here for testability
// without live Google credentials via the injected TokenInfoURL.
func (g *GoogleVerifier) Verify(ctx context.Context, idToken string) (Identity, error) {
	if idToken == "" {
		return Identity{}, ErrInvalidToken
	}

	client := g.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	reqURL := fmt.Sprintf("%s?id_token=%s", g.TokenInfoURL, url.QueryEscape(idToken))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: build request: %v", ErrProviderUnavailable, err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: do request: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	var info tokenInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return Identity{}, fmt.Errorf("%w: decode response: %v", ErrProviderUnavailable, err)
	}

	if resp.StatusCode != http.StatusOK {
		if info.ErrorDesc != "" {
			return Identity{}, fmt.Errorf("%w: %s", ErrInvalidToken, info.ErrorDesc)
		}
		return Identity{}, fmt.Errorf("%w: status %d", ErrInvalidToken, resp.StatusCode)
	}

	if g.ClientID != "" && info.Aud != g.ClientID {
		return Identity{}, fmt.Errorf("%w: audience mismatch", ErrInvalidToken)
	}

	if _, ok := validIssuers[info.Iss]; !ok {
		return Identity{}, fmt.Errorf("%w: invalid issuer %q", ErrInvalidToken, info.Iss)
	}

	expUnix, err := strconv.ParseInt(info.Exp, 10, 64)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: invalid exp format", ErrInvalidToken)
	}
	if time.Now().Unix() > expUnix {
		return Identity{}, fmt.Errorf("%w: token expired", ErrInvalidToken)
	}

	if info.EmailVerified != "true" {
		return Identity{}, fmt.Errorf("%w: email not verified", ErrInvalidToken)
	}

	if info.Sub == "" {
		return Identity{}, fmt.Errorf("%w: missing subject", ErrInvalidToken)
	}

	if info.Email == "" {
		return Identity{}, fmt.Errorf("%w: missing email", ErrInvalidToken)
	}

	return Identity{
		Subject: info.Sub,
		Email:   info.Email,
		Name:    info.Name,
	}, nil
}
