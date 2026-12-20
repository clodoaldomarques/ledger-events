package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/clodoaldomarques/core-sdk/pkg/otel/tracer"
	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/ports"
)

var (
	INSERT_EVENT = `INSERT INTO event 
		(event_id, correlation_id, org_id, processing_code, program_id, account_id, description, producer, created_at)
	VALUES
		(?, ?, ?, ?, ?, ?, ?, ?, ?);`
	INSERT_ENTRIES = `INSERT INTO entry
		(event_id, entry_type_id, amount, debit_account, credit_account, description)
	VALUES
		(?, ?, ?, ?, ?, ?);`
	SELECT_EVENTS_BASE = `SELECT event_id, correlation_id, org_id, processing_code, program_id, account_id, description, producer, created_at
		FROM event
		WHERE org_id = ? AND created_at >= ? AND created_at <= ?`
	SELECT_ENTRIES_BASE = `SELECT event_id, entry_type_id, amount, debit_account, credit_account, description
		FROM entry
		WHERE event_id IN (%s)
		ORDER BY event_id ASC, entry_type_id ASC`
)

type Repository struct {
	db *sql.DB
}

var (
	_ ports.EventRepository = (*Repository)(nil)
	_ ports.HealthChecker   = (*Repository)(nil)
)

func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r Repository) Close() {
	r.db.Close()
}

func (r Repository) SaveEvent(ctx context.Context, cid string, e domain.Event) error {
	span, ctx := tracer.NewSpanFromContext(ctx, "Repository::SaveEvent", map[string]any{
		"cid":   cid,
		"event": e,
	})
	defer span.End()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		span.SetError(err)
		logger.Error(ctx, "error on start new transaction", logger.Fields{"event": e, "error": err.Error()})
		return err
	}
	defer tx.Rollback()

	evt, err := buildEventTable(cid, e)
	stat, err := tx.Prepare(INSERT_EVENT)
	if err != nil {
		span.SetError(err)
		logger.Error(ctx, "error on prepare statement", logger.Fields{"event": e, "error": err.Error(), "sql": INSERT_EVENT})
		return err
	}
	_, err = stat.Exec(
		evt.EventID,
		evt.CorrelationID,
		evt.OrgID,
		evt.ProcessingCode,
		evt.ProgramID,
		evt.AccountID,
		evt.Description,
		evt.Producer,
		evt.CreatedAt,
	)
	if err != nil {
		span.SetError(err)
		return err
	}

	for _, etr := range evt.Entries {
		stat, err = tx.Prepare(INSERT_ENTRIES)
		if err != nil {
			span.SetError(err)
			logger.Error(ctx, "error on save new entry", logger.Fields{"event": e, "entry": etr, "error": err.Error(), "sql": INSERT_ENTRIES})
			return err
		}
		defer stat.Close()

		_, err = stat.Exec(
			etr.EventID,
			etr.EntryTypeID,
			etr.Amount,
			etr.DebitAccount,
			etr.CreditAccount,
			etr.Description,
		)
		if err != nil {
			span.SetError(err)
			return err
		}
	}

	tx.Commit()
	return nil
}

func (r Repository) Health(ctx context.Context) error {
	return r.db.PingContext(ctx)
}

func buildListEventsQuery(filter domain.EventFilter) (string, []any) {
	query := SELECT_EVENTS_BASE
	args := []any{filter.OrgID, filter.From.UTC(), filter.To.UTC()}

	if filter.CorrelationID != "" {
		query += " AND correlation_id = ?"
		args = append(args, filter.CorrelationID)
	}
	if filter.ProcessingCode != "" {
		query += " AND processing_code = ?"
		args = append(args, filter.ProcessingCode)
	}
	if filter.ProgramID != nil {
		query += " AND program_id = ?"
		args = append(args, *filter.ProgramID)
	}
	if filter.AccountID != nil {
		query += " AND account_id = ?"
		args = append(args, *filter.AccountID)
	}

	query += " ORDER BY created_at DESC, event_id DESC LIMIT ? OFFSET ?"
	args = append(args, filter.Limit+1, filter.Offset)

	return query, args
}

func (r Repository) ListEvents(ctx context.Context, cid string, filter domain.EventFilter) ([]domain.Event, bool, error) {
	span, ctx := tracer.NewSpanFromContext(ctx, "Repository::ListEvents", map[string]any{
		"cid":    cid,
		"org_id": filter.OrgID,
		"filter": filter,
	})
	defer span.End()

	if err := filter.Validate(); err != nil {
		span.SetError(err)
		return nil, false, err
	}

	query, args := buildListEventsQuery(filter)
	events, err := r.queryEvents(ctx, query, args, filter.Limit+1)
	if err != nil {
		span.SetError(err)
		logger.Error(ctx, "error on query events", logger.Fields{
			"cid":    cid,
			"org_id": filter.OrgID,
			"error":  err.Error(),
		})
		return nil, false, err
	}

	hasMore := len(events) > filter.Limit
	if hasMore {
		events = events[:filter.Limit]
	}

	if len(events) > 0 {
		if err := r.loadEntries(ctx, events); err != nil {
			span.SetError(err)
			logger.Error(ctx, "error on load event entries", logger.Fields{
				"cid":    cid,
				"org_id": filter.OrgID,
				"error":  err.Error(),
			})
			return nil, false, err
		}
	}

	return events, hasMore, nil
}

func (r Repository) queryEvents(ctx context.Context, query string, args []any, capacity int) ([]domain.Event, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]domain.Event, 0, capacity)
	for rows.Next() {
		var (
			evt            domain.Event
			processingCode sql.NullString
			createdAt      sql.NullTime
		)
		if err := rows.Scan(
			&evt.EventID,
			&evt.CorrelationID,
			&evt.OrgID,
			&processingCode,
			&evt.ProgramID,
			&evt.AccountID,
			&evt.Description,
			&evt.Producer,
			&createdAt,
		); err != nil {
			return nil, err
		}
		if processingCode.Valid {
			evt.ProcessingCode = processingCode.String
		}
		if createdAt.Valid {
			evt.CreatedAt = createdAt.Time
		}
		events = append(events, evt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}

func (r Repository) loadEntries(ctx context.Context, events []domain.Event) error {
	placeholders := make([]string, len(events))
	args := make([]any, len(events))
	index := make(map[string]int, len(events))

	for i := range events {
		placeholders[i] = "?"
		args[i] = events[i].EventID
		index[events[i].EventID] = i
	}

	query := fmt.Sprintf(SELECT_ENTRIES_BASE, strings.Join(placeholders, ", "))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			eventID       string
			entry         domain.Entry
			debitAccount  sql.NullString
			creditAccount sql.NullString
		)
		if err := rows.Scan(
			&eventID,
			&entry.EntryTypeID,
			&entry.Amount,
			&debitAccount,
			&creditAccount,
			&entry.Description,
		); err != nil {
			return err
		}
		if debitAccount.Valid {
			entry.DebitAccount = debitAccount.String
		}
		if creditAccount.Valid {
			entry.CreditAccount = creditAccount.String
		}
		if i, ok := index[eventID]; ok {
			events[i].Entries = append(events[i].Entries, entry)
		}
	}

	return rows.Err()
}
