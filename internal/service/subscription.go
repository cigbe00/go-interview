package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/payments"
	"github.com/maoni/backend-takehome/internal/store"
)

var ErrInvalidSubscriptionRequest = errors.New("invalid subscription request")

type SubscriptionService struct {
	Store    *store.MemoryStore
	Provider payments.Provider
	Logger   *slog.Logger
}

func (s *SubscriptionService) Initialize(ctx context.Context, userID, email, plan string, amount int64) (payments.InitializeResponse, error) {
	if strings.TrimSpace(userID) == "" || strings.TrimSpace(email) == "" || strings.TrimSpace(plan) == "" || amount <= 0 {
		return payments.InitializeResponse{}, ErrInvalidSubscriptionRequest
	}
	ref := fmt.Sprintf("maoni-%d", time.Now().UnixNano())
	resp, err := s.Provider.Initialize(ctx, payments.InitializeRequest{UserID: userID, Email: email, Amount: amount, PlanCode: plan, Reference: ref})
	if err != nil {
		return payments.InitializeResponse{}, err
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
	applied, err := s.Store.ApplySubscriptionEvent(event.ID, event.Reference, model.Subscription{UserID: event.UserID, Status: event.Status, Reference: event.Reference, PlanCode: event.PlanCode, LastEventID: event.ID, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("webhook does not match a pending subscription: %w", err)
	}
	if s.Logger != nil {
		s.Logger.InfoContext(ctx, "paystack webhook processed", "event_id", event.ID, "reference", event.Reference, "user_id", event.UserID, "applied", applied)
	}
	return nil
}
