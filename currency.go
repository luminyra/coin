package coin

import (
	"database/sql/driver"
	"fmt"
	"iter"
	"slices"
	"strings"
)

// MaxDigits is the most decimal places a currency can have. A whole unit of
// such a currency is 10^18 minor units, and an int64 holds nine of them.
const MaxDigits = 18

// Currency is a unit of money: a code and the number of decimal places of
// its minor unit. ISO 4217 currencies come from [Lookup], and units of your
// own, such as credits, from [NewCurrency].
//
// Currencies are values and compare with ==. The zero Currency is no
// currency.
type Currency struct {
	code    string
	numeric uint16
	digits  uint8
}

// Lookup returns the ISO 4217 currency with the code, such as "USD". Codes
// are upper case. It returns [ErrCurrency] for a code that is not on the
// list, and for one such as "XAU" that has no minor unit there; use
// [NewCurrency] to choose the decimal places of those.
func Lookup(code string) (Currency, error) { return Set(nil).Lookup(code) }

// MustLookup is like [Lookup] but panics if the currency is unknown. It is
// for package variables with constant codes.
func MustLookup(code string) Currency {
	c, err := Lookup(code)
	if err != nil {
		panic(err)
	}
	return c
}

// NewCurrency returns a currency that is not on the ISO 4217 list, such as
// NewCurrency("CREDITS", 2), or one that the list gives no minor unit. The
// code is 1 to 16 upper-case letters, digits and underscores, starting with
// a letter, and digits is between 0 and [MaxDigits].
//
// An ISO 4217 code with a minor unit keeps its meaning: NewCurrency returns
// that currency if digits agrees with the list, and [ErrCurrency] if not.
func NewCurrency(code string, digits int) (Currency, error) {
	if !validCode(code) {
		return Currency{}, fail(ErrCurrency, "code %q", clip(code))
	}
	if digits < 0 || digits > MaxDigits {
		return Currency{}, fail(ErrCurrency, "%s with %d decimal places", code, digits)
	}
	c := Currency{code: code, digits: uint8(digits)}
	if e, ok := findISO(code); ok {
		if e.digits != none && int(e.digits) != digits {
			return Currency{}, fail(ErrCurrency, "%s has %d decimal places in ISO 4217, not %d", code, e.digits, digits)
		}
		c.numeric = e.numeric
	}
	return c, nil
}

// MustCurrency is like [NewCurrency] but panics if the currency is invalid.
// It is for package variables with constant arguments.
func MustCurrency(code string, digits int) Currency {
	c, err := NewCurrency(code, digits)
	if err != nil {
		panic(err)
	}
	return c
}

// All returns the ISO 4217 currencies that have a minor unit, which are
// those [Lookup] finds, sorted by code. Fund codes such as "CHE" are among
// them.
func All() iter.Seq[Currency] {
	return func(yield func(Currency) bool) {
		for _, e := range iso {
			if e.digits != none && !yield(e.currency()) {
				return
			}
		}
	}
}

// Code returns the currency's code, such as "USD".
func (c Currency) Code() string { return c.code }

// Digits returns the number of decimal places of the minor unit: 2 for
// USD, 0 for JPY and 3 for KWD.
func (c Currency) Digits() int { return int(c.digits) }

// Numeric returns the three-digit ISO 4217 numeric code, such as "840" for
// USD and "008" for ALL. It is empty for a currency that is not on the list.
func (c Currency) Numeric() string {
	if c.numeric == 0 {
		return ""
	}
	return fmt.Sprintf("%03d", c.numeric)
}

// String returns the currency's code.
func (c Currency) String() string { return c.code }

// Amount returns an amount of minor units of the currency, such as cents.
func (c Currency) Amount(minor int64) Amount { return Amount{minor: minor, currency: c} }

// MarshalText returns the currency's code, which is empty for the zero
// Currency.
func (c Currency) MarshalText() ([]byte, error) { return []byte(c.code), nil }

// UnmarshalText looks the code up as [Lookup] does. Empty text is the zero
// Currency. If c already is a currency of your own with that code, it stays
// as it is.
func (c *Currency) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*c = Currency{}
		return nil
	}
	found, err := Set{*c}.Lookup(string(text))
	if err != nil {
		return err
	}
	*c = found
	return nil
}

// Value implements [driver.Valuer] with the currency's code, and NULL for
// the zero Currency.
func (c Currency) Value() (driver.Value, error) {
	if c == (Currency{}) {
		return nil, nil
	}
	return c.code, nil
}

// Scan implements [database/sql.Scanner] for a text column. It reads what
// [Currency.UnmarshalText] does, and NULL as the zero Currency.
func (c *Currency) Scan(src any) error { return scanText(src, c.UnmarshalText) }

// Set is a list of currencies of your own that its methods know besides
// those of ISO 4217. The nil Set knows ISO 4217 alone, as [Lookup], [New]
// and [Parse] do. A Set is safe for concurrent use as long as it is not
// modified.
type Set []Currency

// Lookup returns the currency with the code, from the set or ISO 4217. It
// returns [ErrCurrency] if there is none, or if the set holds two different
// ones.
func (s Set) Lookup(code string) (Currency, error) {
	if code == "" {
		return Currency{}, fail(ErrCurrency, "no code")
	}
	var found Currency
	for _, c := range s {
		if c.code != code || c == found {
			continue
		}
		if found.code != "" {
			return Currency{}, fail(ErrCurrency, "%s is in the set with %d and %d decimal places", code, found.digits, c.digits)
		}
		found = c
	}
	if found.code != "" {
		return found, nil
	}
	e, ok := findISO(code)
	switch {
	case !ok:
		return Currency{}, fail(ErrCurrency, "unknown code %q", clip(code))
	case e.digits == none:
		return Currency{}, fail(ErrCurrency, "%s has no minor unit in ISO 4217", code)
	}
	return e.currency(), nil
}

// New is [New] with the currencies of the set.
func (s Set) New(minor int64, code string) (Amount, error) {
	c, err := s.Lookup(code)
	if err != nil {
		return Amount{}, err
	}
	return c.Amount(minor), nil
}

// Parse is [Parse] with the currencies of the set.
func (s Set) Parse(text string) (Amount, error) {
	number, code, ok := strings.Cut(text, " ")
	if !ok {
		return Amount{}, fail(ErrSyntax, "amount %q is not a number, a space and a currency code", clip(text))
	}
	c, err := s.Lookup(code)
	if err != nil {
		return Amount{}, err
	}
	return c.Parse(number)
}

func (e isoCurrency) currency() Currency {
	return Currency{code: e.code, numeric: e.numeric, digits: uint8(e.digits)}
}

func findISO(code string) (isoCurrency, bool) {
	i, ok := slices.BinarySearchFunc(iso[:], code, func(e isoCurrency, code string) int {
		return strings.Compare(e.code, code)
	})
	if !ok {
		return isoCurrency{}, false
	}
	return iso[i], true
}

func validCode(code string) bool {
	if code == "" || len(code) > 16 || code[0] < 'A' || code[0] > 'Z' {
		return false
	}
	for i := range len(code) {
		b := code[i]
		if (b < 'A' || b > 'Z') && (b < '0' || b > '9') && b != '_' {
			return false
		}
	}
	return true
}
