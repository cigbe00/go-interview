package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid identity token")
var ErrProviderUnavailable = errors.New("identity provider unavailable")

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

const (
	googleIssuer        = "accounts.google.com"
	googleIssuerHTTPS   = "https://accounts.google.com"
	defaultTokenInfoURL = "https://oauth2.googleapis.com/tokeninfo"
	defaultHTTPTimeout  = 5 * time.Second
	maxTokenInfoBytes   = 64 << 10
)

type googleTokenInfo struct {
	Aud           string          `json:"aud"`
	Iss           string          `json:"iss"`
	Sub           string          `json:"sub"`
	Email         string          `json:"email"`
	EmailVerified json.RawMessage `json:"email_verified"`
	Name          string          `json:"name"`
	Exp           json.RawMessage `json:"exp"`
}

func (g *GoogleVerifier) Verify(ctx context.Context, idToken string) (Identity, error) {
	idToken = strings.TrimSpace(idToken)
	if idToken == "" {
		return Identity{}, ErrInvalidToken
	}
	if strings.TrimSpace(g.ClientID) == "" {
		return Identity{}, ErrProviderUnavailable
	}

	endpoint, err := url.Parse(g.tokenInfoURL())
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	q := endpoint.Query()
	q.Set("id_token", idToken)
	endpoint.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}

	resp, err := g.httpClient().Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenInfoBytes+1))
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}
	if len(body) > maxTokenInfoBytes {
		return Identity{}, ErrProviderUnavailable
	}

	if resp.StatusCode != http.StatusOK {
		if providerHTTPStatus(resp.StatusCode) {
			return Identity{}, ErrProviderUnavailable
		}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return Identity{}, ErrInvalidToken
		}
		return Identity{}, ErrProviderUnavailable
	}

	var info googleTokenInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return Identity{}, ErrInvalidToken
	}
	if info.Aud != g.ClientID {
		return Identity{}, ErrInvalidToken
	}
	if !validGoogleIssuer(info.Iss) {
		return Identity{}, ErrInvalidToken
	}
	exp, ok := parseUnixSeconds(info.Exp)
	if !ok || exp <= time.Now().Unix() {
		return Identity{}, ErrInvalidToken
	}
	if strings.TrimSpace(info.Sub) == "" {
		return Identity{}, ErrInvalidToken
	}
	if strings.TrimSpace(info.Email) == "" || !emailVerified(info.EmailVerified) {
		return Identity{}, ErrInvalidToken
	}

	return Identity{Subject: info.Sub, Email: info.Email, Name: info.Name}, nil
}

func (g *GoogleVerifier) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: defaultHTTPTimeout}
}

func (g *GoogleVerifier) tokenInfoURL() string {
	if u := strings.TrimSpace(g.TokenInfoURL); u != "" {
		return u
	}
	return defaultTokenInfoURL
}

func providerHTTPStatus(code int) bool {
	return code >= 500 || code == http.StatusTooManyRequests || code == http.StatusRequestTimeout
}

func validGoogleIssuer(iss string) bool {
	return iss == googleIssuer || iss == googleIssuerHTTPS
}

func emailVerified(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s == "true" || s == "1"
	}
	return false
}

func parseUnixSeconds(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		n, err = strconv.ParseInt(s, 10, 64)
		return n, err == nil
	}
	return 0, false
}
