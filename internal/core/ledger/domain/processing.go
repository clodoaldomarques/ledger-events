package domain

import (
	"github.com/clodoaldomarques/core-sdk/pkg/expression"
	"github.com/shopspring/decimal"
)

type Processing struct {
	Code        string
	Description string
}

func process(c Config, e *Event, amounts, fees map[string]decimal.Decimal, producer string) error {
	e.Description = c.RetrieveDescription()

	for _, en := range c.RetrieveEntryByProducer(producer) {
		calculated, err := expression.Calculate(en.RetrieveExpression(), amounts, fees)
		if err != nil {
			return err
		}

		entry := Entry{
			EntryTypeID: en.RetrieveScriptID(),
			Amount:      calculated,
			Description: en.RetrieveDescription(),
		}

		entry.CreditAccount = en.RetrieveCreditAccount()
		entry.DebitAccount = en.RetrieveDebitAccount()

		e.Entries = append(e.Entries, entry)
	}

	return nil
}
