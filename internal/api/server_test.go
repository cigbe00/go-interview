package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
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
