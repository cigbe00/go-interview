package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/maoni/backend-takehome/internal/api"
	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestGetBusiness_NotFound(t *testing.T) {
	st := store.NewMemoryStore()
	svc := &service.BusinessService{Store: st, Cache: cache.NewMemoryBusinessCache()}
	srv := api.New(svc, nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/businesses/does-not-exist", nil)
	rec := httptest.NewRecorder()

	srv.Echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestGetBusiness_Found(t *testing.T) {
	st := store.NewMemoryStore()
	svc := &service.BusinessService{Store: st, Cache: cache.NewMemoryBusinessCache()}
	srv := api.New(svc, nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/businesses/biz_1", nil)
	rec := httptest.NewRecorder()

	srv.Echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d, body: %s", rec.Code, rec.Body.String())
	}
}
