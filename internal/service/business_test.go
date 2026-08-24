package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestBusinessServiceInvalidatesCachedBusinessAfterReview(t *testing.T) {
	st := store.NewMemoryStore()
	// creates 3 reviews
	cacheStore := cache.NewMemoryBusinessCache()
	business, err := st.GetBusinessRaw("biz_1")
	if err != nil {
		t.Fatal(err)
	}
	// cached data
	business.ReviewCount = 99
	business.Average = 1.5
	if err := cacheStore.SetBusiness(context.Background(), business, time.Minute); err != nil {
		t.Fatal(err)
	}

	svc := &service.BusinessService{Store: st, Cache: cacheStore, CacheTTL: time.Minute}
	if _, err := svc.CreateReview(context.Background(), "biz_1", "user_9", 5, "fresh review"); err != nil {
		t.Fatal(err)
	}

	got, err := svc.GetBusiness(context.Background(), "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ReviewCount != 4 {
		t.Fatalf("review count mismatch: got %d want 4", got.ReviewCount)
	}
	if got.Average != 4.5 {
		t.Fatalf("average mismatch: got %v want 4.5", got.Average)
	}
}

func TestCreateReviewValidatesRequiredFields(t *testing.T) {
	svc := &service.BusinessService{Store: store.NewMemoryStore()}
	tests := []struct {
		name, userID, body string
	}{
		{"missing user", " ", "useful review"},
		{"missing body", "user_1", "  "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := svc.CreateReview(context.Background(), "biz_1", test.userID, 5, test.body)
			if !errors.Is(err, service.ErrInvalidReview) {
				t.Fatalf("expected invalid review, got %v", err)
			}
		})
	}
}
