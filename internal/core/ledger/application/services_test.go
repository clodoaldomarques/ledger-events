package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/ports"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/mock/gomock"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestService_CreateEvent(t *testing.T) {
	tests := []struct {
		name  string
		setup func(ctrl *gomock.Controller) *Service
		args  func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal)
		want  func(t *testing.T, evt domain.Event, e error)
	}{
		{
			name: "when calculate various values and save event with success",
			setup: func(ctrl *gomock.Controller) *Service {
				a := ports.NewMockEventConfigProvider(ctrl)
				scr := fakeScript("(Amounts.amount + Fees.iof) * (Fees.tax / Fees.iof) - Fees.tax")
				a.EXPECT().FindConfigByLevel(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(scr, nil).Times(1)

				r := ports.NewMockEventRepository(ctrl)
				r.EXPECT().SaveEvent(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				t := ports.NewMockEventPublisher(ctrl)
				t.EXPECT().Emit(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				return New(a, r, t)
			},
			args: func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) {
				return FakeEvent(), FakeAmount(), FakeFee()
			},
			want: func(t *testing.T, evt domain.Event, e error) {
				assert.Nil(t, e)
				got := decimal.NewFromFloat(150.00)
				assert.Equal(t, got.String(), evt.Entries[0].Amount.String())
			},
		},
		{
			name: "when pass single value and save event with success",
			setup: func(ctrl *gomock.Controller) *Service {
				a := ports.NewMockEventConfigProvider(ctrl)
				scr := fakeScript("Amounts.amount")
				a.EXPECT().FindConfigByLevel(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(scr, nil).Times(1)

				r := ports.NewMockEventRepository(ctrl)
				r.EXPECT().SaveEvent(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				t := ports.NewMockEventPublisher(ctrl)
				t.EXPECT().Emit(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				return New(a, r, t)
			},
			args: func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) {
				return FakeEvent(), FakeAmount(), FakeFee()
			},
			want: func(t *testing.T, evt domain.Event, e error) {
				assert.Nil(t, e)
				got := decimal.NewFromFloat(150.00)
				assert.Equal(t, got.String(), evt.Entries[0].Amount.String())
			},
		},
		{
			name: "when producer is balances",
			setup: func(ctrl *gomock.Controller) *Service {
				a := ports.NewMockEventConfigProvider(ctrl)
				scr := fakeScript("Sum(Amounts)")
				a.EXPECT().FindConfigByLevel(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(scr, nil).Times(1)

				r := ports.NewMockEventRepository(ctrl)
				r.EXPECT().SaveEvent(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				t := ports.NewMockEventPublisher(ctrl)
				t.EXPECT().Emit(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).Times(1)

				return New(a, r, t)
			},
			args: func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) {
				evt := FakeEvent()
				evt.Producer = domain.Balances
				return evt, map[string]decimal.Decimal{
					"available": decimal.NewFromInt(-100),
					"savings":   decimal.NewFromInt(10),
				}, FakeFee()
			},
			want: func(t *testing.T, evt domain.Event, e error) {
				assert.Nil(t, e)
				assert.Equal(t, "balances", evt.Producer)
				require.Len(t, evt.Entries, 1)
				assert.Equal(t, "-90", evt.Entries[0].Amount.String())
			},
		},
		{
			name: "when receive error on validate expression",
			setup: func(ctrl *gomock.Controller) *Service {
				a := ports.NewMockEventConfigProvider(ctrl)
				scr := fakeScript("jack sparrow is here")
				a.EXPECT().FindConfigByLevel(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(scr, nil).Times(1)
				r := ports.NewMockEventRepository(ctrl)
				t := ports.NewMockEventPublisher(ctrl)
				return New(a, r, t)
			},
			args: func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) {
				return FakeEvent(), FakeAmount(), FakeFee()
			},
			want: func(t *testing.T, evt domain.Event, e error) {
				assert.NotNil(t, e)
				assert.Equal(t, e.Error(), "invalid expression: jack sparrow is here")
			},
		},
		{
			name: "when script not found",
			setup: func(ctrl *gomock.Controller) *Service {
				a := ports.NewMockEventConfigProvider(ctrl)
				a.EXPECT().FindConfigByLevel(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, domain.ErrScriptNotFound{}).Times(1)
				r := ports.NewMockEventRepository(ctrl)
				t := ports.NewMockEventPublisher(ctrl)

				return New(a, r, t)
			},
			args: func() (domain.Event, map[string]decimal.Decimal, map[string]decimal.Decimal) {
				return FakeEvent(), FakeAmount(), FakeFee()
			},
			want: func(t *testing.T, evt domain.Event, e error) {
				assert.NotNil(t, e)
				assert.Equal(t, e.Error(), "ledger config not found")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()
			s := tt.setup(ctrl)
			e, a, f := tt.args()
			evt, err := s.CreateEvent(context.Background(), uuid.NewString(), e, a, f)
			tt.want(t, evt, err)
		})
	}
}

func TestService_ListEvents(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC)
	programID := int64(401)
	accountID := "00000000-0000-4000-8000-000000000001"

	baseFilter := func() domain.EventFilter {
		return domain.EventFilter{
			CorrelationID:  "cid-evt",
			ProcessingCode: "101",
			ProgramID:      &programID,
			AccountID:      &accountID,
			From:           from,
			To:             to,
			Limit:          50,
			Offset:         10,
		}
	}

	t.Run("lists events using tenant from authenticated header", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := ports.NewMockEventRepository(ctrl)

		expectedFilter := baseFilter()
		expectedFilter.OrgID = "TN-A"
		wantEvents := []domain.Event{{
			EventID:       "event-1",
			CorrelationID: "cid-evt",
			OrgID:         "TN-A",
			Entries:       []domain.Entry{{EntryTypeID: 101}},
		}}

		repo.EXPECT().
			ListEvents(gomock.Any(), "cid-req", expectedFilter).
			Return(wantEvents, true, nil).
			Times(1)

		svc := New(ports.NewMockEventConfigProvider(ctrl), repo, ports.NewMockEventPublisher(ctrl))
		filter := baseFilter()
		filter.OrgID = "TN-forged"

		events, hasMore, err := svc.ListEvents(context.Background(), "cid-req", " TN-A ", filter)

		require.NoError(t, err)
		assert.Equal(t, wantEvents, events)
		assert.True(t, hasMore)
	})

	t.Run("rejects empty tenant without querying repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := ports.NewMockEventRepository(ctrl)
		svc := New(ports.NewMockEventConfigProvider(ctrl), repo, ports.NewMockEventPublisher(ctrl))

		events, hasMore, err := svc.ListEvents(context.Background(), "cid-req", "   ", baseFilter())

		require.Error(t, err)
		var validationErr domain.ErrValidation
		assert.ErrorAs(t, err, &validationErr)
		assert.Equal(t, "org_id is required", err.Error())
		assert.Nil(t, events)
		assert.False(t, hasMore)
	})

	t.Run("rejects invalid period without querying repository", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := ports.NewMockEventRepository(ctrl)
		svc := New(ports.NewMockEventConfigProvider(ctrl), repo, ports.NewMockEventPublisher(ctrl))

		filter := baseFilter()
		filter.From = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)
		filter.To = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

		events, hasMore, err := svc.ListEvents(context.Background(), "cid-req", "TN-A", filter)

		require.Error(t, err)
		var validationErr domain.ErrValidation
		assert.ErrorAs(t, err, &validationErr)
		assert.Equal(t, "date range must not exceed 3 months", err.Error())
		assert.Nil(t, events)
		assert.False(t, hasMore)
	})

	t.Run("propagates repository error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		repo := ports.NewMockEventRepository(ctrl)
		dbErr := errors.New("database unavailable")

		expectedFilter := baseFilter()
		expectedFilter.OrgID = "TN-A"
		repo.EXPECT().
			ListEvents(gomock.Any(), "cid-req", expectedFilter).
			Return(nil, false, dbErr).
			Times(1)

		svc := New(ports.NewMockEventConfigProvider(ctrl), repo, ports.NewMockEventPublisher(ctrl))

		events, hasMore, err := svc.ListEvents(context.Background(), "cid-req", "TN-A", baseFilter())

		require.ErrorIs(t, err, dbErr)
		assert.Nil(t, events)
		assert.False(t, hasMore)
	})
}

func fakeScript(expr string) domain.Config {
	return stubConfig{
		description: "programa de teste",
		scripts: []stubScript{
			{
				id:          100,
				flow:        domain.Regular,
				description: "entrada de teste",
				expression:  expr,
			},
			{
				id:          101,
				flow:        domain.Migration,
				description: "entrada de teste",
				expression:  expr,
			},
			{
				id:          102,
				flow:        domain.Balances,
				description: "entrada de teste",
				expression:  expr,
			},
		},
	}
}

func FakeEvent() domain.Event {
	return domain.Event{
		EventID:        uuid.NewString(),
		OrgID:          "TN-123-456",
		AccountID:      "00000000-0000-4000-8000-000000000001",
		ProcessingCode: "b-612",
		ProgramID:      400,
		Producer:       "migration",
	}
}

func FakeAmount() map[string]decimal.Decimal {
	return map[string]decimal.Decimal{
		"amount": decimal.NewFromFloat(150.00),
	}

}

func FakeFee() map[string]decimal.Decimal {
	return map[string]decimal.Decimal{
		"iof": decimal.NewFromFloat(10.00),
		"tax": decimal.NewFromFloat(10.00),
	}
}
