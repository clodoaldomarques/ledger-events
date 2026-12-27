package mysql

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func driverArgs(args []any) []driver.Value {
	values := make([]driver.Value, len(args))
	for i, arg := range args {
		values[i] = arg
	}
	return values
}

func testFilter(t *testing.T) domain.EventFilter {
	t.Helper()
	from := time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 4, 30, 10, 0, 0, 0, time.UTC)
	return domain.EventFilter{
		OrgID: "TN-A",
		From:  from,
		To:    to,
		Limit: domain.DefaultLimit,
	}
}

func TestBuildListEventsQuery(t *testing.T) {
	t.Run("minimal filter keeps tenant and period mandatory", func(t *testing.T) {
		filter := testFilter(t)

		query, args := buildListEventsQuery(filter)

		assert.Contains(t, query, "WHERE org_id = ? AND created_at >= ? AND created_at <= ?")
		assert.NotContains(t, query, "correlation_id = ?")
		assert.NotContains(t, query, "processing_code = ?")
		assert.NotContains(t, query, "program_id = ?")
		assert.NotContains(t, query, "account_id = ?")
		assert.Contains(t, query, "ORDER BY created_at DESC, event_id DESC LIMIT ? OFFSET ?")
		assert.Equal(t, []any{
			"TN-A",
			filter.From.UTC(),
			filter.To.UTC(),
			domain.DefaultLimit + 1,
			0,
		}, args)
	})

	t.Run("all optional filters are parameterized in order", func(t *testing.T) {
		filter := testFilter(t)
		filter.CorrelationID = "abc-123"
		filter.ProcessingCode = "101"
		programID := int64(401)
		accountID := "00000000-0000-4000-8000-000000000001"
		filter.ProgramID = &programID
		filter.AccountID = &accountID
		filter.Limit = 10
		filter.Offset = 20
		zone := time.FixedZone("BRT", -3*60*60)
		filter.From = time.Date(2026, 1, 31, 10, 0, 0, 0, zone)

		query, args := buildListEventsQuery(filter)

		assert.Contains(t, query, "AND correlation_id = ?")
		assert.Contains(t, query, "AND processing_code = ?")
		assert.Contains(t, query, "AND program_id = ?")
		assert.Contains(t, query, "AND account_id = ?")
		assert.Equal(t, []any{
			"TN-A",
			filter.From.UTC(),
			filter.To.UTC(),
			"abc-123",
			"101",
			int64(401),
			"00000000-0000-4000-8000-000000000001",
			11,
			20,
		}, args)
	})
}

