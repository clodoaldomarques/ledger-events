package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/labstack/echo/v4"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeUseCase struct {
	calls   int
	cid     string
	event   domain.Event
	amounts map[string]decimal.Decimal
	fees    map[string]decimal.Decimal
	err     error

	listCalls   int
	listCID     string
	listOrgID   string
	listFilter  domain.EventFilter
	listEvents  []domain.Event
	listHasMore bool
	listErr     error
}

func (f *fakeUseCase) CreateEvent(_ context.Context, cid string, e domain.Event, amounts, fees map[string]decimal.Decimal) (domain.Event, error) {
	f.calls++
	f.cid = cid
	f.event = e
	f.amounts = amounts
	f.fees = fees
	if f.err != nil {
		return domain.Event{}, f.err
	}
	return e, nil
}

func (f *fakeUseCase) ListEvents(_ context.Context, cid, orgID string, filter domain.EventFilter) ([]domain.Event, bool, error) {
	f.listCalls++
	f.listCID = cid
	f.listOrgID = orgID
	f.listFilter = filter
	if f.listErr != nil {
		return nil, false, f.listErr
	}
	return f.listEvents, f.listHasMore, nil
}

func newTestServer(uc *fakeUseCase) *echo.Echo {
	e := echo.New()
	h := NewHandler(uc)
	e.POST("/v1/ledger/events", h.CreateEvent)
	e.GET("/v1/ledger/events", h.ListEvents)
	return e
}

const validBody = `{
	"processing_code": "b-612",
	"program_id": 400,
	"account_id": "00000000-0000-4000-8000-000000000001",
	"producer": "regular",
	"amounts": {"amount": 150},
	"fees": {"iof": 15}
}`

func TestCreateEvent(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(validBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-123")
	req.Header.Set("x-cid", "cid-fixo")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, 1, uc.calls)
	assert.Equal(t, "cid-fixo", uc.cid)
	assert.Equal(t, "TN-123", uc.event.OrgID)
	assert.Equal(t, "b-612", uc.event.ProcessingCode)
	assert.Equal(t, int64(400), uc.event.ProgramID)
	assert.Equal(t, "00000000-0000-4000-8000-000000000001", uc.event.AccountID)
	assert.Equal(t, domain.Regular, uc.event.Producer)
	assert.Equal(t, "150", uc.amounts["amount"].String())
	assert.Equal(t, "15", uc.fees["iof"].String())
	assert.NotEmpty(t, uc.event.EventID)
	assert.False(t, uc.event.CreatedAt.IsZero())

	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, uc.event.EventID, response["event_id"])
	assert.Equal(t, "TN-123", response["org_id"])
}

