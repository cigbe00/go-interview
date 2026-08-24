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

func TestSubscriptionHandleWebhookTwiceIgnoresSecond(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{Event: payments.WebhookEvent{ID: "evt_1", UserID: "user_1", Status: "success", Reference: "ref_1", PlanCode: "PLN_x"}}
	svc := service.SubscriptionService{Store: st, Provider: p}

	body := []byte(`{"event":"charge.success"}`)

	if err := svc.HandleWebhook(context.Background(), body, "any-signature"); err != nil {
		t.Fatalf("first call: unexpected error: %v", err)
	}
	if err := svc.HandleWebhook(context.Background(), body, "any-signature"); err != nil {
		t.Fatalf("second call: unexpected error: %v", err)
	}

	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "success" || sub.Reference != "ref_1" {
		t.Fatalf("unexpected subscription state: %+v", sub)
	}
}