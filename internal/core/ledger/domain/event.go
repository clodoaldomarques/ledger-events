package domain

import (
	"fmt"
	"time"
)

type Event struct {
	EventID        string
	CorrelationID  string
	OrgID          string
	ProcessingCode string
	ProgramID      int64
	AccountID      string
	Description    string
	Producer       string
	CreatedAt      time.Time
	Entries        []Entry
}

func (e Event) Validate() error {
	if _, err := ParseAccountID(e.AccountID); err != nil {
		return err
	}
	if len(e.Entries) == 0 {
		return ErrEntryNotFound{fmt.Sprintf("entry not found to producer %s", e.Producer)}
	}
	return nil
}
