package coin

import (
	"database/sql/driver"
	"encoding/json"
)

// MarshalText returns the form of [Amount.String], such as "19.99 USD", and
// empty text for the zero Amount. Minor units without a currency have no
// text form and return [ErrCurrency].
func (a Amount) MarshalText() ([]byte, error) {
	if a == (Amount{}) {
		return []byte{}, nil
	}
	if a.currency.code == "" {
		return nil, fail(ErrCurrency, "encode %d minor units without a currency", a.minor)
	}
	return []byte(a.String()), nil
}

// UnmarshalText parses the form of [Parse], and empty text as the zero
// Amount.
//
// An amount in a currency of your own is accepted if a already is in that
// currency, whose decimal places the text does not tell. Set a to
// credits.Amount(0) before decoding into it, or use [Set.Parse].
func (a *Amount) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*a = Amount{}
		return nil
	}
	v, err := Set{a.currency}.Parse(string(text))
	if err != nil {
		return err
	}
	*a = v
	return nil
}

// MarshalJSON returns an object with the number as a string, in whole
// units, and the currency's code: {"amount":"19.99","currency":"USD"}. The
// zero Amount is null. Minor units without a currency return [ErrCurrency].
func (a Amount) MarshalJSON() ([]byte, error) {
	if a == (Amount{}) {
		return []byte("null"), nil
	}
	if a.currency.code == "" {
		return nil, fail(ErrCurrency, "encode %d minor units without a currency", a.minor)
	}
	// Neither string holds a character that JSON escapes.
	return []byte(`{"amount":"` + a.Decimal() + `","currency":"` + a.currency.code + `"}`), nil
}

// UnmarshalJSON reads the form of [Amount.MarshalJSON]. Both members are
// required, and the amount must be a string: a JSON number returns
// [ErrSyntax], since it could be meant in minor units. null is the zero
// Amount. Currencies of your own are accepted as [Amount.UnmarshalText]
// does.
func (a *Amount) UnmarshalJSON(data []byte) error {
	var v *struct {
		Amount   *string `json:"amount"`
		Currency *string `json:"currency"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return fail(ErrSyntax, "amount in JSON: %w", err)
	}
	if v == nil {
		*a = Amount{}
		return nil
	}
	if v.Amount == nil || v.Currency == nil {
		return fail(ErrSyntax, `amount in JSON needs "amount" and "currency"`)
	}
	c, err := Set{a.currency}.Lookup(*v.Currency)
	if err != nil {
		return err
	}
	parsed, err := c.Parse(*v.Amount)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// Value implements [driver.Valuer] with the text of [Amount.MarshalText],
// and NULL for the zero Amount.
//
// To sort and sum in SQL, store [Amount.Minor] in a BIGINT column and the
// [Currency] in a text column instead, and put them together with [New].
func (a Amount) Value() (driver.Value, error) {
	if a == (Amount{}) {
		return nil, nil
	}
	text, err := a.MarshalText()
	if err != nil {
		return nil, err
	}
	return string(text), nil
}

// Scan implements [database/sql.Scanner] for a text column. It reads what
// [Amount.UnmarshalText] does, and NULL as the zero Amount. A numeric column
// returns [ErrInvalid], since a number does not tell its currency.
func (a *Amount) Scan(src any) error { return scanText(src, a.UnmarshalText) }

// scanText passes the text of a database column to unmarshal, and NULL as
// empty text.
func scanText(src any, unmarshal func([]byte) error) error {
	switch v := src.(type) {
	case nil:
		return unmarshal(nil)
	case string:
		return unmarshal([]byte(v))
	case []byte:
		return unmarshal(v)
	}
	return fail(ErrInvalid, "scan a column of type %T", src)
}
