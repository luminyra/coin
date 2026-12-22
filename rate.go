package coin

import (
	"cmp"
	"database/sql/driver"
	"math"
	"math/big"
	"math/bits"
	"strconv"
	"strings"
)

// Rate is an exact ratio: a tax percentage, a discount or an exchange rate.
// It is a fraction of two int64 numbers in lowest terms, so 8.25%, 0.0825
// and 33/400 are the same Rate, and a third is exact.
//
// Rates are values and compare with ==. The zero Rate is 0.
type Rate struct {
	num int64
	// den is the denominator less one, so that the zero Rate is 0/1.
	den int64
}

// NewRate returns num ÷ den, such as NewRate(825, 10_000) for 825 basis
// points. It returns [ErrInvalid] if den is zero, and [ErrOverflow] if the
// fraction in lowest terms needs math.MinInt64.
func NewRate(num, den int64) (Rate, error) {
	if den == 0 {
		return Rate{}, fail(ErrInvalid, "rate %d/0", num)
	}
	return ratRate(new(big.Rat).SetFrac(big.NewInt(num), big.NewInt(den)))
}

// ParseRate parses a decimal number, such as "0.0825" or "7.2", a
// percentage, such as "8.25%", or a fraction of whole numbers, such as
// "1/3". Each may start with a minus sign.
//
// A Rate holds any number of up to 18 significant digits and 18 decimal
// places. One with more decimal places returns [ErrPrecision], and one
// otherwise too large [ErrOverflow]; neither is ever rounded.
func ParseRate(s string) (Rate, error) {
	if n, d, ok := strings.Cut(s, "/"); ok {
		return parseFraction(s, n, d)
	}
	number, percent := strings.CutSuffix(s, "%")
	neg, whole, frac, ok := splitDecimal(number)
	if !ok {
		return Rate{}, fail(ErrSyntax, "rate %q", clip(s))
	}
	places := len(frac)
	if percent {
		places += 2
	}
	digits := strings.TrimLeft(whole+frac, "0")
	if digits == "" {
		return Rate{}, nil
	}
	for places > 0 && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
		places--
	}
	if places > MaxDigits {
		return Rate{}, fail(ErrPrecision, "rate %q has %d, at most %d", clip(s), places, MaxDigits)
	}
	// The numerator before reduction is below 2^63 × 10^18, so 38 digits
	// hold every number that can fit.
	if len(digits) > 38 {
		return Rate{}, fail(ErrOverflow, "rate %q", clip(s))
	}
	n, _ := new(big.Int).SetString(digits, 10)
	if neg {
		n.Neg(n)
	}
	rate, err := ratRate(new(big.Rat).SetFrac(n, new(big.Int).SetUint64(pow10[places])))
	if err != nil {
		return Rate{}, fail(ErrOverflow, "rate %q", clip(s))
	}
	return rate, nil
}

// MustRate is like [ParseRate] but panics if the rate is invalid. It is for
// package variables with constant rates.
func MustRate(s string) Rate {
	r, err := ParseRate(s)
	if err != nil {
		panic(err)
	}
	return r
}

func parseFraction(s, n, d string) (Rate, error) {
	if !isDigits(strings.TrimPrefix(n, "-")) || !isDigits(d) {
		return Rate{}, fail(ErrSyntax, "rate %q", clip(s))
	}
	num, err := strconv.ParseInt(n, 10, 64)
	if err != nil {
		return Rate{}, fail(ErrOverflow, "rate %q", clip(s))
	}
	den, err := strconv.ParseInt(d, 10, 64)
	if err != nil {
		return Rate{}, fail(ErrOverflow, "rate %q", clip(s))
	}
	return NewRate(num, den)
}

// ratRate returns q as a Rate. Both terms stay within ±math.MaxInt64, so
// that every Rate but zero has an inverse.
func ratRate(q *big.Rat) (Rate, error) {
	num, den := q.Num(), q.Denom()
	if !num.IsInt64() || num.Int64() == math.MinInt64 || !den.IsInt64() {
		return Rate{}, fail(ErrOverflow, "rate needs more than 64 bits")
	}
	return Rate{num: num.Int64(), den: den.Int64() - 1}, nil
}

