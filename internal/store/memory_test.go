package store_test

import (
	"github.com/maoni/backend-takehome/internal/store"
	"testing"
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
