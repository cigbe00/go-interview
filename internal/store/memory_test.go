package store_test

import (
	"errors"
	"testing"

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

func TestGetBusinessFindsSeededBusinessesByID(t *testing.T) {
	st := store.NewMemoryStore()
	tests := []struct {
		id   string
		name string
	}{
		{"biz_1", "Lagos Bistro"},
		{"biz_2", "Lekki Coffee Lab"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			b, err := st.GetBusiness(tt.id)
			if err != nil {
				t.Fatal(err)
			}
			if b.ID != tt.id || b.Name != tt.name {
				t.Fatalf("unexpected %+v", b)
			}
		})
	}
}

func TestGetBusinessUnknownID(t *testing.T) {
	st := store.NewMemoryStore()
	_, err := st.GetBusiness("missing")
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestSaveReviewIsVisibleInReviewStats(t *testing.T) {
	st := store.NewMemoryStore()
	before, _ := st.ReviewStats("biz_1")
	err := st.SaveReview(model.Review{
		ID:         "rev_new",
		BusinessID: "biz_1",
		UserID:     "user_99",
		Rating:     5,
		Body:       "Great place",
	})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := st.ReviewStats("biz_1")
	if after != before+1 {
		t.Fatalf("review count = %d, want %d", after, before+1)
	}
}

func TestReviewStatsPreservesFractionalAverage(t *testing.T) {
	st := store.NewMemoryStore()
	count, avg := st.ReviewStats("biz_1")
	if count != 3 {
		t.Fatalf("count = %d, want 3", count)
	}
	want := 13.0 / 3.0
	if avg != want {
		t.Fatalf("average = %v, want %v", avg, want)
	}
}

func TestListReviewsPageOneDoesNotSkipRecords(t *testing.T) {
	st := store.NewMemoryStore()
	got := st.ListReviews("biz_1", 1, 2)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].ID != "rev_3" || got[1].ID != "rev_2" {
		t.Fatalf("page 1 = %+v, want rev_3 then rev_2", got)
	}

	got = st.ListReviews("biz_1", 2, 2)
	if len(got) != 1 || got[0].ID != "rev_1" {
		t.Fatalf("page 2 = %+v, want rev_1", got)
	}
}

func TestUpsertUserIdentifiesByGoogleID(t *testing.T) {
	st := store.NewMemoryStore()
	first := st.UpsertUser(model.User{Email: "a@example.com", Name: "A", GoogleID: "sub-1"})
	second := st.UpsertUser(model.User{Email: "b@example.com", Name: "B", GoogleID: "sub-1"})
	if first.ID != second.ID {
		t.Fatalf("same google subject created different users %q %q", first.ID, second.ID)
	}
	if second.Email != "b@example.com" || second.Name != "B" {
		t.Fatalf("expected updated profile, got %+v", second)
	}

	other := st.UpsertUser(model.User{Email: "a@example.com", Name: "C", GoogleID: "sub-2"})
	if other.ID == first.ID {
		t.Fatal("different google subject reused the existing user")
	}
}
