package service_test

import (
	"context"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
	"testing"
)

func TestSubscriptionInitializePersistsPendingState(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{InitResp: payments.InitializeResponse{Reference: "ref_1", AuthorizationURL: "https://example.test/pay", AccessCode: "code"}}
	svc := service.SubscriptionService{Store: st, Provider: p}
	_, err := svc.Initialize(context.Background(), "user_1", "user@example.com", "PLN_x", 500000)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "pending" || sub.Reference != "ref_1" {
		t.Fatalf("unexpected %+v", sub)
	}
}

func TestSubscriptionWebhookIdempotencyAndUserID(t *testing.T) {
	st := store.NewMemoryStore()
	
	// Create an event that returns the correct UserID
	p := payments.FakeProvider{
		Event: payments.WebhookEvent{
			ID:        "evt_1",
			Type:      "charge.success",
			UserID:    "user_123",
			Email:     "user@example.com",
			PlanCode:  "PLN_x",
			Status:    "success",
			Reference: "ref_1",
		},
	}
	svc := service.SubscriptionService{Store: st, Provider: p}
	
	// First webhook delivery
	err := svc.HandleWebhook(context.Background(), []byte("body"), "sig")
	if err != nil {
		t.Fatal(err)
	}
	
	// It should be retrievable by UserID, not Email (Bug fix)
	sub, err := st.GetSubscription("user_123")
	if err != nil {
		t.Fatalf("failed to retrieve sub by UserID: %v", err)
	}
	if sub.Status != "success" || sub.LastEventID != "evt_1" {
		t.Fatalf("unexpected sub state: %+v", sub)
	}
	
	// Ensure it is NOT retrievable by Email
	_, err = st.GetSubscription("user@example.com")
	if err == nil {
		t.Fatal("expected error when trying to retrieve by email")
	}
	
	// Idempotency: second delivery with same event ID should be ignored
	// Let's modify the provider so it returns a different status for the same ID to prove it's ignored
	p.Event.Status = "failed"
	svc.Provider = p
	err = svc.HandleWebhook(context.Background(), []byte("body"), "sig")
	if err != nil {
		t.Fatal(err)
	}
	
	// Verify state hasn't changed
	sub2, _ := st.GetSubscription("user_123")
	if sub2.Status != "success" {
		t.Fatalf("expected state to remain 'success', got %s", sub2.Status)
	}
}
