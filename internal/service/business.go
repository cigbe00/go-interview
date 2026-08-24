package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/maoni/backend-takehome/internal/cache"
	"github.com/maoni/backend-takehome/internal/model"
	"github.com/maoni/backend-takehome/internal/store"
)

var ErrInvalidRating = errors.New("rating must be between 1 and 5")
var ErrInvalidReview = errors.New("user_id and body are required")

type BusinessService struct {
	Store    *store.MemoryStore
	Cache    cache.BusinessCache
	CacheTTL time.Duration
	Logger   *slog.Logger
}

func (s *BusinessService) GetBusiness(ctx context.Context, id string) (model.Business, error) {
	if s.Cache != nil {
		if b, ok, err := s.Cache.GetBusiness(ctx, id); err == nil && ok {
			return b, nil
		} else if err != nil && s.Logger != nil {
			s.Logger.WarnContext(ctx, "business cache read failed", "business_id", id, "error", err)
		}
	}
	b, err := s.Store.GetBusiness(id)
	if err != nil {
		return model.Business{}, err
	}
	count, avg := s.Store.ReviewStats(b.ID)
	b.ReviewCount, b.Average = count, avg
	if s.Cache != nil {
		if err := s.Cache.SetBusiness(ctx, b, s.CacheTTL); err != nil && s.Logger != nil {
			s.Logger.WarnContext(ctx, "business cache write failed", "business_id", id, "error", err)
		}
	}
	return b, nil
}
func (s *BusinessService) CreateReview(ctx context.Context, businessID, userID string, rating int, body string) (model.Review, error) {
	userID = strings.TrimSpace(userID)
	body = strings.TrimSpace(body)
	if userID == "" || body == "" {
		return model.Review{}, ErrInvalidReview
	}
	if rating < 1 || rating > 5 {
		return model.Review{}, ErrInvalidRating
	}
	if _, err := s.Store.GetBusinessRaw(businessID); err != nil {
		return model.Review{}, err
	}
	r := model.Review{ID: fmt.Sprintf("rev_%d", time.Now().UnixNano()), BusinessID: businessID, UserID: userID, Rating: rating, Body: body, CreatedAt: time.Now().UTC()}
	if err := s.Store.SaveReview(r); err != nil {
		return model.Review{}, err
	}
	if s.Cache != nil {
		if err := s.Cache.DeleteBusiness(ctx, businessID); err != nil && s.Logger != nil {
			s.Logger.WarnContext(ctx, "business cache invalidation failed", "business_id", businessID, "error", err)
		}
	}
	return r, nil
}
func (s *BusinessService) ListReviews(businessID string, page, limit int) []model.Review {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 10
	}
	return s.Store.ListReviews(businessID, page, limit)
}
