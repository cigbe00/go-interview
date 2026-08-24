package service_test

import (
	"context"
	"errors"
	"testing"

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
	got := svc.ListReviews("biz_1", 1, 2)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].ID != "rev_3" || got[1].ID != "rev_2" {
		t.Fatalf("got %+v, want rev_3 then rev_2", got)
	}
}
