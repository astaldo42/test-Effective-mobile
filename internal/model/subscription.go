package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Subscription struct {
	ID          uuid.UUID  `json:"id"`
	ServiceName string     `json:"service_name"`
	Price       int        `json:"price"`
	UserID      uuid.UUID  `json:"user_id"`
	StartDate   string     `json:"start_date"`
	EndDate     *string    `json:"end_date,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type CreateSubscription struct {
	ServiceName string  `json:"service_name"`
	Price       int     `json:"price"`
	UserID      uuid.UUID `json:"user_id"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date,omitempty"`
}

type UpdateSubscription struct {
	ServiceName *string `json:"service_name,omitempty"`
	Price       *int    `json:"price,omitempty"`
	UserID      *uuid.UUID `json:"user_id,omitempty"`
	StartDate   *string `json:"start_date,omitempty"`
	EndDate     *string `json:"end_date,omitempty"`
}

type ListFilter struct {
	UserID      *uuid.UUID
	ServiceName *string
	Limit       int
	Offset      int
}

type CostQuery struct {
	FromMonthYear string
	ToMonthYear   string
	UserID        *uuid.UUID
	ServiceName   *string
}

// MonthYearToDate returns first day of month for MM-YYYY.
func MonthYearToDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, "-")
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("expected MM-YYYY, got %q", s)
	}
	month, err := strconv.Atoi(parts[0])
	if err != nil || month < 1 || month > 12 {
		return time.Time{}, fmt.Errorf("invalid month in %q", s)
	}
	year, err := strconv.Atoi(parts[1])
	if err != nil || year < 1 || year > 9999 {
		return time.Time{}, fmt.Errorf("invalid year in %q", s)
	}
	return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC), nil
}

func MonthIndex(t time.Time) int {
	y, m, _ := t.Date()
	return y*12 + int(m)
}

func OverlapMonths(subStart, subEnd *time.Time, periodFrom, periodTo time.Time) int {
	if subEnd != nil && subEnd.Before(*subStart) {
		return 0
	}
	pf := MonthIndex(periodFrom)
	pt := MonthIndex(periodTo)
	sf := MonthIndex(*subStart)
	var se int
	if subEnd == nil {
		se = pt
	} else {
		se = MonthIndex(*subEnd)
	}
	lo := sf
	if pf > lo {
		lo = pf
	}
	hi := se
	if pt < hi {
		hi = pt
	}
	if hi < lo {
		return 0
	}
	return hi - lo + 1
}

func ValidateCreate(in CreateSubscription) error {
	if strings.TrimSpace(in.ServiceName) == "" {
		return fmt.Errorf("service_name is required")
	}
	if in.Price <= 0 {
		return fmt.Errorf("price must be positive")
	}
	if in.UserID == uuid.Nil {
		return fmt.Errorf("user_id is required")
	}
	start, err := MonthYearToDate(in.StartDate)
	if err != nil {
		return err
	}
	if in.EndDate != nil && strings.TrimSpace(*in.EndDate) != "" {
		end, err := MonthYearToDate(*in.EndDate)
		if err != nil {
			return err
		}
		if end.Before(start) {
			return fmt.Errorf("end_date must not be before start_date")
		}
	}
	return nil
}

func StartPtr(t time.Time) *time.Time {
	return &t
}
