package coin

import (
	"errors"
	"fmt"
)

// Errors returned by this package. Returned errors wrap them with what went
// wrong; compare them with [errors.Is].
var (
	// ErrOverflow reports a result that does not fit: an amount beyond the
	// range of an int64 of minor units, or a rate whose numerator or
	// denominator is beyond an int64 in lowest terms.
	ErrOverflow = errors.New("coin: out of range")

	// ErrMismatch reports an operation on amounts of different currencies.
	ErrMismatch = errors.New("coin: currency mismatch")

	// ErrCurrency reports a currency that is unknown, malformed or missing.
	ErrCurrency = errors.New("coin: invalid currency")

	// ErrSyntax reports text that is not an amount or a rate.
	ErrSyntax = errors.New("coin: invalid syntax")

	// ErrPrecision reports a number with more decimal places than its
	// currency or a [Rate] holds, where no rounding was asked for.
	ErrPrecision = errors.New("coin: too many decimal places")

	// ErrInvalid reports an argument outside what a function accepts, such
	// as the zero [Rounding], a negative weight or a negative tax rate.
	ErrInvalid = errors.New("coin: invalid argument")
)

// fail returns kind with details.
func fail(kind error, format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{kind}, args...)...)
}

// clip shortens untrusted input for an error message.
func clip(s string) string {
	const limit = 48
	if len(s) > limit {
		return s[:limit] + "..."
	}
	return s
}
