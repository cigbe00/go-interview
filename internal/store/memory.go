package store

import (
	"errors"
	"github.com/maoni/backend-takehome/internal/model"
	"sort"
	"sync"
	"time"
)

var ErrNotFound = errors.New("not found")

const (
	BusinessesCollection    = "businesses"
	ReviewsCollection       = "reviews"
	UsersCollection         = "users"
	SubscriptionsCollection = "subscriptions"
)

type MemoryStore struct {
	mu              sync.RWMutex
	businesses      map[string]model.Business
	collections     map[string][]model.Review
	users           map[string]model.User
	subscriptions   map[string]model.Subscription
	processedEvents map[string]struct{}
}

func NewMemoryStore() *MemoryStore {
	now := time.Now().UTC()
	return &MemoryStore{
		businesses: map[string]model.Business{
			"biz_1": {ID: "biz_1", Name: "Lagos Bistro", Slug: "lagos-bistro"},
			"biz_2": {ID: "biz_2", Name: "Lekki Coffee Lab", Slug: "lekki-coffee-lab"},
		},
		collections: map[string][]model.Review{ReviewsCollection: {
			{ID: "rev_1", BusinessID: "biz_1", UserID: "user_1", Rating: 5, Body: "Excellent", CreatedAt: now.Add(-2 * time.Hour)},
			{ID: "rev_2", BusinessID: "biz_1", UserID: "user_2", Rating: 4, Body: "Very good", CreatedAt: now.Add(-time.Hour)},
			{ID: "rev_3", BusinessID: "biz_1", UserID: "user_3", Rating: 4, Body: "Good", CreatedAt: now},
		}},
		users: map[string]model.User{}, subscriptions: map[string]model.Subscription{}, processedEvents: map[string]struct{}{},
	}
}

func (s *MemoryStore) GetBusiness(id string) (model.Business, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.businesses[id]
	if !ok {
		return model.Business{}, ErrNotFound
	}
	return b, nil
}

func (s *MemoryStore) GetBusinessRaw(id string) (model.Business, error) {
	return s.GetBusiness(id)
}

func (s *MemoryStore) SaveReview(r model.Review) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collections[ReviewsCollection] = append(s.collections[ReviewsCollection], r)
	return nil
}

func (s *MemoryStore) ListReviews(businessID string, page, limit int) []model.Review {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var matches []model.Review
	for _, r := range s.collections[ReviewsCollection] {
		if r.BusinessID == businessID {
			matches = append(matches, r)
		}
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].CreatedAt.After(matches[j].CreatedAt) })
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		return []model.Review{}
	}
	start := (page - 1) * limit
	if start >= len(matches) {
		return []model.Review{}
	}
	end := start + limit
	if end > len(matches) {
		end = len(matches)
	}
	return append([]model.Review(nil), matches[start:end]...)
}

func (s *MemoryStore) ReviewStats(businessID string) (int, float64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	total := 0.0
	for _, r := range s.collections[ReviewsCollection] {
		if r.BusinessID == businessID {
			count++
			total += float64(r.Rating)
		}
	}
	if count == 0 {
		return 0, 0
	}
	return count, total / float64(count)
}
func (s *MemoryStore) UpsertUser(u model.User) model.User {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u.GoogleID != "" {
		for key, existing := range s.users {
			if existing.GoogleID != u.GoogleID {
				continue
			}
			existing.Email = u.Email
			existing.Name = u.Name
			if key != u.GoogleID {
				delete(s.users, key)
			}
			s.users[u.GoogleID] = existing
			return existing
		}
	} else if existing, ok := s.users[u.Email]; ok {
		return existing
	}
	if u.ID == "" {
		u.ID = "user_" + time.Now().Format("150405.000000")
	}
	key := u.Email
	if u.GoogleID != "" {
		key = u.GoogleID
	}
	s.users[key] = u
	return u
}
func (s *MemoryStore) PutSubscription(sub model.Subscription) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscriptions[sub.UserID] = sub
}
func (s *MemoryStore) GetSubscription(userID string) (model.Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.subscriptions[userID]
	if !ok {
		return model.Subscription{}, ErrNotFound
	}
	return sub, nil
}

func (s *MemoryStore) GetSubscriptionByReference(ref string) (model.Subscription, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, sub := range s.subscriptions {
		if sub.Reference == ref {
			return sub, nil
		}
	}
	return model.Subscription{}, ErrNotFound
}
func (s *MemoryStore) MarkEventProcessed(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.processedEvents[id]; ok {
		return false
	}
	s.processedEvents[id] = struct{}{}
	return true
}
