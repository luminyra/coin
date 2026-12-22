package coin

import (
	"math"
	"math/bits"
	"strings"
)

// Parse parses a decimal number of whole units of the currency, such as
// "19.99" or "-5" for USD. The number is an optional minus sign, digits, and
// optionally a point and more digits: no plus sign, exponent, spaces or
// separators, which returns [ErrSyntax].
//
// The number must be exact: "19.999" in USD and "1.5" in JPY return
// [ErrPrecision]. Zeros beyond the decimal places change nothing and are
// accepted, as in "19.990".
func (c Currency) Parse(number string) (Amount, error) {
	return c.parse(number, 0)
}

// ParseRound is like [Currency.Parse] but rounds a number with more decimal
// places than the currency.
func (c Currency) ParseRound(number string, r Rounding) (Amount, error) {
	if err := r.check(); err != nil {
		return Amount{}, err
	}
	return c.parse(number, r)
}

// parse parses number, rounding with r unless it is zero.
func (c Currency) parse(number string, r Rounding) (Amount, error) {
	if c == (Currency{}) {
		return Amount{}, fail(ErrCurrency, "parse %q without a currency", clip(number))
	}
	neg, whole, frac, ok := splitDecimal(number)
	if !ok {
		return Amount{}, fail(ErrSyntax, "number %q", clip(number))
	}
	kept, dropped := frac, ""
	if n := c.Digits(); len(frac) > n {
		kept, dropped = frac[:n], frac[n:]
	}
	inexact := strings.Trim(dropped, "0") != ""
	if inexact && r == 0 {
		return Amount{}, fail(ErrPrecision, "%q has more than the %d of %s", clip(number), c.digits, c)
	}
	var u uint64
	ok = appendDigits(&u, whole) && appendDigits(&u, kept)
	for range c.Digits() - len(kept) {
		ok = ok && appendDigits(&u, "0")
	}
	if ok {
		half := 0
		if inexact {
			half = compareHalf(dropped)
		}
		if v, err := r.finish(neg, u, inexact, half); err == nil {
			return c.Amount(v), nil
		}
	}
	return Amount{}, fail(ErrOverflow, "%q in %s", clip(number), c)
}

// splitDecimal splits a decimal number into its sign and digits.
func splitDecimal(s string) (neg bool, whole, frac string, ok bool) {
	s, neg = strings.CutPrefix(s, "-")
	whole, frac, point := strings.Cut(s, ".")
	return neg, whole, frac, isDigits(whole) && (!point || isDigits(frac))
}

func isDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// appendDigits appends decimal digits to u, and reports whether it fits.
func appendDigits(u *uint64, digits string) bool {
	for i := range len(digits) {
		hi, lo := bits.Mul64(*u, 10)
		d := uint64(digits[i] - '0')
		if hi != 0 || lo > math.MaxUint64-d {
			return false
		}
		*u = lo + d
	}
	return true
}

// compareHalf compares the fraction 0.digits with one half.
func compareHalf(digits string) int {
	switch {
	case digits[0] < '5':
		return -1
	case digits[0] > '5' || strings.Trim(digits[1:], "0") != "":
		return 1
	}
	return 0
}