func TestRepository_ListEvents_HasMoreAndEntries(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)
	filter.CorrelationID = "abc-123"
	filter.ProcessingCode = "101"
	programID := int64(401)
	accountID := "00000000-0000-4000-8000-000000000001"
	filter.ProgramID = &programID
	filter.AccountID = &accountID
	filter.Limit = 1

	query, args := buildListEventsQuery(filter)
	createdAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(driverArgs(args)...).
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "correlation_id", "org_id", "processing_code",
			"program_id", "account_id", "description", "producer", "created_at",
		}).
			AddRow("event-2", "abc-123", "TN-A", "101", int64(401), "00000000-0000-4000-8000-000000000001", "desc 2", "balances", createdAt).
			AddRow("event-1", "abc-124", "TN-A", "102", int64(401), "00000000-0000-4000-8000-000000000001", "desc 1", "regular", createdAt.Add(-time.Hour)))

	entriesQuery := fmt.Sprintf(SELECT_ENTRIES_BASE, "?")
	mock.ExpectQuery(regexp.QuoteMeta(entriesQuery)).
		WithArgs("event-2").
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "entry_type_id", "amount", "debit_account", "credit_account", "description",
		}).
			AddRow("event-2", int64(101), "165.99", "12345", nil, "débito").
			AddRow("event-2", int64(102), "-10.5", nil, "67890", "crédito"))

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.NoError(t, err)
	assert.True(t, hasMore)
	require.Len(t, events, 1)

	evt := events[0]
	assert.Equal(t, "event-2", evt.EventID)
	assert.Equal(t, "abc-123", evt.CorrelationID)
	assert.Equal(t, "TN-A", evt.OrgID)
	assert.Equal(t, "101", evt.ProcessingCode)
	assert.Equal(t, int64(401), evt.ProgramID)
	assert.Equal(t, "00000000-0000-4000-8000-000000000001", evt.AccountID)
	assert.Equal(t, "desc 2", evt.Description)
	assert.Equal(t, "balances", evt.Producer)
	assert.Equal(t, createdAt, evt.CreatedAt)
	require.Len(t, evt.Entries, 2)
	assert.Equal(t, int64(101), evt.Entries[0].EntryTypeID)
	assert.Equal(t, "165.99", evt.Entries[0].Amount.String())
	assert.Equal(t, "12345", evt.Entries[0].DebitAccount)
	assert.Empty(t, evt.Entries[0].CreditAccount)
	assert.Equal(t, "débito", evt.Entries[0].Description)
	assert.Equal(t, int64(102), evt.Entries[1].EntryTypeID)
	assert.Equal(t, "-10.5", evt.Entries[1].Amount.String())
	assert.Empty(t, evt.Entries[1].DebitAccount)
	assert.Equal(t, "67890", evt.Entries[1].CreditAccount)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_ListEvents_GroupsEntriesPerEvent(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)
	filter.Limit = 10

	query, args := buildListEventsQuery(filter)
	createdAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(driverArgs(args)...).
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "correlation_id", "org_id", "processing_code",
			"program_id", "account_id", "description", "producer", "created_at",
		}).
			AddRow("event-2", "cid-2", "TN-A", nil, int64(401), "00000000-0000-4000-8000-000000000001", "desc 2", "balances", createdAt).
			AddRow("event-1", "cid-1", "TN-A", "101", int64(401), "00000000-0000-4000-8000-000000000001", "desc 1", "regular", createdAt.Add(-time.Hour)))

	entriesQuery := fmt.Sprintf(SELECT_ENTRIES_BASE, "?, ?")
	mock.ExpectQuery(regexp.QuoteMeta(entriesQuery)).
		WithArgs("event-2", "event-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "entry_type_id", "amount", "debit_account", "credit_account", "description",
		}).
			AddRow("event-1", int64(101), "10.1", "", "", "entry 1.1").
			AddRow("event-1", int64(102), "10.2", "", "", "entry 1.2").
			AddRow("event-2", int64(101), "20.1", "", "", "entry 2.1"))

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.NoError(t, err)
	assert.False(t, hasMore)
	require.Len(t, events, 2)

	assert.Equal(t, "event-2", events[0].EventID)
	assert.Empty(t, events[0].ProcessingCode)
	require.Len(t, events[0].Entries, 1)
	assert.Equal(t, int64(101), events[0].Entries[0].EntryTypeID)
	assert.Equal(t, "entry 2.1", events[0].Entries[0].Description)

	assert.Equal(t, "event-1", events[1].EventID)
	assert.Equal(t, "101", events[1].ProcessingCode)
	require.Len(t, events[1].Entries, 2)
	assert.Equal(t, int64(101), events[1].Entries[0].EntryTypeID)
	assert.Equal(t, int64(102), events[1].Entries[1].EntryTypeID)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_ListEvents_NoEventsSkipsEntriesQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)

	query, args := buildListEventsQuery(filter)
	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(driverArgs(args)...).
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "correlation_id", "org_id", "processing_code",
			"program_id", "account_id", "description", "producer", "created_at",
		}))

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.NoError(t, err)
	assert.NotNil(t, events)
	assert.Empty(t, events)
	assert.False(t, hasMore)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_ListEvents_RejectsEmptyOrgWithoutQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)
	filter.OrgID = "   "

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.Error(t, err)
	var validationErr domain.ErrValidation
	assert.ErrorAs(t, err, &validationErr)
	assert.Nil(t, events)
	assert.False(t, hasMore)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_ListEvents_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)
	query, args := buildListEventsQuery(filter)
	dbErr := errors.New("connection refused")

	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(driverArgs(args)...).
		WillReturnError(dbErr)

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.ErrorIs(t, err, dbErr)
	assert.Nil(t, events)
	assert.False(t, hasMore)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestRepository_ListEvents_EntriesQueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := New(db)
	filter := testFilter(t)
	query, args := buildListEventsQuery(filter)
	createdAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	dbErr := errors.New("entries unavailable")

	mock.ExpectQuery(regexp.QuoteMeta(query)).
		WithArgs(driverArgs(args)...).
		WillReturnRows(sqlmock.NewRows([]string{
			"event_id", "correlation_id", "org_id", "processing_code",
			"program_id", "account_id", "description", "producer", "created_at",
		}).AddRow("event-1", "cid-1", "TN-A", "101", int64(401), "00000000-0000-4000-8000-000000000001", "desc", "regular", createdAt))

	entriesQuery := fmt.Sprintf(SELECT_ENTRIES_BASE, "?")
	mock.ExpectQuery(regexp.QuoteMeta(entriesQuery)).
		WithArgs("event-1").
		WillReturnError(dbErr)

	events, hasMore, err := repo.ListEvents(context.Background(), "cid-req", filter)

	require.ErrorIs(t, err, dbErr)
	assert.Nil(t, events)
	assert.False(t, hasMore)
	require.NoError(t, mock.ExpectationsWereMet())
}
