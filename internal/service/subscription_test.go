package service_test

import (
	"context"
	"errors"
	"testing"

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

func TestHandleWebhookUpdatesSubscriptionByReferenceNotEmail(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{
		InitResp: payments.InitializeResponse{Reference: "ref_1", AuthorizationURL: "https://example.test/pay", AccessCode: "code"},
		Event: payments.WebhookEvent{
			ID:        "evt_1",
			Type:      "charge.success",
			Reference: "ref_1",
			Email:     "attacker@example.com",
			PlanCode:  "PLN_x",
			Status:    "success",
		},
	}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if _, err := svc.Initialize(context.Background(), "user_1", "user@example.com", "PLN_x", 500000); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), []byte(`{}`), "sig"); err != nil {
		t.Fatal(err)
	}

	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "active" || sub.LastEventID != "evt_1" {
		t.Fatalf("expected user_1 active, got %+v", sub)
	}
	if _, err := st.GetSubscription("attacker@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("email must not be treated as user id, err=%v", err)
	}
}

func TestHandleWebhookIsIdempotent(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{
		InitResp: payments.InitializeResponse{Reference: "ref_1", AuthorizationURL: "https://example.test/pay", AccessCode: "code"},
		Event: payments.WebhookEvent{
			ID:        "evt_1",
			Type:      "charge.success",
			Reference: "ref_1",
			UserID:    "user_1",
		},
	}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if _, err := svc.Initialize(context.Background(), "user_1", "user@example.com", "PLN_x", 500000); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), nil, "sig"); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), nil, "sig"); err != nil {
		t.Fatal(err)
	}
	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "active" || sub.LastEventID != "evt_1" {
		t.Fatalf("unexpected after duplicate %+v", sub)
	}
}

func TestHandleWebhookRejectsUserMismatch(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{
		InitResp: payments.InitializeResponse{Reference: "ref_1", AuthorizationURL: "https://example.test/pay", AccessCode: "code"},
		Event: payments.WebhookEvent{
			ID:        "evt_1",
			Type:      "charge.success",
			Reference: "ref_1",
			UserID:    "user_other",
		},
	}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if _, err := svc.Initialize(context.Background(), "user_1", "user@example.com", "PLN_x", 500000); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), nil, "sig"); !errors.Is(err, service.ErrWebhookUserMismatch) {
		t.Fatalf("got %v, want ErrWebhookUserMismatch", err)
	}
	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "pending" {
		t.Fatalf("status changed on mismatch: %+v", sub)
	}
}

func TestHandleWebhookIgnoresUnknownEventTypes(t *testing.T) {
	st := store.NewMemoryStore()
	p := payments.FakeProvider{
		InitResp: payments.InitializeResponse{Reference: "ref_1", AuthorizationURL: "https://example.test/pay", AccessCode: "code"},
		Event:    payments.WebhookEvent{ID: "evt_1", Type: "invoice.create", Reference: "ref_1"},
	}
	svc := service.SubscriptionService{Store: st, Provider: p}
	if _, err := svc.Initialize(context.Background(), "user_1", "user@example.com", "PLN_x", 500000); err != nil {
		t.Fatal(err)
	}
	if err := svc.HandleWebhook(context.Background(), nil, "sig"); err != nil {
		t.Fatal(err)
	}
	sub, err := st.GetSubscription("user_1")
	if err != nil {
		t.Fatal(err)
	}
	if sub.Status != "pending" {
		t.Fatalf("unknown event applied: %+v", sub)
	}
}

func TestHandleWebhookInvalidSignature(t *testing.T) {
	svc := service.SubscriptionService{
		Store:    store.NewMemoryStore(),
		Provider: payments.FakeProvider{SignatureErr: payments.ErrInvalidSignature},
	}
	if err := svc.HandleWebhook(context.Background(), nil, "bad"); !errors.Is(err, payments.ErrInvalidSignature) {
		t.Fatalf("got %v", err)
	}
}
