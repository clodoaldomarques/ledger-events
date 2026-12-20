package sns

import (
	"testing"

	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
)

func TestToEntryMessage(t *testing.T) {
	entries := []domain.Entry{
		{
			EntryTypeID:   101,
			Amount:        decimal.RequireFromString("10.50"),
			DebitAccount:  "101",
			CreditAccount: "201",
			Description:   "Débito",
		},
		{
			EntryTypeID: 102,
			Amount:      decimal.RequireFromString("-10.50"),
			Description: "Crédito",
		},
	}

	got := ToEntryMessage(entries)

	assert.Len(t, got, 2)
	assert.Equal(t, int64(101), got[0].EntryTypeID)
	assert.Equal(t, "10.5", got[0].Amount.String())
	assert.Equal(t, "101", got[0].DebitAccount)
	assert.Equal(t, "201", got[0].CreditAccount)
	assert.Equal(t, int64(102), got[1].EntryTypeID)
	assert.Equal(t, "-10.5", got[1].Amount.String())
	assert.Equal(t, "Crédito", got[1].Description)
}
