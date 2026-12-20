package domain

import "github.com/shopspring/decimal"

func ProcessBalances(c Config, e *Event, amounts, fees map[string]decimal.Decimal) error {
	return process(c, e, amounts, fees, Balances)
}
