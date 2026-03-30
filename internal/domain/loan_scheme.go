package domain

import "errors"

// LoanScheme defines an allowed combination of principal and duration.
type LoanScheme struct {
	Principal     float64
	DurationWeeks int
}

// AvailableSchemes holds all valid loan schemes.
var AvailableSchemes = []LoanScheme{
	{Principal: 5_000_000, DurationWeeks: 50},
}

// ErrInvalidLoanScheme is returned when the requested principal/duration pair
// does not match any available scheme.
var ErrInvalidLoanScheme = errors.New("requested principal and duration do not match any available loan scheme")

// ValidateLoanScheme returns nil if the given principal and durationWeeks
// match one of the available schemes, or ErrInvalidLoanScheme otherwise.
func ValidateLoanScheme(principal float64, durationWeeks int) error {
	for _, s := range AvailableSchemes {
		if s.Principal == principal && s.DurationWeeks == durationWeeks {
			return nil
		}
	}
	return ErrInvalidLoanScheme
}
