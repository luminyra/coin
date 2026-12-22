// Package coin computes with money exactly, for services that store amounts
// as an int64 of minor units, such as cents.
//
// An [Amount] is an int64 of minor units and a [Currency]. [New] makes one
// from a stored number and code, [Parse] and [Currency.Parse] from text, and
// [Amount.Minor] and [Currency.Code] give the stored form back.
//
// # Arithmetic
//
// Add, Sub, Neg, Mul and Cmp are exact. A result that does not fit an int64
// is [ErrOverflow] and amounts of different currencies are [ErrMismatch];
// nothing wraps around or saturates, and only the Must functions panic.
//
// Rates, tax percentages and exchange rates are a [Rate], an exact fraction
// and never a float64. Whatever multiplies by one, such as [Amount.Scale],
// [Amount.Convert], [Amount.AddTax] and [Amount.ExtractTax], keeps the
// product exact and rounds once, with the [Rounding] the caller passes. There
// is no default: the zero Rounding is an error.
//
// # Dividing
//
// [Amount.Split], [Amount.Allocate], [Amount.Prorate] and
// [Amount.ProrateDays] return parts that always add up to the amount.
//
// # Currencies
//
// [Lookup] knows the active codes of ISO 4217 as published on
// [ISO4217Published], including the fund codes. Codes for which the standard
// gives no minor unit cannot count one, so Lookup refuses them: the metals
// XAU, XAG, XPD and XPT, the units XDR, XSU, XUA and XBA to XBD, XTS for
// testing and XXX for no currency. [NewCurrency] makes one of them with
// decimal places you choose, a withdrawn code, or a unit of your own, such as
// credits. There is no registry: a [Set] holds your currencies where codes
// have to be looked up.
//
// # Encoding
//
// In JSON an amount is {"amount":"19.99","currency":"USD"}, and in text and
// SQL "19.99 USD". The number is always a string of whole units, never of
// minor ones.
//
// All types are values without shared state and safe for concurrent use.
package coin
