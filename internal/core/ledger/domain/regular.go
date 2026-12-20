package domain

import "github.com/shopspring/decimal"

func ProcessRegular(c Config, e *Event, amounts, fees map[string]decimal.Decimal) error {
	return process(c, e, amounts, fees, Regular)
}
