package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/maoni/backend-takehome/internal/auth"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestConfiguredOriginIsAllowed(t *testing.T) {
	server := New(nil, nil, nil, nil, []string{"https://app.example.com"}, nil)
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/businesses/biz_1", nil)
	req.Header.Set(echo.HeaderOrigin, "https://app.example.com")
	req.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodGet)
	res := httptest.NewRecorder()

	server.Echo.ServeHTTP(res, req)

	if res.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", res.Code, http.StatusNoContent)
	}
	if got := res.Header().Get(echo.HeaderAccessControlAllowOrigin); got != "https://app.example.com" {
		t.Fatalf("allowed origin = %q", got)
	}
}

func TestReviewRequiredFieldsReturnBadRequest(t *testing.T) {
	server := New(&service.BusinessService{Store: store.NewMemoryStore()}, nil, nil, nil, nil, nil)
	for _, body := range []string{
		`{"user_id":"","rating":5,"body":"good"}`,
		`{"user_id":"user_1","rating":5,"body":" "}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/businesses/biz_1/reviews", strings.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		res := httptest.NewRecorder()
		server.Echo.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
		}
	}
}

func TestProviderErrorsAreNotExposed(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	server := New(nil,
		&service.AuthService{Store: store.NewMemoryStore(), Verifier: auth.FakeVerifier{Err: fmtProviderUnavailable()}},
		&service.SubscriptionService{Store: store.NewMemoryStore(), Provider: payments.FakeProvider{InitErr: errors.New("secret provider detail")}},
		nil, nil, logger,
	)
	tests := []struct {
		path, body, want string
	}{
		{"/api/v1/auth/google", `{"id_token":"token"}`, "identity provider unavailable"},
		{"/api/v1/subscriptions/initialize", `{"user_id":"user_1","email":"u@example.com","plan_code":"PLN_x","amount":100}`, "payment provider unavailable"},
	}
	for _, test := range tests {
		req := httptest.NewRequest(http.MethodPost, test.path, strings.NewReader(test.body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		res := httptest.NewRecorder()
		server.Echo.ServeHTTP(res, req)
		var response map[string]string
		if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response["error"] != test.want || strings.Contains(res.Body.String(), "secret provider detail") {
			t.Fatalf("unexpected response %s", res.Body.String())
		}
	}
}

func fmtProviderUnavailable() error {
	return errors.Join(auth.ErrProviderUnavailable, errors.New("secret provider detail"))
}

func TestPanicIsRecovered(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	server := New(nil, nil, nil, nil, nil, logger)
	server.Echo.GET("/panic", func(echo.Context) error {
		panic("boom")
	})
	res := httptest.NewRecorder()
	server.Echo.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/panic", nil).WithContext(context.Background()))
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusInternalServerError)
	}
}

func TestUnconfiguredOriginIsRejected(t *testing.T) {
	server := New(nil, nil, nil, nil, []string{"https://app.example.com"}, nil)
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/businesses/biz_1", nil)
	req.Header.Set(echo.HeaderOrigin, "https://evil.example.com")
	req.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodGet)
	res := httptest.NewRecorder()

	server.Echo.ServeHTTP(res, req)

	if got := res.Header().Get(echo.HeaderAccessControlAllowOrigin); got != "" {
		t.Fatalf("unexpected allowed origin %q", got)
	}
}
