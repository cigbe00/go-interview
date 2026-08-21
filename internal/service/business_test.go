package service_test

import (
	"context"
	"testing"

	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"

)

func TestGetBusiness_CacheInvalidateAfterReview(t *testing.T) {
		ctx := context.Background()
		st := store.NewMemoryStore()
		cache := cache.NewMemoryBusinessCache()
		svc := &service.BusinessService{
			Store: st, 
			Cache: cache, 
			CacheTTL: 0,
		}

		b1, err := svc.GetBusiness(ctx, "biz_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_, err = svc.CreateReview(ctx, "biz_1", "user_4", 5, "Great!")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		b2, err := svc.GetBusiness(ctx, "biz_1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if b2.Average == b1.Average {
			t.Fatalf("expected average to change after new review, got same value: %v", b2.Average)
		}
}

