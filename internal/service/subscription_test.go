package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/service"
	"github.com/maoni/backend-takehome/internal/store"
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

func TestWebhookUpdatesCorrelatedUserAndIsIdempotent(t *testing.T) {
	st := store.NewMemoryStore()
	st.PutSubscription(model.Subscription{UserID: "user_1", Status: "pending", Reference: "ref_1", PlanCode: "PLN_x"})
	p := payments.FakeProvider{Event: payments.WebhookEvent{ID: "charge.success:1", Type: "charge.success", UserID: "user_1", Email: "not-the-identity@example.com", Reference: "ref_1", PlanCode: "PLN_x", Status: "active"}}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if err := svc.HandleWebhook(context.Background(), nil, "signature"); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), nil, "signature"); err != nil {
		t.Fatal(err)
	}
	sub, err := st.GetSubscription("user_1")
	if err != nil || sub.Status != "active" || sub.LastEventID != "charge.success:1" {
		t.Fatalf("unexpected subscription: %+v, %v", sub, err)
	}
	if _, err := st.GetSubscription("not-the-identity@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("email was incorrectly used as the user identity")
	}
}

func TestWebhookRejectsMismatchedPendingReference(t *testing.T) {
	st := store.NewMemoryStore()
	st.PutSubscription(model.Subscription{UserID: "user_1", Status: "pending", Reference: "expected"})
	p := payments.FakeProvider{Event: payments.WebhookEvent{ID: "charge.success:1", UserID: "user_1", Reference: "attacker-reference", PlanCode: "PLN_x", Status: "active"}}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if err := svc.HandleWebhook(context.Background(), nil, "signature"); err == nil {
		t.Fatal("expected correlation mismatch to be rejected")
	}
	sub, _ := st.GetSubscription("user_1")
	if sub.Status != "pending" {
		t.Fatalf("mismatched event changed subscription: %+v", sub)
	}
}
