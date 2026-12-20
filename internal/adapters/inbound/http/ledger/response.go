package ledger

import (
	"time"

	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/shopspring/decimal"
)

type EventResponse struct {
	EventID        string          `json:"event_id"`
	OrgID          string          `json:"org_id"`
	ProcessingCode string          `json:"processing_code"`
	ProgramID      int64           `json:"program_id"`
	AccountID      int64           `json:"account_id"`
	Description    string          `json:"description"`
	Producer       string          `json:"producer"`
	CreatedAt      time.Time       `json:"created_at"`
	Entries        []EntryResponse `json:"entries"`
}

func buildEventResponse(e domain.Event) EventResponse {
	er := EventResponse{
		EventID:        e.EventID,
		OrgID:          e.OrgID,
		ProcessingCode: e.ProcessingCode,
		ProgramID:      e.ProgramID,
		AccountID:      e.AccountID,
		Description:    e.Description,
		Producer:       e.Producer,
		CreatedAt:      e.CreatedAt,
	}

	for _, en := range e.Entries {
		er.Entries = append(er.Entries, buildEntryResponse(en))
	}

	return er
}

type EventListItemResponse struct {
	EventID        string          `json:"event_id"`
	CorrelationID  string          `json:"correlation_id"`
	OrgID          string          `json:"org_id"`
	ProcessingCode string          `json:"processing_code"`
	ProgramID      int64           `json:"program_id"`
	AccountID      int64           `json:"account_id"`
	Description    string          `json:"description"`
	Producer       string          `json:"producer"`
	CreatedAt      time.Time       `json:"created_at"`
	Entries        []EntryResponse `json:"entries"`
}

func buildEventListItemResponse(e domain.Event) EventListItemResponse {
	entries := make([]EntryResponse, 0, len(e.Entries))
	for _, en := range e.Entries {
		entries = append(entries, buildEntryResponse(en))
	}

	return EventListItemResponse{
		EventID:        e.EventID,
		CorrelationID:  e.CorrelationID,
		OrgID:          e.OrgID,
		ProcessingCode: e.ProcessingCode,
		ProgramID:      e.ProgramID,
		AccountID:      e.AccountID,
		Description:    e.Description,
		Producer:       e.Producer,
		CreatedAt:      e.CreatedAt,
		Entries:        entries,
	}
}

type ListEventsResponse struct {
	Events     []EventListItemResponse `json:"events"`
	Pagination PaginationResponse      `json:"pagination"`
}

type PaginationResponse struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}

type EntryResponse struct {
	EntryTypeID   int64           `json:"entry_type_id"`
	Amount        decimal.Decimal `json:"amount"`
	DebitAccount  string          `json:"debit_account"`
	CreditAccount string          `json:"credit_account"`
	Description   string          `json:"description"`
}

func buildEntryResponse(e domain.Entry) EntryResponse {
	er := EntryResponse{
		EntryTypeID:   e.EntryTypeID,
		Amount:        e.Amount,
		DebitAccount:  e.DebitAccount,
		CreditAccount: e.CreditAccount,
		Description:   e.Description,
	}

	return er
}
