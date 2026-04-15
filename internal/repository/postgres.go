package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"effective-mobile/subscriptions/internal/apperrs"
	"effective-mobile/subscriptions/internal/model"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("subscription not found")

type Subscription struct {
	Pool *pgxpool.Pool
}

func (r *Subscription) Create(ctx context.Context, in model.CreateSubscription) (*model.Subscription, error) {
	start, err := model.MonthYearToDate(in.StartDate)
	if err != nil {
		return nil, err
	}
	var endPtr *time.Time
	if in.EndDate != nil && strings.TrimSpace(*in.EndDate) != "" {
		e, err := model.MonthYearToDate(*in.EndDate)
		if err != nil {
			return nil, err
		}
		endPtr = &e
	}

	const q = `
		INSERT INTO subscriptions (service_name, price_rub, user_id, start_date, end_date)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, service_name, price_rub, user_id, start_date, end_date, created_at, updated_at
	`
	row := r.Pool.QueryRow(ctx, q, in.ServiceName, in.Price, in.UserID, start, endPtr)
	return scanSubscription(row)
}

func (r *Subscription) GetByID(ctx context.Context, id uuid.UUID) (*model.Subscription, error) {
	const q = `
		SELECT id, service_name, price_rub, user_id, start_date, end_date, created_at, updated_at
		FROM subscriptions WHERE id = $1
	`
	row := r.Pool.QueryRow(ctx, q, id)
	out, err := scanSubscription(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out, nil
}

func (r *Subscription) Update(ctx context.Context, id uuid.UUID, patch model.UpdateSubscription) (*model.Subscription, error) {
	cur, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	serviceName := cur.ServiceName
	if patch.ServiceName != nil {
		serviceName = *patch.ServiceName
	}
	price := cur.Price
	if patch.Price != nil {
		price = *patch.Price
	}
	userID := cur.UserID
	if patch.UserID != nil {
		userID = *patch.UserID
	}

	start, err := model.MonthYearToDate(cur.StartDate)
	if err != nil {
		return nil, err
	}
	if patch.StartDate != nil {
		start, err = model.MonthYearToDate(*patch.StartDate)
		if err != nil {
			return nil, err
		}
	}

	var endPtr *time.Time
	if cur.EndDate != nil {
		e, err := model.MonthYearToDate(*cur.EndDate)
		if err != nil {
			return nil, err
		}
		endPtr = &e
	}
	if patch.EndDate != nil {
		if strings.TrimSpace(*patch.EndDate) == "" {
			endPtr = nil
		} else {
			e, err := model.MonthYearToDate(*patch.EndDate)
			if err != nil {
				return nil, err
			}
			endPtr = &e
		}
	}

	if price <= 0 {
		return nil, apperrs.Validation("price must be positive")
	}
	if strings.TrimSpace(serviceName) == "" {
		return nil, apperrs.Validation("service_name is required")
	}
	if endPtr != nil && endPtr.Before(start) {
		return nil, apperrs.Validation("end_date must not be before start_date")
	}

	const q = `
		UPDATE subscriptions SET
			service_name = $2,
			price_rub = $3,
			user_id = $4,
			start_date = $5,
			end_date = $6,
			updated_at = now()
		WHERE id = $1
		RETURNING id, service_name, price_rub, user_id, start_date, end_date, created_at, updated_at
	`
	row := r.Pool.QueryRow(ctx, q, id, serviceName, price, userID, start, endPtr)
	return scanSubscription(row)
}

func (r *Subscription) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM subscriptions WHERE id = $1`
	ct, err := r.Pool.Exec(ctx, q, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Subscription) List(ctx context.Context, f model.ListFilter) ([]model.Subscription, int, error) {
	where := []string{"TRUE"}
	args := []any{}
	argN := 1

	if f.UserID != nil {
		where = append(where, fmt.Sprintf("user_id = $%d", argN))
		args = append(args, *f.UserID)
		argN++
	}
	if f.ServiceName != nil && strings.TrimSpace(*f.ServiceName) != "" {
		where = append(where, fmt.Sprintf("service_name = $%d", argN))
		args = append(args, strings.TrimSpace(*f.ServiceName))
		argN++
	}

	whereSQL := strings.Join(where, " AND ")

	countQ := "SELECT COUNT(*) FROM subscriptions WHERE " + whereSQL
	var total int
	if err := r.Pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `
		SELECT id, service_name, price_rub, user_id, start_date, end_date, created_at, updated_at
		FROM subscriptions WHERE ` + whereSQL + `
		ORDER BY created_at DESC
		LIMIT $` + fmt.Sprint(argN) + ` OFFSET $` + fmt.Sprint(argN+1)
	args = append(args, f.Limit, f.Offset)

	rows, err := r.Pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var list []model.Subscription
	for rows.Next() {
		s, err := scanSubscription(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, *s)
	}
	return list, total, rows.Err()
}

func (r *Subscription) ListForCost(ctx context.Context, userID *uuid.UUID, serviceName *string) ([]model.Subscription, error) {
	where := []string{"TRUE"}
	args := []any{}
	argN := 1
	if userID != nil {
		where = append(where, fmt.Sprintf("user_id = $%d", argN))
		args = append(args, *userID)
		argN++
	}
	if serviceName != nil && strings.TrimSpace(*serviceName) != "" {
		where = append(where, fmt.Sprintf("service_name = $%d", argN))
		args = append(args, strings.TrimSpace(*serviceName))
		argN++
	}
	whereSQL := strings.Join(where, " AND ")
	q := `
		SELECT id, service_name, price_rub, user_id, start_date, end_date, created_at, updated_at
		FROM subscriptions WHERE ` + whereSQL

	rows, err := r.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []model.Subscription
	for rows.Next() {
		s, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *s)
	}
	return list, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSubscription(row rowScanner) (*model.Subscription, error) {
	var (
		id, userID   uuid.UUID
		service      string
		price        int
		start, end   *time.Time
		created, upd time.Time
	)
	if err := row.Scan(&id, &service, &price, &userID, &start, &end, &created, &upd); err != nil {
		return nil, err
	}
	if start == nil {
		return nil, fmt.Errorf("start_date is null")
	}
	startStr := formatMonthYear(*start)
	var endStr *string
	if end != nil {
		s := formatMonthYear(*end)
		endStr = &s
	}
	return &model.Subscription{
		ID:          id,
		ServiceName: service,
		Price:       price,
		UserID:      userID,
		StartDate:   startStr,
		EndDate:     endStr,
		CreatedAt:   created,
		UpdatedAt:   upd,
	}, nil
}

func formatMonthYear(t time.Time) string {
	y, m, _ := t.Date()
	return fmt.Sprintf("%02d-%04d", int(m), y)
}
