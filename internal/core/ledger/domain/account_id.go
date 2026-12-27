package domain

import "github.com/google/uuid"

const invalidAccountIDMessage = "account_id must be a valid UUID"

// ParseAccountID validates a canonical 8-4-4-4-12 UUID (case-insensitive),
// rejects the nil UUID and returns the canonical lowercase form.
func ParseAccountID(raw string) (string, error) {
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return "", ErrValidation{Msg: invalidAccountIDMessage}
	}

	parsed, err := uuid.Parse(raw)
	if err != nil || parsed == uuid.Nil {
		return "", ErrValidation{Msg: invalidAccountIDMessage}
	}

	return parsed.String(), nil
}
