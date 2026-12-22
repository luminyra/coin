package coin

import (
	"cmp"
	"math/bits"
	"strconv"
	"strings"
)

// Amount is a sum of money: an int64 of minor units, such as cents, and
// their [Currency]. It ranges over all of int64.
//
// Amounts are values: methods return a new one, or an error and the zero
// Amount. They compare with ==, which holds for equal minor units of the
// same currency.
//
// The zero Amount is nothing, in no currency. Add, Sub and Cmp take it as
// zero of the other amount's currency, so a sum can start from it. Zero of a
// currency, such as 0.00 USD, is a different value and does belong to its
// currency.
type Amount struct {
	minor    int64
	currency Currency
}

// New returns an amount of minor units of the ISO 4217 currency with the
// code: New(1999, "USD") is 19.99 USD. It takes amounts as databases,
// ledgers and payment providers keep them; [Amount.Minor] and
// [Currency.Code] give them back.
func New(minor int64, code string) (Amount, error) { return Set(nil).New(minor, code) }

// Parse parses an amount in the form of [Amount.String]: a decimal number,
// one space and an ISO 4217 code, such as "19.99 USD". The number is parsed
// as [Currency.Parse] does.
func Parse(text string) (Amount, error) { return Set(nil).Parse(text) }

// Minor returns the amount in minor units, such as cents.
func (a Amount) Minor() int64 { return a.minor }

// Currency returns the amount's currency.
func (a Amount) Currency() Currency { return a.currency }

// Sign returns -1, 0 or 1 for an amount below, equal to or above zero.
func (a Amount) Sign() int { return cmp.Compare(a.minor, 0) }

// common returns the currency of an operation on a and b.
func (a Amount) common(b Amount) (Currency, error) {
	switch {
	case a.currency == b.currency, b == Amount{}:
		return a.currency, nil
	case a == Amount{}:
		return b.currency, nil
	case a.currency.code == b.currency.code:
		return Currency{}, fail(ErrMismatch, "%s with %d and %d decimal places", a.currency, a.currency.digits, b.currency.digits)
	}
	return Currency{}, fail(ErrMismatch, "%q and %q", a.currency, b.currency)
}

// Add returns a + b. It returns [ErrMismatch] for amounts of different
// currencies and [ErrOverflow] for a sum beyond int64.
func (a Amount) Add(b Amount) (Amount, error) {
	c, err := a.common(b)
	if err != nil {
		return Amount{}, err
	}
	sum := a.minor + b.minor
	if (sum > a.minor) != (b.minor > 0) && b.minor != 0 {
		return Amount{}, fail(ErrOverflow, "%s + %s", a, b)
	}
	return c.Amount(sum), nil
}

// Sub returns a - b, with the errors of [Amount.Add].
func (a Amount) Sub(b Amount) (Amount, error) {
	c, err := a.common(b)
	if err != nil {
		return Amount{}, err
	}
	diff := a.minor - b.minor
	if (diff < a.minor) != (b.minor > 0) && b.minor != 0 {
		return Amount{}, fail(ErrOverflow, "%s - %s", a, b)
	}
	return c.Amount(diff), nil
}

// Neg returns -a. The one amount without a negation, math.MinInt64 minor
// units, returns [ErrOverflow].
func (a Amount) Neg() (Amount, error) {
	if a.minor == -a.minor && a.minor != 0 {
		return Amount{}, fail(ErrOverflow, "-(%s)", a)
	}
	return a.currency.Amount(-a.minor), nil
}

// Mul returns a × n, such as the price of n items, or [ErrOverflow].
func (a Amount) Mul(n int64) (Amount, error) {
	neg := (a.minor < 0) != (n < 0)
	hi, lo := bits.Mul64(abs(a.minor), abs(n))
	if hi != 0 {
		return Amount{}, fail(ErrOverflow, "%s × %d", a, n)
	}
	v, err := TowardZero.finish(neg, lo, false, 0)
	if err != nil {
		return Amount{}, fail(ErrOverflow, "%s × %d", a, n)
	}
	return a.currency.Amount(v), nil
}

// Scale returns a × rate, rounded to a minor unit: a discount, a fee or a
// commission. The product is exact before it is rounded, once.
func (a Amount) Scale(rate Rate, r Rounding) (Amount, error) {
	v, err := mulDiv(a.minor, rate.num, rate.denominator(), 0, r)
	if err != nil {
		return Amount{}, wrap(err, "%s × %s", a, rate)
	}
	return a.currency.Amount(v), nil
}

// Cmp returns -1, 0 or 1 if a is less than, equal to or greater than b, or
// [ErrMismatch] if their currencies differ.
func (a Amount) Cmp(b Amount) (int, error) {
	if _, err := a.common(b); err != nil {
		return 0, err
	}
	return cmp.Compare(a.minor, b.minor), nil
}

// Convert returns the amount in another currency. The rate is the price of
// one whole unit of a's currency in whole units of the other, as rates are
// quoted: 7.2 converts 1.00 USD to 7.20 CNY, and 150 converts it to 150 JPY.
// Convert accounts for the currencies' different decimal places and rounds
// once, to a minor unit of the new currency.
//
// The rate must be positive; the zero Rate returns [ErrInvalid] rather than
// an amount of nothing.
func (a Amount) Convert(to Currency, rate Rate, r Rounding) (Amount, error) {
	switch {
	case a.currency == Currency{}:
		return Amount{}, fail(ErrCurrency, "convert an amount without a currency")
	case to == Currency{}:
		return Amount{}, fail(ErrCurrency, "convert %s to no currency", a)
	case rate.num <= 0:
		return Amount{}, fail(ErrInvalid, "exchange rate %s is not positive", rate)
	}
	v, err := mulDiv(a.minor, rate.num, rate.denominator(), to.Digits()-a.currency.Digits(), r)
	if err != nil {
		return Amount{}, wrap(err, "%s to %s at %s", a, to, rate)
	}
	return to.Amount(v), nil
}

// wrap adds the operation to an error of mulDiv. Only a bare ErrOverflow
// needs it; an invalid rounding explains itself.
func wrap(err error, format string, args ...any) error {
	if err == ErrOverflow {
		return fail(err, format, args...)
	}
	return err
}

// Decimal returns the amount as a plain decimal number with all of the
// currency's decimal places and no currency, such as "19.99", "-0.05" or,
// in JPY, "500".
func (a Amount) Decimal() string {
	digits := strconv.FormatUint(abs(a.minor), 10)
	n := a.currency.Digits()
	if pad := n + 1 - len(digits); pad > 0 {
		digits = strings.Repeat("0", pad) + digits
	}
	if n > 0 {
		point := len(digits) - n
		digits = digits[:point] + "." + digits[point:]
	}
	if a.minor < 0 {
		return "-" + digits
	}
	return digits
}

// String returns the number of [Amount.Decimal], a space and the currency's
// code, such as "19.99 USD". It is for logs, files and storage; it does not
// follow a language's conventions. The zero Amount is "0".
func (a Amount) String() string {
	if a.currency.code == "" {
		return a.Decimal()
	}
	return a.Decimal() + " " + a.currency.code
}
