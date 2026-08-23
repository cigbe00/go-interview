package store

import (
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/model"
)

func TestBug1_GetBusinessByIDOrSlug(t *testing.T) {
	s := NewMemoryStore()
	
	// By Slug
	b1, err := s.GetBusiness("lagos-bistro")
	if err != nil {
		t.Fatalf("expected to find by slug lagos-bistro, got %v", err)
	}
	if b1.ID != "biz_1" {
		t.Errorf("expected biz_1, got %s", b1.ID)
	}

	// By ID (Bug 1 fix)
	b2, err := s.GetBusiness("biz_1")
	if err != nil {
		t.Fatalf("expected to find by ID biz_1, got %v", err)
	}
	if b2.Slug != "lagos-bistro" {
		t.Errorf("expected lagos-bistro, got %s", b2.Slug)
	}
}

func TestBug2And3_SaveReviewAndStats(t *testing.T) {
	s := NewMemoryStore()
	
	// Initial stats for biz_2 (no reviews)
	c, a := s.ReviewStats("biz_2")
	if c != 0 || a != 0.0 {
		t.Errorf("expected 0, 0.0, got %d, %f", c, a)
	}

	// Add reviews
	_ = s.SaveReview(model.Review{BusinessID: "biz_2", Rating: 5, CreatedAt: time.Now()})
	_ = s.SaveReview(model.Review{BusinessID: "biz_2", Rating: 4, CreatedAt: time.Now()})
	_ = s.SaveReview(model.Review{BusinessID: "biz_2", Rating: 4, CreatedAt: time.Now()})

	// Bug 2 fix: Reviews should be saved to ReviewsCollection
	c, a = s.ReviewStats("biz_2")
	if c != 3 {
		t.Fatalf("expected 3 reviews, got %d", c)
	}

	// Bug 3 fix: Precision shouldn't be lost. 13/3 = 4.333...
	if a < 4.33 || a > 4.34 {
		t.Errorf("expected average around 4.333, got %f", a)
	}
}

func TestBug4_Pagination(t *testing.T) {
	s := NewMemoryStore()
	// biz_1 has 3 seeded reviews
	
	// Page 1, limit 2 -> should return 2
	r1 := s.ListReviews("biz_1", 1, 2)
	if len(r1) != 2 {
		t.Errorf("expected 2 reviews on page 1, got %d", len(r1))
	}

	// Page 2, limit 2 -> should return 1
	r2 := s.ListReviews("biz_1", 2, 2)
	if len(r2) != 1 {
		t.Errorf("expected 1 review on page 2, got %d", len(r2))
	}
}