func (r Rate) rat() *big.Rat { return big.NewRat(r.num, r.den+1) }

func (r Rate) denominator() uint64 { return uint64(r.den) + 1 }

// Num returns the numerator of the rate in lowest terms, which has the
// rate's sign.
func (r Rate) Num() int64 { return r.num }

// Den returns the denominator of the rate in lowest terms, which is
// positive.
func (r Rate) Den() int64 { return r.den + 1 }

// Sign returns -1, 0 or 1 for a rate below, equal to or above zero.
func (r Rate) Sign() int { return cmp.Compare(r.num, 0) }

// Cmp returns -1, 0 or 1 if r is less than, equal to or greater than s.
func (r Rate) Cmp(s Rate) int {
	if c := cmp.Compare(r.Sign(), s.Sign()); c != 0 {
		return c
	}
	var x, y uint128
	x.hi, x.lo = bits.Mul64(abs(r.num), s.denominator())
	y.hi, y.lo = bits.Mul64(abs(s.num), r.denominator())
	if r.num < 0 {
		return y.cmp(x)
	}
	return x.cmp(y)
}

// Add returns r + s, such as a federal and a state tax rate together, or
// [ErrOverflow].
func (r Rate) Add(s Rate) (Rate, error) { return ratRate(new(big.Rat).Add(r.rat(), s.rat())) }

// Mul returns r × s, such as a cross rate from two exchange rates, or
// [ErrOverflow].
func (r Rate) Mul(s Rate) (Rate, error) { return ratRate(new(big.Rat).Mul(r.rat(), s.rat())) }

// Inverse returns 1 ÷ r, exactly: the exchange rate the other way. It
// returns [ErrInvalid] for zero.
func (r Rate) Inverse() (Rate, error) {
	if r.num == 0 {
		return Rate{}, fail(ErrInvalid, "inverse of rate 0")
	}
	return ratRate(new(big.Rat).Inv(r.rat()))
}

// String returns the rate as a decimal number if it has one of at most 18
// decimal places, such as "0.0825", and as a fraction if not, such as "1/3".
// [ParseRate] parses both back to the same Rate.
func (r Rate) String() string {
	den := r.denominator()
	for places, p := range pow10 {
		if p%den != 0 {
			continue
		}
		s := strconv.FormatUint(abs(r.num)/den, 10)
		if places > 0 {
			// The remainder is below den, so this is below p.
			frac := strconv.FormatUint(abs(r.num)%den*(p/den), 10)
			s += "." + strings.Repeat("0", places-len(frac)) + frac
		}
		if r.num < 0 {
			s = "-" + s
		}
		return s
	}
	return strconv.FormatInt(r.num, 10) + "/" + strconv.FormatUint(den, 10)
}

// MarshalText returns the form of [Rate.String]. JSON uses it too, so a rate
// is a JSON string.
func (r Rate) MarshalText() ([]byte, error) { return []byte(r.String()), nil }

// UnmarshalText parses the rate as [ParseRate] does.
func (r *Rate) UnmarshalText(text []byte) error {
	v, err := ParseRate(string(text))
	if err != nil {
		return err
	}
	*r = v
	return nil
}

// Value implements [driver.Valuer] with the form of [Rate.String]. A NUMERIC
// column takes every rate that is a decimal number, but not a fraction such
// as 1/3; a text column takes all of them.
func (r Rate) Value() (driver.Value, error) { return r.String(), nil }

// Scan implements [database/sql.Scanner] for text columns and for NUMERIC
// ones that the driver returns as text or whole numbers. It refuses a
// float64, which may not be the number that was stored, and NULL, which is
// not a rate of zero; use [database/sql.Null] for a column that may be NULL.
// Both return [ErrInvalid].
func (r *Rate) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		return fail(ErrInvalid, "scan NULL into a rate")
	case int64:
		rate, err := NewRate(v, 1)
		if err != nil {
			return err
		}
		*r = rate
		return nil
	}
	return scanText(src, r.UnmarshalText)
}
