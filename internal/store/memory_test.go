package store_test

import (
	"testing"
	"time"

	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/store"
)

func TestSeededBusinessExistsInRawStore(t *testing.T) {
	st := store.NewMemoryStore()
	b, err := st.GetBusinessRaw("biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Lagos Bistro" {
		t.Fatalf("unexpected %+v", b)
	}
}

func TestBusinessLookupByDocumentedID(t *testing.T) {
	st := store.NewMemoryStore()
	b, err := st.GetBusiness("biz_1")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != "biz_1" || b.Name != "Lagos Bistro" {
		t.Fatalf("unexpected %+v", b)
	}
}

func TestReviewWriteIsPersistedToCorrectCollection(t *testing.T) {
	st := store.NewMemoryStore()
	newReview := model.Review{
		ID:         "rev_4",
		BusinessID: "biz_1",
		UserID:     "user_4",
		Rating:     5,
		Body:       "Great value",
		CreatedAt:  time.Now().UTC(),
	}
	if err := st.SaveReview(newReview); err != nil {
		t.Fatal(err)
	}

	reviews := st.ListReviews("biz_1", 1, 20)
	if len(reviews) != 4 {
		t.Fatalf("expected 4 reviews after insert, got %d", len(reviews))
	}
	if reviews[0].ID != "rev_4" {
		t.Fatalf("most recent review mismatch: got %q", reviews[0].ID)
	}
}

func TestSeededUsersExistForReviewAuthors(t *testing.T) {
	st := store.NewMemoryStore()
	users, err := st.GetUsers()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"user_1", "user_2", "user_3"} {
		if _, ok := users[id]; !ok {
			t.Fatalf("missing seeded user %s", id)
		}
	}
}
