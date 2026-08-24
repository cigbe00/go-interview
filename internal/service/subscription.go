package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/store"
)

var ErrInvalidSubscriptionRequest = errors.New("invalid subscription request")
var ErrWebhookUserMismatch = errors.New("webhook user does not match subscription")

type SubscriptionService struct {
	Store    *store.MemoryStore
	Provider payments.Provider
}

func (s *SubscriptionService) Get(userID string) (model.Subscription, error) {
	if strings.TrimSpace(userID) == "" {
		return model.Subscription{}, store.ErrNotFound
	}
	return s.Store.GetSubscription(userID)
}

func (s *SubscriptionService) Initialize(ctx context.Context, userID, email, plan string, amount int64) (payments.InitializeResponse, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(email) == "" || amount < 0 {
		return payments.InitializeResponse{}, ErrInvalidSubscriptionRequest
	}
	ref := fmt.Sprintf("maoni_%s_%d", userID, time.Now().UnixNano())
	resp, err := s.Provider.Initialize(ctx, payments.InitializeRequest{UserID: userID, Email: email, Amount: amount, PlanCode: plan, Reference: ref})
	if err != nil {
		return payments.InitializeResponse{}, err
	}
	if strings.TrimSpace(resp.Reference) == "" {
		return payments.InitializeResponse{}, payments.ErrProvider
	}
	s.Store.PutSubscription(model.Subscription{UserID: userID, Status: "pending", Reference: resp.Reference, PlanCode: plan, UpdatedAt: time.Now().UTC()})
	return resp, nil
}

func (s *SubscriptionService) HandleWebhook(ctx context.Context, body []byte, sig string) error {
	if err := s.Provider.VerifyWebhookSignature(body, sig); err != nil {
		return err
	}
	event, err := s.Provider.ParseWebhook(body)
	if err != nil {
		return err
	}
	status, ok := subscriptionStatus(event.Type)
	if !ok {
		return nil
	}
	if strings.TrimSpace(event.Reference) == "" {
		return payments.ErrProvider
	}

	sub, err := s.Store.GetSubscriptionByReference(event.Reference)
	if err != nil {
		return nil
	}
	if event.UserID != "" && event.UserID != sub.UserID {
		return ErrWebhookUserMismatch
	}

	if event.ID != "" && !s.Store.MarkEventProcessed(event.ID) {
		return nil
	}

	plan := event.PlanCode
	if plan == "" {
		plan = sub.PlanCode
	}
	s.Store.PutSubscription(model.Subscription{
		UserID:      sub.UserID,
		Status:      status,
		Reference:   event.Reference,
		PlanCode:    plan,
		LastEventID: event.ID,
		UpdatedAt:   time.Now().UTC(),
	})
	return nil
}

func subscriptionStatus(eventType string) (string, bool) {
	switch eventType {
	case "charge.success":
		return "active", true
	case "charge.failed":
		return "failed", true
	default:
		return "", false
	}
}
