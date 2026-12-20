package ledger

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/clodoaldomarques/ledger-events/internal/core/ledger/domain"
)

func parseListFilter(q url.Values, orgID string) (domain.EventFilter, error) {
	if _, hasOrgID := q["org_id"]; hasOrgID {
		return domain.EventFilter{}, domain.ErrValidation{Msg: "org_id is not an accepted query parameter"}
	}

	filter := domain.EventFilter{
		OrgID:  orgID,
		Limit:  domain.DefaultLimit,
		Offset: 0,
	}

	fromRaw, _ := firstQueryValue(q, "from")
	if fromRaw == "" {
		return domain.EventFilter{}, domain.ErrValidation{Msg: "from is required"}
	}
	from, err := time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		return domain.EventFilter{}, domain.ErrValidation{Msg: "from must be a valid RFC3339 date"}
	}
	filter.From = from.UTC()

	toRaw, _ := firstQueryValue(q, "to")
	if toRaw == "" {
		return domain.EventFilter{}, domain.ErrValidation{Msg: "to is required"}
	}
	to, err := time.Parse(time.RFC3339, toRaw)
	if err != nil {
		return domain.EventFilter{}, domain.ErrValidation{Msg: "to must be a valid RFC3339 date"}
	}
	filter.To = to.UTC()

	if value, ok := firstQueryValue(q, "correlation_id"); ok {
		filter.CorrelationID = value
	}
	if value, ok := firstQueryValue(q, "processing_code"); ok {
		filter.ProcessingCode = value
	}
	if value, ok := firstQueryValue(q, "program_id"); ok {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return domain.EventFilter{}, domain.ErrValidation{Msg: "program_id must be a positive integer"}
		}
		filter.ProgramID = &parsed
	}
	if value, ok := firstQueryValue(q, "account_id"); ok {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return domain.EventFilter{}, domain.ErrValidation{Msg: "account_id must be a positive integer"}
		}
		filter.AccountID = &parsed
	}
	if value, ok := firstQueryValue(q, "limit"); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return domain.EventFilter{}, domain.ErrValidation{Msg: fmt.Sprintf("limit must be between 1 and %d", domain.MaxLimit)}
		}
		filter.Limit = parsed
	}
	if value, ok := firstQueryValue(q, "offset"); ok {
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return domain.EventFilter{}, domain.ErrValidation{Msg: "offset must be greater than or equal to zero"}
		}
		filter.Offset = parsed
	}

	if err := filter.Validate(); err != nil {
		return domain.EventFilter{}, err
	}

	return filter, nil
}

func firstQueryValue(q url.Values, key string) (string, bool) {
	values, ok := q[key]
	if !ok || len(values) == 0 {
		return "", false
	}
	return values[0], true
}
