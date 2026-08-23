package service

import (
	"context"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestBusinessService_CacheInvalidation(t *testing.T) {
	st := store.NewMemoryStore()
	c := cache.NewMemoryBusinessCache()
	svc := &BusinessService{
		Store:    st,
		Cache:    c,
		CacheTTL: 5 * time.Minute,
	}

	ctx := context.Background()

	// 1. Fetch business so it gets cached
	b1, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	initialCount := b1.ReviewCount

	// 2. Verify it's in cache
	cached, ok, _ := c.GetBusiness(ctx, "biz_1")
	if !ok || cached.ReviewCount != initialCount {
		t.Fatalf("expected business in cache with %d reviews", initialCount)
	}

	// 3. Create a review (should invalidate cache)
	_, err = svc.CreateReview(ctx, "biz_1", "user_x", 5, "Great")
	if err != nil {
		t.Fatalf("failed to create review: %v", err)
	}

	// 4. Verify it's NOT in cache anymore
	_, ok, _ = c.GetBusiness(ctx, "biz_1")
	if ok {
		t.Fatal("expected cache to be invalidated after CreateReview")
	}

	// 5. Fetch again, should compute new stats and re-cache
	b2, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b2.ReviewCount != initialCount+1 {
		t.Errorf("expected review count to increment, got %d", b2.ReviewCount)
	}
}