func TestCreateEvent_GeneratesCID(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(validBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	assert.NotEmpty(t, uc.cid)
}

func TestCreateEvent_UseCaseError(t *testing.T) {
	uc := &fakeUseCase{err: domain.ErrScriptNotFound{}}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(validBody))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{"message":"ledger config not found"}`, rec.Body.String())
}

func TestCreateEvent_InvalidBody(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(`{"processing_code":`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, 0, uc.calls)
}

func TestCreateEvent_AccountIDValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "missing", body: `{"processing_code":"b-612","program_id":400,"producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
		{name: "empty", body: `{"processing_code":"b-612","program_id":400,"account_id":"","producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
		{name: "malformed", body: `{"processing_code":"b-612","program_id":400,"account_id":"abc","producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
		{name: "numeric json", body: `{"processing_code":"b-612","program_id":400,"account_id":123,"producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
		{name: "numeric string", body: `{"processing_code":"b-612","program_id":400,"account_id":"123","producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
		{name: "nil uuid", body: `{"processing_code":"b-612","program_id":400,"account_id":"00000000-0000-0000-0000-000000000000","producer":"regular","amounts":{"amount":150},"fees":{"iof":15}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUseCase{}
			e := newTestServer(uc)
			req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(tt.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("x-tenant", "TN-123")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.JSONEq(t, `{"message":"account_id must be a valid UUID"}`, rec.Body.String())
			assert.Zero(t, uc.calls)
		})
	}
}

func TestCreateEvent_NormalizesAccountID(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)
	body := strings.Replace(validBody, "00000000-0000-4000-8000-000000000001", "6F1C3A52-9D1E-4F0B-8A5C-2B7E4C1D9F30", 1)
	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/events", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-tenant", "TN-123")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", uc.event.AccountID)
	var response map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", response["account_id"])
}

func TestListEvents_Success(t *testing.T) {
	createdAt := time.Date(2026, 2, 10, 15, 0, 0, 0, time.UTC)
	uc := &fakeUseCase{
		listHasMore: true,
		listEvents: []domain.Event{
			{
				EventID:        "event-1",
				CorrelationID:  "corr-1",
				OrgID:          "TN-A",
				ProcessingCode: "101",
				ProgramID:      401,
				AccountID:      "00000000-0000-4000-8000-000000000001",
				Description:    "Compra a vista",
				Producer:       domain.Balances,
				CreatedAt:      createdAt,
				Entries: []domain.Entry{
					{
						EntryTypeID:   101,
						Amount:        decimal.RequireFromString("165.99"),
						DebitAccount:  "12345",
						CreditAccount: "67890",
						Description:   "Débito",
					},
					{
						EntryTypeID: 102,
						Amount:      decimal.RequireFromString("-165.99"),
						Description: "Crédito",
					},
				},
			},
			{
				EventID:       "event-2",
				CorrelationID: "corr-2",
				OrgID:         "TN-A",
				CreatedAt:     createdAt.Add(-time.Hour),
			},
		},
	}
	e := newTestServer(uc)

	q := url.Values{}
	q.Set("from", "2026-01-01T00:00:00Z")
	q.Set("to", "2026-03-31T23:59:59Z")
	q.Set("correlation_id", "corr-1")
	q.Set("processing_code", "101")
	q.Set("program_id", "401")
	q.Set("account_id", "6F1C3A52-9D1E-4F0B-8A5C-2B7E4C1D9F30")
	q.Set("limit", "10")
	q.Set("offset", "5")

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?"+q.Encode(), nil)
	req.Header.Set("x-tenant", "TN-A")
	req.Header.Set("x-cid", "cid-fixo")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, uc.listCalls)
	assert.Equal(t, "cid-fixo", uc.listCID)
	assert.Equal(t, "TN-A", uc.listOrgID)
	assert.Equal(t, "TN-A", uc.listFilter.OrgID)
	assert.Equal(t, "corr-1", uc.listFilter.CorrelationID)
	assert.Equal(t, "101", uc.listFilter.ProcessingCode)
	require.NotNil(t, uc.listFilter.ProgramID)
	assert.Equal(t, int64(401), *uc.listFilter.ProgramID)
	require.NotNil(t, uc.listFilter.AccountID)
	assert.Equal(t, "6f1c3a52-9d1e-4f0b-8a5c-2b7e4c1d9f30", *uc.listFilter.AccountID)
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), uc.listFilter.From)
	assert.Equal(t, time.Date(2026, 3, 31, 23, 59, 59, 0, time.UTC), uc.listFilter.To)
	assert.Equal(t, 10, uc.listFilter.Limit)
	assert.Equal(t, 5, uc.listFilter.Offset)

	var resp ListEventsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp.Events, 2)
	assert.Equal(t, PaginationResponse{Limit: 10, Offset: 5, HasMore: true}, resp.Pagination)

	first := resp.Events[0]
	assert.Equal(t, "event-1", first.EventID)
	assert.Equal(t, "corr-1", first.CorrelationID)
	assert.Equal(t, "TN-A", first.OrgID)
	assert.Equal(t, "101", first.ProcessingCode)
	assert.Equal(t, int64(401), first.ProgramID)
	assert.Equal(t, "00000000-0000-4000-8000-000000000001", first.AccountID)
	assert.Equal(t, "Compra a vista", first.Description)
	assert.Equal(t, domain.Balances, first.Producer)
	assert.Equal(t, createdAt, first.CreatedAt)
	require.Len(t, first.Entries, 2)
	assert.Equal(t, int64(101), first.Entries[0].EntryTypeID)
	assert.Equal(t, "165.99", first.Entries[0].Amount.String())
	assert.Equal(t, "12345", first.Entries[0].DebitAccount)
	assert.Equal(t, "67890", first.Entries[0].CreditAccount)
	assert.Equal(t, int64(102), first.Entries[1].EntryTypeID)
	assert.Equal(t, "-165.99", first.Entries[1].Amount.String())

	second := resp.Events[1]
	assert.NotNil(t, second.Entries)
	assert.Empty(t, second.Entries)
	assert.Contains(t, rec.Body.String(), `"entries":[]`)
}

func TestListEvents_DefaultsAndGeneratesCID(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-01-31T23:59:59Z", nil)
	req.Header.Set("x-tenant", "TN-A")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, uc.listCalls)
	assert.NotEmpty(t, uc.listCID)
	assert.Equal(t, domain.DefaultLimit, uc.listFilter.Limit)
	assert.Equal(t, 0, uc.listFilter.Offset)
	assert.Nil(t, uc.listFilter.ProgramID)
	assert.Nil(t, uc.listFilter.AccountID)
	assert.Empty(t, uc.listFilter.CorrelationID)
	assert.Empty(t, uc.listFilter.ProcessingCode)
	assert.Contains(t, rec.Body.String(), `"events":[]`)
	assert.Contains(t, rec.Body.String(), `"has_more":false`)
}

func TestListEvents_ForbidsOrgIDQuery(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-01-31T23:59:59Z&org_id=TN-B", nil)
	req.Header.Set("x-tenant", "TN-A")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{"message":"org_id is not an accepted query parameter"}`, rec.Body.String())
	assert.Equal(t, 0, uc.listCalls)
}

func TestListEvents_ValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(url.Values)
		wantStatus int
	}{
		{
			name: "missing from",
			mutate: func(q url.Values) {
				q.Del("from")
			},
		},
		{
			name: "missing to",
			mutate: func(q url.Values) {
				q.Del("to")
			},
		},
		{
			name: "invalid from format",
			mutate: func(q url.Values) {
				q.Set("from", "2026-01-01")
			},
		},
		{
			name: "invalid to format",
			mutate: func(q url.Values) {
				q.Set("to", "not-a-date")
			},
		},
		{
			name: "from after to",
			mutate: func(q url.Values) {
				q.Set("from", "2026-02-01T00:00:00Z")
				q.Set("to", "2026-01-01T00:00:00Z")
			},
		},
		{
			name: "range above three calendar months",
			mutate: func(q url.Values) {
				q.Set("from", "2026-01-31T10:00:00Z")
				q.Set("to", "2026-05-01T10:00:00Z")
			},
		},
		{
			name: "non numeric program id",
			mutate: func(q url.Values) {
				q.Set("program_id", "abc")
			},
		},
		{
			name: "empty program id when present",
			mutate: func(q url.Values) {
				q.Set("program_id", "")
			},
		},
		{
			name: "zero program id",
			mutate: func(q url.Values) {
				q.Set("program_id", "0")
			},
		},
		{
			name: "malformed account id",
			mutate: func(q url.Values) {
				q.Set("account_id", "abc")
			},
		},
		{
			name: "numeric account id",
			mutate: func(q url.Values) {
				q.Set("account_id", "123")
			},
		},
		{
			name: "nil account id",
			mutate: func(q url.Values) {
				q.Set("account_id", "00000000-0000-0000-0000-000000000000")
			},
		},
		{
			name: "non numeric limit",
			mutate: func(q url.Values) {
				q.Set("limit", "abc")
			},
		},
		{
			name: "empty limit when present",
			mutate: func(q url.Values) {
				q.Set("limit", "")
			},
		},
		{
			name: "zero limit",
			mutate: func(q url.Values) {
				q.Set("limit", "0")
			},
		},
		{
			name: "limit above max",
			mutate: func(q url.Values) {
				q.Set("limit", "201")
			},
		},
		{
			name: "non numeric offset",
			mutate: func(q url.Values) {
				q.Set("offset", "abc")
			},
		},
		{
			name: "negative offset",
			mutate: func(q url.Values) {
				q.Set("offset", "-1")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeUseCase{}
			e := newTestServer(uc)

			q := url.Values{}
			q.Set("from", "2026-01-01T00:00:00Z")
			q.Set("to", "2026-01-31T23:59:59Z")
			tt.mutate(q)

			req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?"+q.Encode(), nil)
			req.Header.Set("x-tenant", "TN-A")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Equal(t, 0, uc.listCalls)
			var body map[string]string
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			assert.NotEmpty(t, body["message"])
		})
	}
}

func TestListEvents_UseCaseValidationError(t *testing.T) {
	uc := &fakeUseCase{listErr: domain.ErrValidation{Msg: "org_id is required"}}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-01-31T23:59:59Z", nil)
	req.Header.Set("x-tenant", "TN-A")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{"message":"org_id is required"}`, rec.Body.String())
	assert.Equal(t, 1, uc.listCalls)
}

func TestListEvents_InternalError(t *testing.T) {
	uc := &fakeUseCase{listErr: errors.New("boom: mysql credentials")}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-01-31T23:59:59Z", nil)
	req.Header.Set("x-tenant", "TN-A")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"message":"internal server error"}`, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "mysql")
	assert.Equal(t, 1, uc.listCalls)
}

func TestListEvents_MissingTenant(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&to=2026-01-31T23:59:59Z", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"message":"missing tenant"}`, rec.Body.String())
	assert.Equal(t, 0, uc.listCalls)
}

func TestListEvents_UsesFirstDuplicateValue(t *testing.T) {
	uc := &fakeUseCase{}
	e := newTestServer(uc)

	req := httptest.NewRequest(http.MethodGet, "/v1/ledger/events?from=2026-01-01T00:00:00Z&from=2025-01-01T00:00:00Z&to=2026-01-31T23:59:59Z&processing_code=101&processing_code=202", nil)
	req.Header.Set("x-tenant", "TN-A")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), uc.listFilter.From)
	assert.Equal(t, "101", uc.listFilter.ProcessingCode)
}
