package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestGetBusinessByDocumentedID(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	b, err := svc.GetBusiness(context.Background(), "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "biz_1" || b.Name != "Lagos Bistro" {
		t.Fatalf("unexpected %+v", b)
	}
	if b.ReviewCount != 3 {
		t.Fatalf("review count = %d, want 3", b.ReviewCount)
	}
	wantAvg := 13.0 / 3.0
	if b.Average != wantAvg {
		t.Fatalf("average = %v, want %v", b.Average, wantAvg)
	}
}

func TestGetBusinessUnknownID(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	_, err := svc.GetBusiness(context.Background(), "missing")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestCreateReviewUpdatesBusinessAggregates(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	ctx := context.Background()

	before, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateReview(ctx, "biz_1", "user_99", 5, "Great place"); err != nil {
		t.Fatal(err)
	}

	after, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if after.ReviewCount != before.ReviewCount+1 {
		t.Fatalf("review count = %d, want %d", after.ReviewCount, before.ReviewCount+1)
	}
	wantAvg := (13.0 + 5.0) / 4.0
	if after.Average != wantAvg {
		t.Fatalf("average = %v, want %v", after.Average, wantAvg)
	}
}

func TestListReviewsFirstPageDoesNotSkip(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	got, err := svc.ListReviews(context.Background(), "biz_1", 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].ID != "rev_3" || got[1].ID != "rev_2" {
		t.Fatalf("got %+v, want rev_3 then rev_2", got)
	}
}

func TestListReviewsUnknownBusiness(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	_, err := svc.ListReviews(context.Background(), "missing", 1, 10)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestCreateReviewRequiresUserID(t *testing.T) {
	svc := service.BusinessService{Store: store.NewMemoryStore()}
	_, err := svc.CreateReview(context.Background(), "biz_1", "  ", 5, "Great place")
	if !errors.Is(err, service.ErrInvalidReview) {
		t.Fatalf("got %v, want ErrInvalidReview", err)
	}
}

func TestCreateReviewInvalidatesBusinessCache(t *testing.T) {
	c := cache.NewMemoryBusinessCache()
	svc := service.BusinessService{Store: store.NewMemoryStore(), Cache: c, CacheTTL: time.Minute}
	ctx := context.Background()

	before, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateReview(ctx, "biz_1", "user_99", 5, "Great place"); err != nil {
		t.Fatal(err)
	}

	after, err := svc.GetBusiness(ctx, "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if after.ReviewCount != before.ReviewCount+1 {
		t.Fatalf("stale cache: count=%d, want %d", after.ReviewCount, before.ReviewCount+1)
	}
	wantAvg := (13.0 + 5.0) / 4.0
	if after.Average != wantAvg {
		t.Fatalf("average = %v, want %v", after.Average, wantAvg)
	}
}

func TestGetBusinessServesStoreWhenCacheGetFails(t *testing.T) {
	c := &stubCache{getErr: errors.New("redis down")}
	svc := service.BusinessService{Store: store.NewMemoryStore(), Cache: c}
	b, err := svc.GetBusiness(context.Background(), "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "biz_1" {
		t.Fatalf("unexpected %+v", b)
	}
}

func TestGetBusinessSucceedsWhenCacheSetFails(t *testing.T) {
	c := &stubCache{setErr: errors.New("redis down")}
	svc := service.BusinessService{Store: store.NewMemoryStore(), Cache: c}
	b, err := svc.GetBusiness(context.Background(), "biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "biz_1" {
		t.Fatalf("unexpected %+v", b)
	}
}

func TestCreateReviewSucceedsWhenCacheDeleteFails(t *testing.T) {
	c := &stubCache{delErr: errors.New("redis down")}
	svc := service.BusinessService{Store: store.NewMemoryStore(), Cache: c}
	r, err := svc.CreateReview(context.Background(), "biz_1", "user_99", 5, "Great place")
	if err != nil {
		t.Fatal(err)
	}
	if r.BusinessID != "biz_1" {
		t.Fatalf("unexpected %+v", r)
	}
}

type stubCache struct {
	items                  map[string]model.Business
	getErr, setErr, delErr error
}

func (s *stubCache) GetBusiness(_ context.Context, id string) (model.Business, bool, error) {
	if s.getErr != nil {
		return model.Business{}, false, s.getErr
	}
	b, ok := s.items[id]
	return b, ok, nil
}

func (s *stubCache) SetBusiness(_ context.Context, b model.Business, _ time.Duration) error {
	if s.setErr != nil {
		return s.setErr
	}
	if s.items == nil {
		s.items = map[string]model.Business{}
	}
	s.items[b.ID] = b
	return nil
}

func (s *stubCache) DeleteBusiness(_ context.Context, id string) error {
	if s.delErr != nil {
		return s.delErr
	}
	delete(s.items, id)
	return nil
}
