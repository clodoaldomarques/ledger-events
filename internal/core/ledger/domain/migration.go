package domain

import "github.com/shopspring/decimal"

func ProcessMigration(c Config, e *Event, amounts, fees map[string]decimal.Decimal) error {
	return process(c, e, amounts, fees, Migration)
}
