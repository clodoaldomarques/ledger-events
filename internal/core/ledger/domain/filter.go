package domain

import (
	"fmt"
	"strings"
	"time"
)

const (
	DefaultLimit   = 50
	MaxLimit       = 200
	MaxRangeMonths = 3
)

type EventFilter struct {
	OrgID          string
	CorrelationID  string
	ProcessingCode string
	ProgramID      *int64
	AccountID      *int64
	From           time.Time
	To             time.Time
	Limit          int
	Offset         int
}

func (f EventFilter) Validate() error {
	if strings.TrimSpace(f.OrgID) == "" {
		return ErrValidation{Msg: "org_id is required"}
	}
	if f.From.IsZero() {
		return ErrValidation{Msg: "from is required"}
	}
	if f.To.IsZero() {
		return ErrValidation{Msg: "to is required"}
	}

	from := f.From.UTC()
	to := f.To.UTC()

	if to.Before(from) {
		return ErrValidation{Msg: "from must be before or equal to to"}
	}
	if to.After(AddCalendarMonths(from, MaxRangeMonths)) {
		return ErrValidation{Msg: fmt.Sprintf("date range must not exceed %d months", MaxRangeMonths)}
	}
	if f.ProgramID != nil && *f.ProgramID <= 0 {
		return ErrValidation{Msg: "program_id must be greater than zero"}
	}
	if f.AccountID != nil && *f.AccountID <= 0 {
		return ErrValidation{Msg: "account_id must be greater than zero"}
	}
	if f.Limit < 1 || f.Limit > MaxLimit {
		return ErrValidation{Msg: fmt.Sprintf("limit must be between 1 and %d", MaxLimit)}
	}
	if f.Offset < 0 {
		return ErrValidation{Msg: "offset must be greater than or equal to zero"}
	}

	return nil
}

// AddCalendarMonths adds calendar months preserving the time of day and
// clamping the day to the last day of the target month (for example,
// 2026-01-31 + 3 months = 2026-04-30).
func AddCalendarMonths(t time.Time, months int) time.Time {
	t = t.UTC()
	targetFirst := time.Date(
		t.Year(),
		t.Month()+time.Month(months),
		1,
		t.Hour(),
		t.Minute(),
		t.Second(),
		t.Nanosecond(),
		time.UTC,
	)
	lastDay := time.Date(targetFirst.Year(), targetFirst.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := t.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(
		targetFirst.Year(),
		targetFirst.Month(),
		day,
		t.Hour(),
		t.Minute(),
		t.Second(),
		t.Nanosecond(),
		time.UTC,
	)
}
