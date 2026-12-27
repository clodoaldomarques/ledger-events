package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	require.NoError(t, err)
	return parsed
}

func int64Ptr(v int64) *int64 {
	return &v
}

func stringPtr(v string) *string {
	return &v
}

func validFilter(t *testing.T) EventFilter {
	t.Helper()
	return EventFilter{
		OrgID: "TN-A",
		From:  mustTime(t, "2026-01-01T00:00:00Z"),
		To:    mustTime(t, "2026-03-31T23:59:59Z"),
		Limit: DefaultLimit,
	}
}

func TestEventFilter_Validate(t *testing.T) {
	base := mustTime(t, "2026-01-31T10:00:00Z")

	tests := []struct {
		name    string
		mutate  func(*EventFilter)
		wantErr string
	}{
		{
			name:   "valid minimal filter",
			mutate: func(f *EventFilter) {},
		},
		{
			name: "valid filter with all optional fields",
			mutate: func(f *EventFilter) {
				f.CorrelationID = "cid-1"
				f.ProcessingCode = "101"
				f.ProgramID = int64Ptr(401)
				f.AccountID = stringPtr("00000000-0000-4000-8000-000000000001")
				f.Limit = MaxLimit
				f.Offset = 10
			},
		},
		{
			name: "valid from equal to",
			mutate: func(f *EventFilter) {
				f.From = base
				f.To = base
			},
		},
		{
			name: "valid exact three calendar months from january 31",
			mutate: func(f *EventFilter) {
				f.From = base
				f.To = mustTime(t, "2026-04-30T10:00:00Z")
			},
		},
		{
			name: "invalid one second after three calendar months",
			mutate: func(f *EventFilter) {
				f.From = base
				f.To = mustTime(t, "2026-04-30T10:00:01Z")
			},
			wantErr: "date range must not exceed 3 months",
		},
		{
			name: "invalid may first from january 31",
			mutate: func(f *EventFilter) {
				f.From = base
				f.To = mustTime(t, "2026-05-01T10:00:00Z")
			},
			wantErr: "date range must not exceed 3 months",
		},
		{
			name: "valid leap year clamp",
			mutate: func(f *EventFilter) {
				f.From = mustTime(t, "2023-11-30T12:00:00Z")
				f.To = mustTime(t, "2024-02-29T12:00:00Z")
			},
		},
		{
			name: "invalid after leap year clamp",
			mutate: func(f *EventFilter) {
				f.From = mustTime(t, "2023-11-30T12:00:00Z")
				f.To = mustTime(t, "2024-03-01T12:00:00Z")
			},
			wantErr: "date range must not exceed 3 months",
		},
		{
			name: "valid timezone offset converted to utc",
			mutate: func(f *EventFilter) {
				f.From = mustTime(t, "2026-01-31T10:00:00-03:00")
				f.To = mustTime(t, "2026-04-30T10:00:00-03:00")
			},
		},
		{
			name: "invalid timezone offset after three months",
			mutate: func(f *EventFilter) {
				f.From = mustTime(t, "2026-01-31T10:00:00-03:00")
				f.To = mustTime(t, "2026-04-30T10:00:01-03:00")
			},
			wantErr: "date range must not exceed 3 months",
		},
		{
			name: "invalid from after to",
			mutate: func(f *EventFilter) {
				f.From = mustTime(t, "2026-02-01T00:00:00Z")
				f.To = mustTime(t, "2026-01-01T00:00:00Z")
			},
			wantErr: "from must be before or equal to to",
		},
		{
			name: "invalid empty org",
			mutate: func(f *EventFilter) {
				f.OrgID = ""
			},
			wantErr: "org_id is required",
		},
		{
			name: "invalid blank org",
			mutate: func(f *EventFilter) {
				f.OrgID = "   "
			},
			wantErr: "org_id is required",
		},
		{
			name: "invalid zero from",
			mutate: func(f *EventFilter) {
				f.From = time.Time{}
			},
			wantErr: "from is required",
		},
		{
			name: "invalid zero to",
			mutate: func(f *EventFilter) {
				f.To = time.Time{}
			},
			wantErr: "to is required",
		},
		{
			name: "invalid zero program id",
			mutate: func(f *EventFilter) {
				f.ProgramID = int64Ptr(0)
			},
			wantErr: "program_id must be greater than zero",
		},
		{
			name: "invalid negative program id",
			mutate: func(f *EventFilter) {
				f.ProgramID = int64Ptr(-1)
			},
			wantErr: "program_id must be greater than zero",
		},
		{
			name: "invalid numeric account id",
			mutate: func(f *EventFilter) {
				f.AccountID = stringPtr("123")
			},
			wantErr: "account_id must be a valid UUID",
		},
		{
			name: "invalid nil account id",
			mutate: func(f *EventFilter) {
				f.AccountID = stringPtr("00000000-0000-0000-0000-000000000000")
			},
			wantErr: "account_id must be a valid UUID",
		},
		{
			name: "invalid malformed account id",
			mutate: func(f *EventFilter) {
				f.AccountID = stringPtr("not-a-uuid")
			},
			wantErr: "account_id must be a valid UUID",
		},
		{
			name: "invalid zero limit",
			mutate: func(f *EventFilter) {
				f.Limit = 0
			},
			wantErr: "limit must be between 1 and 200",
		},
		{
			name: "invalid limit above max",
			mutate: func(f *EventFilter) {
				f.Limit = MaxLimit + 1
			},
			wantErr: "limit must be between 1 and 200",
		},
		{
			name: "invalid negative offset",
			mutate: func(f *EventFilter) {
				f.Offset = -1
			},
			wantErr: "offset must be greater than or equal to zero",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filter := validFilter(t)
			tt.mutate(&filter)

			err := filter.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tt.wantErr, err.Error())
			var validationErr ErrValidation
			assert.ErrorAs(t, err, &validationErr)
		})
	}
}

func TestAddCalendarMonths(t *testing.T) {
	tests := []struct {
		name string
		from string
		want string
	}{
		{
			name: "normal month end",
			from: "2026-03-31T10:00:00Z",
			want: "2026-06-30T10:00:00Z",
		},
		{
			name: "january 31 clamps to april 30",
			from: "2026-01-31T10:00:00Z",
			want: "2026-04-30T10:00:00Z",
		},
		{
			name: "crosses year boundary",
			from: "2026-11-30T23:59:59Z",
			want: "2027-02-28T23:59:59Z",
		},
		{
			name: "leap year clamps to february 29",
			from: "2023-11-30T12:00:00Z",
			want: "2024-02-29T12:00:00Z",
		},
		{
			name: "converts offset to utc",
			from: "2026-01-31T23:00:00-03:00",
			want: "2026-05-01T02:00:00Z",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AddCalendarMonths(mustTime(t, tt.from), MaxRangeMonths)
			assert.Equal(t, mustTime(t, tt.want), got)
		})
	}
}
