package application

import (
	"context"
	"strings"

	"github.com/clodoaldomarques/core-sdk/pkg/otel/tracer"
	"github.com/clodoaldomarques/core-sdk/pkg/zap/logger"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/ports"
	"github.com/shopspring/decimal"
)

type Service struct {
	api ports.EventConfigProvider
	rep ports.EventRepository
	top ports.EventPublisher
}

var _ ports.EventUseCase = (*Service)(nil)

func New(a ports.EventConfigProvider, r ports.EventRepository, t ports.EventPublisher) *Service {
	return &Service{
		rep: r,
		api: a,
		top: t,
	}
}

var p = map[string]func(domain.Config, *domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) error{
	domain.Regular:   domain.ProcessRegular,
	domain.Migration: domain.ProcessMigration,
	domain.Balances:  domain.ProcessBalances,
}

func (s Service) CreateEvent(ctx context.Context, cid string, e domain.Event, a, f map[string]decimal.Decimal) (domain.Event, error) {
	span, ctx := tracer.NewSpanFromContext(ctx, "Service::CreateEvent", map[string]any{
		"cid":   cid,
		"event": e,
	})
	defer span.End()

	c, err := s.api.FindConfigByLevel(ctx, cid, e.ProcessingCode, e.OrgID, e.ProgramID)
	if err != nil {
		span.AddAttributes(map[string]any{
			"account_id": e.AccountID,
			"event":      e,
		})
		span.SetError(err)
		return domain.Event{}, err
	}

	if err := p[e.Producer](c, &e, a, f); err != nil {
		span.AddAttributes(map[string]any{
			"account_id": e.AccountID,
			"event":      e,
		})
		span.SetError(err)
		return domain.Event{}, err
	}

	if err := e.Validate(); err != nil {
		span.AddAttributes(map[string]any{
			"account_id": e.AccountID,
			"event":      e,
		})
		span.SetError(err)
		return domain.Event{}, err
	}

	if err := s.rep.SaveEvent(ctx, cid, e); err != nil {
		span.AddAttributes(map[string]any{
			"account_id": e.AccountID,
			"event":      e,
		})
		span.SetError(err)
		return domain.Event{}, err
	}

	if err := s.top.Emit(ctx, cid, e); err != nil {
		span.AddAttributes(map[string]any{
			"account_id": e.AccountID,
			"event":      e,
		})
		span.SetError(err)
		return domain.Event{}, err
	}

	return e, nil
}

func (s Service) ListEvents(ctx context.Context, cid string, orgID string, filter domain.EventFilter) ([]domain.Event, bool, error) {
	filter.OrgID = strings.TrimSpace(orgID)

	span, ctx := tracer.NewSpanFromContext(ctx, "Service::ListEvents", map[string]any{
		"cid":    cid,
		"org_id": filter.OrgID,
		"filter": filter,
	})
	defer span.End()

	if err := filter.Validate(); err != nil {
		span.SetError(err)
		return nil, false, err
	}

	events, hasMore, err := s.rep.ListEvents(ctx, cid, filter)
	if err != nil {
		span.SetError(err)
		logger.Error(ctx, "error on list events", logger.Fields{
			"cid":    cid,
			"org_id": filter.OrgID,
			"error":  err.Error(),
		})
		return nil, false, err
	}

	logger.Info(ctx, "events listed", logger.Fields{
		"cid":             cid,
		"org_id":          filter.OrgID,
		"correlation_id":  filter.CorrelationID,
		"processing_code": filter.ProcessingCode,
		"program_id":      filter.ProgramID,
		"account_id":      filter.AccountID,
		"from":            filter.From,
		"to":              filter.To,
		"limit":           filter.Limit,
		"offset":          filter.Offset,
		"count":           len(events),
		"has_more":        hasMore,
	})

	return events, hasMore, nil
}
