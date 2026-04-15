package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"effective-mobile/subscriptions/internal/apperrs"
	"effective-mobile/subscriptions/internal/model"
	"effective-mobile/subscriptions/internal/repository"

	"github.com/google/uuid"
)

type Subscription struct {
	Repo   *repository.Subscription
	Logger *slog.Logger
}

func (s *Subscription) Create(ctx context.Context, in model.CreateSubscription) (*model.Subscription, error) {
	if err := model.ValidateCreate(in); err != nil {
		s.Logger.Debug("create validation failed", "err", err)
		return nil, apperrs.Wrap(err)
	}
	out, err := s.Repo.Create(ctx, in)
	if err != nil {
		s.Logger.Error("create subscription failed", "err", err)
		return nil, err
	}
	s.Logger.Info("subscription created", "id", out.ID, "user_id", out.UserID)
	return out, nil
}

func (s *Subscription) Get(ctx context.Context, id uuid.UUID) (*model.Subscription, error) {
	out, err := s.Repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			s.Logger.Debug("subscription not found", "id", id)
		} else {
			s.Logger.Error("get subscription failed", "id", id, "err", err)
		}
		return nil, err
	}
	return out, nil
}

func (s *Subscription) Update(ctx context.Context, id uuid.UUID, patch model.UpdateSubscription) (*model.Subscription, error) {
	if patch.Price != nil && *patch.Price <= 0 {
		return nil, apperrs.Validation("price must be positive")
	}
	if patch.ServiceName != nil && strings.TrimSpace(*patch.ServiceName) == "" {
		return nil, apperrs.Validation("service_name cannot be empty")
	}
	out, err := s.Repo.Update(ctx, id, patch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			s.Logger.Debug("update: not found", "id", id)
		} else {
			s.Logger.Error("update subscription failed", "id", id, "err", err)
		}
		return nil, err
	}
	s.Logger.Info("subscription updated", "id", id)
	return out, nil
}

func (s *Subscription) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.Repo.Delete(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			s.Logger.Debug("delete: not found", "id", id)
		} else {
			s.Logger.Error("delete subscription failed", "id", id, "err", err)
		}
		return err
	}
	s.Logger.Info("subscription deleted", "id", id)
	return nil
}

func (s *Subscription) List(ctx context.Context, f model.ListFilter) ([]model.Subscription, int, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	list, total, err := s.Repo.List(ctx, f)
	if err != nil {
		s.Logger.Error("list subscriptions failed", "err", err)
		return nil, 0, err
	}
	s.Logger.Debug("subscriptions listed", "count", len(list), "total", total)
	return list, total, nil
}

type CostResult struct {
	TotalRub      int64 `json:"total_rub"`
	From          string `json:"from"`
	To            string `json:"to"`
	Subscriptions int   `json:"subscriptions_considered"`
}

func (s *Subscription) TotalCost(ctx context.Context, q model.CostQuery) (*CostResult, error) {
	from, err := model.MonthYearToDate(q.FromMonthYear)
	if err != nil {
		return nil, apperrs.Wrap(err)
	}
	to, err := model.MonthYearToDate(q.ToMonthYear)
	if err != nil {
		return nil, apperrs.Wrap(err)
	}
	if to.Before(from) {
		return nil, apperrs.Validation("period end must not be before start")
	}

	subs, err := s.Repo.ListForCost(ctx, q.UserID, q.ServiceName)
	if err != nil {
		s.Logger.Error("cost query failed", "err", err)
		return nil, err
	}

	var total int64
	for _, sub := range subs {
		start, err := model.MonthYearToDate(sub.StartDate)
		if err != nil {
			s.Logger.Warn("skip bad start_date", "id", sub.ID, "err", err)
			continue
		}
		var endPtr *time.Time
		if sub.EndDate != nil {
			e, err := model.MonthYearToDate(*sub.EndDate)
			if err != nil {
				s.Logger.Warn("skip bad end_date", "id", sub.ID, "err", err)
				continue
			}
			endPtr = &e
		}
		months := model.OverlapMonths(&start, endPtr, from, to)
		if months > 0 {
			total += int64(months * sub.Price)
		}
	}

	s.Logger.Info("total cost computed",
		"from", q.FromMonthYear, "to", q.ToMonthYear,
		"rows", len(subs), "total_rub", total)

	return &CostResult{
		TotalRub:      total,
		From:          q.FromMonthYear,
		To:            q.ToMonthYear,
		Subscriptions: len(subs),
	}, nil
}
