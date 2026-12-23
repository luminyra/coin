<img align="right" src="https://images.luminyra.dev/luminyra/github/coin/logo-v5.webp" alt="A gold coin with a four-pointed star." width="96" height="96">

# coin

[![Go Reference](https://pkg.go.dev/badge/github.com/luminyra/coin.svg)](https://pkg.go.dev/github.com/luminyra/coin)
[![CI](https://github.com/luminyra/coin/actions/workflows/ci.yml/badge.svg)](https://github.com/luminyra/coin/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/luminyra/coin)](https://goreportcard.com/report/github.com/luminyra/coin)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/doc/devel/release)

coin computes with money exactly, for services that store amounts as an int64 of minor units, such as cents. Like the coins in a till, minor units are whole: they can be counted, exchanged and shared out, but not cut, and after every operation they still add up.

- **Nothing goes wrong silently.** Overflow, mixed currencies, excess decimal places and a missing rounding are errors you can test with `errors.Is`. No amount wraps around, and no float64 is involved.
- **The caller rounds.** Tax rates, discounts and exchange rates are exact fractions. Each operation keeps the exact product and rounds once, in the mode you pass; there is no default.
- **No minor unit is lost.** Splitting, allocating by weights, prorating and tax return parts that always add up to the whole, in a documented order, for negative amounts too.
- **ISO 4217, dated.** Codes, numeric codes and decimal places come from the list the standard's maintenance agency published on 2026-09-17. Credits, points and other units of your own need no global registry.

<p align="center"><img src="https://images.luminyra.dev/luminyra/github/coin/cover.webp" alt="A star coin stands between two stacks of coins." width="640"></p>

## Contents

- [When to use it](#when-to-use-it) · [Install](#install) · [Getting started](#getting-started)
- [Common tasks](#common-tasks) · [How it works](#how-it-works) · [API at a glance](#api-at-a-glance) · [Development](#development)

## When to use it

Use coin in the code between a database, a ledger or a payment provider that counts minor units and the rules of your business: totals, discounts, tax, shares, prorated plans, conversion at a rate you have.

It does not hold tax tables or fetch exchange rates, does not post to a ledger, and does not format amounts for a language: there are no symbols, separators or locales. An amount is a whole number of minor units up to about 9.2 × 10¹⁸ of them. Where single items cost less than one, such as API calls or tokens, a type with a finer unit, like the nano-dollar `Amount` of [toll](https://github.com/luminyra/toll), is the better choice until the sum is billed.

| Library | Amounts | Consider it when |
| --- | --- | --- |
| [Rhymond/go-money](https://github.com/Rhymond/go-money) | int64 minor units | you want symbols and simple formatting with a familiar API. Its arithmetic wraps around on overflow, it has no type for rates, and custom currencies go into a global registry. |
| [bojanz/currency](https://github.com/bojanz/currency) | arbitrary-precision decimals | you need formatting and parsing for many locales from CLDR data, or amounts finer than a minor unit. It depends on `cockroachdb/apd`, and custom currencies go into a global registry. |
| [shopspring/decimal](https://github.com/shopspring/decimal) | decimals without a currency | you need general decimal arithmetic of any size. Currencies, their decimal places and allocation are yours to add, and a division that does not end is rounded to a package-wide precision. |

coin does less than any of them outside its field, and is stricter in it.

## Install

```sh
go get github.com/luminyra/coin@main
```

No version has been released yet, so this installs the main branch, whose API may still change. Requires Go 1.27 or later. coin imports only the standard library.

## Getting started

```go
package main

import (
	"fmt"
	"log"

	"github.com/luminyra/coin"
)

func main() {
	price, err := coin.New(1999, "USD") // as stored: 1999 cents
	if err != nil {
		log.Fatal(err)
	}
	subtotal, err := price.Mul(3)
	if err != nil {
		log.Fatal(err)
	}
	bill, err := subtotal.AddTax(coin.MustRate("8.25%"), coin.HalfAwayFromZero)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(bill.Net, "+", bill.Tax, "=", bill.Gross)

	shares, err := bill.Gross.Split(2)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(shares[0], "and", shares[1])
	fmt.Println(shares[0].Minor(), shares[0].Currency().Code())
}
```

```text
59.97 USD + 4.95 USD = 64.92 USD
32.46 USD and 32.46 USD
3246 USD
```

`Amount`, `Currency` and `Rate` are small values: copy them, compare them with `==`, use them as map keys, and share them between goroutines.

<a href="https://images.luminyra.dev/luminyra/github/coin/demo.webp"><img src="https://images.luminyra.dev/luminyra/github/coin/demo.webp" alt="Three items at 19.99 USD cost 59.97 USD. With 8.25% tax the total is 64.92 USD, or 32.46 USD each for two people." width="960"></a>

## Common tasks

### Exchange amounts with a ledger or a payment provider

```go
a, err := coin.New(row.Amount, row.Currency) // int64 minor units and "USD"
row.Amount, row.Currency = a.Minor(), a.Currency().Code()
```

Codes have the form that [book](https://github.com/luminyra/book) accounts take, 1 to 16 upper-case letters, digits and underscores, so any `Currency` of coin is a valid one there.

Providers do not always follow ISO 4217. Stripe, for one, [takes ISK and UGX](https://docs.stripe.com/currencies#special-cases) as if they had two decimal places, where the standard has none. Translate such amounts where you call the provider.

### Add up a total

```go
var total coin.Amount // nothing, in no currency yet
for _, line := range lines {
	if total, err = total.Add(line.Price); err != nil {
		return err // coin.ErrMismatch or coin.ErrOverflow
	}
}
```

The zero `Amount` counts as zero of the other amount's currency. Zero dollars, `usd.Amount(0)`, is a different value: it belongs to USD, and adding euros to it fails.

### Parse what a user typed

```go
usd := coin.MustLookup("USD")
usd.Parse("19.9")                        // 19.90 USD
usd.Parse("19.995")                      // coin.ErrPrecision
usd.ParseRound("19.995", coin.HalfEven)  // 20.00 USD
usd.Parse("1,000")                       // coin.ErrSyntax
```

A number is an optional minus sign, digits, and optionally a point and more digits. Zeros beyond the currency's decimal places are accepted, since they change nothing. `coin.Parse("19.99 USD")` reads the form that `Amount.String` writes; `Amount.Decimal` writes the number alone.

### Apply a rate

```go
fee, err := amount.Scale(coin.MustRate("2.9%"), coin.HalfEven)
```

`ParseRate` reads `"8.25%"`, `"0.0825"` and `"33/400"` as the same rate; `NewRate(825, 10_000)` makes it from basis points. A rate is a fraction of two int64 numbers. It holds any number of up to 18 significant digits and 18 decimal places, and a third besides; a number that does not fit is an error, never an approximation. `Add`, `Mul` and `Inverse` are exact too.

| Rounding | 2.5 | 3.5 | 2.1 | -2.5 | -2.1 |
| --- | --- | --- | --- | --- | --- |
| `HalfEven` | 2 | 4 | 2 | -2 | -2 |
| `HalfAwayFromZero` | 3 | 4 | 2 | -3 | -2 |
| `HalfTowardZero` | 2 | 3 | 2 | -2 | -2 |
| `TowardZero` | 2 | 3 | 2 | -2 | -2 |
| `AwayFromZero` | 3 | 4 | 3 | -3 | -3 |
| `Floor` | 2 | 3 | 2 | -3 | -3 |
| `Ceiling` | 3 | 4 | 3 | -2 | -2 |

The zero `Rounding` is invalid, so a mode left out of a configuration is `ErrInvalid` and not a guess. "Half up" usually means `HalfAwayFromZero`, but some define it differently for negative amounts; check the rule you have to follow.

### Tax

```go
t, err := net.AddTax(vat, coin.HalfAwayFromZero)       // the price does not include tax
t, err := gross.ExtractTax(vat, coin.HalfAwayFromZero) // the price includes it
// t.Net + t.Tax == t.Gross, always
```

With the same rate and rounding, `ExtractTax` gives back exactly the net amount and tax that `AddTax` made a gross amount from.

Taxing each line of an invoice and adding up can differ by some minor units from taxing the total. Which one is right is a matter of tax law, so coin leaves it to you. To show per-line tax that adds up to the tax on the total, allocate the total tax by the lines' net amounts.

### Split and allocate

```go
amount.Split(3)             // 100.00 → 33.34, 33.33, 33.33
amount.Allocate(70, 0, 30)  // 0.05 → 0.04, 0.00, 0.01
```

The parts add up to the amount. `Split` puts the larger parts first. `Allocate` rounds every share toward zero and gives the minor units left over, one each, to the parts that lost the largest fractions, the earlier first among equals. So each part is less than one minor unit from its exact share, a weight of zero gets nothing, and the result depends on nothing but the arguments. A negative amount is divided as its positive counterpart, so a refund mirrors its charge. Weights may be any int64 that is not negative, amounts of minor units among them, and their sum may exceed an int64. Up to `MaxParts`, about a million, parts are made.

### Prorate a plan

```go
used, unused, err := plan.Prorate(start, end, canceled, coin.HalfEven)     // by time, to the nanosecond
used, unused, err := plan.ProrateDays(start, end, canceled, coin.HalfEven) // by calendar days
```

For a plan of 30.00 from April 1 to May 1, canceled on April 11 at 18:00, the first gives 10.75 and 19.25, the second 10.00 and 20.00. The rounding applies to the part used; the other is the rest.

`ProrateDays` counts days in the location of `start`, so pass it in the customer's: a day is a day, also when the clocks change. The day of the change belongs to the part after it. A moment outside the period is an error, not a share of nothing or everything; clamp it first if that is what you want.

### Convert between currencies

```go
yen, err := usd.Amount(1999).Convert(jpy, coin.MustRate("156.42"), coin.HalfEven) // 3127 JPY
```

The rate is quoted as usual, in whole units of the new currency for one whole unit of the old, and `Convert` accounts for their decimal places. `rate.Inverse()` is the exact rate the other way. A rate that is zero or negative is an error, so an unset one does not turn money into nothing.

### Credits and other units of your own

```go
var credits = coin.MustCurrency("CREDITS", 2)
var currencies = coin.Set{credits}

a, err := currencies.New(1250, "CREDITS") // 12.50 CREDITS
```

There is no registry to change at run time. Pass the `Currency` where you know it, and use a `Set` where codes have to be looked up; it knows ISO 4217 as well. `NewCurrency` refuses an ISO 4217 code with other decimal places than the standard's, so that USD means the same everywhere.

`Lookup` finds the active codes that have a minor unit, fund codes such as CHE and CLF among them. It refuses the 13 for which the standard gives none, since there is nothing to count: XAU, XAG, XPD, XPT, XDR, XSU, XUA, XBA, XBB, XBC, XBD, XTS and XXX. If you do hold gold or special drawing rights, choose the decimal places, as in `NewCurrency("XAU", 4)`, and keep the currency in your `Set`. Do the same for codes that were withdrawn but remain in old records, such as `NewCurrency("BGN", 2)`.

### JSON

```json
{"amount":"19.99","currency":"USD"}
```

The amount is always a string of whole units. A JSON number is refused with `ErrSyntax`: `1999` might be meant in cents, and many decoders round large numbers. Both members are required. Codes that are not in ISO 4217 are refused, unless the `Amount` decoded into already has that currency, such as a field set to `credits.Amount(0)`: only the program knows how many decimal places it has. Elsewhere, decode the two strings and use a `Set`.

The zero `Amount` is `null`, and `omitzero` omits it while keeping `0.00 USD`. A `Rate` is a string, such as `"0.0825"`, and a `Currency` its code.

### SQL

Two columns, as ledgers do, can be summed and sorted:

```sql
amount   BIGINT NOT NULL, -- a.Minor()
currency TEXT   NOT NULL  -- a.Currency()
```

An `Amount` also implements `driver.Valuer` and `sql.Scanner` for one text column holding `19.99 USD`, with NULL for the zero `Amount`. A `Rate` is stored as its text, which a `NUMERIC` column takes unless the rate is a fraction such as `1/3`. Scanning a `Rate` from a float64 or NULL is an error; use `sql.Null[coin.Rate]` where NULL is expected.

## How it works

An `Amount` is an int64 and a `Currency`; a `Currency` is its code, numeric code and number of decimal places. The ISO 4217 table is a sorted array that nothing modifies.

A `Rate` keeps its numerator and denominator in lowest terms, which is why equal rates are `==`. Everything that multiplies by a rate goes through one function that computes amount × numerator × 10ⁿ ÷ denominator with a 128-bit product, falls back to `math/big` when a factor exceeds 64 bits, and looks at the exact remainder to round. `Allocate` computes its shares the same way, with `math/big` once the sum of the weights exceeds 64 bits.

A result is checked against the whole int64 range, which includes `math.MinInt64`; its negation, the only one that does not exist, is `ErrOverflow`. Functions return an error or a result, never both, and decoding that fails leaves the receiver as it was. Only the `Must` functions panic; they are for package variables with constant arguments. Input quoted in errors is cut to 48 bytes.

## API at a glance

| Task | API |
| --- | --- |
| Currencies | `Lookup`, `MustLookup`, `All`, `NewCurrency`, `MustCurrency`, `Set`, `Currency.Code`, `Currency.Numeric`, `Currency.Digits`, `MaxDigits`, `ISO4217Published` |
| Make amounts | `New`, `Currency.Amount`, `Parse`, `Currency.Parse`, `Currency.ParseRound`, `Set.New`, `Set.Parse` |
| Read amounts | `Amount.Minor`, `Amount.Currency`, `Amount.Decimal`, `Amount.String`, `Amount.Sign`, `Amount.Cmp` |
| Exact arithmetic | `Amount.Add`, `Amount.Sub`, `Amount.Neg`, `Amount.Mul` |
| Rates | `Rate`, `ParseRate`, `MustRate`, `NewRate`, `Rate.Num`, `Rate.Den`, `Rate.Add`, `Rate.Mul`, `Rate.Inverse`, `Rate.Cmp`, `Rate.Sign` |
| Apply a rate | `Amount.Scale`, `Amount.Convert`, `Amount.AddTax`, `Amount.ExtractTax`, `Taxed` |
| Divide | `Amount.Split`, `Amount.Allocate`, `MaxParts`, `Amount.Prorate`, `Amount.ProrateDays` |
| Round | `HalfEven`, `HalfAwayFromZero`, `HalfTowardZero`, `TowardZero`, `AwayFromZero`, `Floor`, `Ceiling` |
| Errors | `ErrOverflow`, `ErrMismatch`, `ErrCurrency`, `ErrSyntax`, `ErrPrecision`, `ErrInvalid` |

## Development

`make check` checks formatting and module metadata, vets, runs shuffled race tests, enforces 95% statement coverage and fuzzes each target for a few seconds. To fuzz for longer, run `make fuzz FUZZTIME=1m`.

The tests compare every operation with a reference on `math/big` that rounds from the definition of each mode, for all pairs of edge values such as `math.MinInt64` and `math.MaxInt64` and for random ones of every magnitude. Allocation is compared with one that hands out the leftover units one by one. The fuzz targets check parsing, decoding, scaling, tax, proration, conversion and allocation against the same references. The module and its tests depend only on the Go standard library.

`make iso` downloads the [ISO 4217 list](https://www.six-group.com/en/products-services/financial-information/market-reference-data/data-standards.html) that SIX, the maintenance agency, publishes now and reports every difference from the table in [iso.go](iso.go). It needs the network, so `make check` does not run it. The [examples](example_test.go) run with the tests, and `make bench` runs the benchmarks.

## Versioning

coin follows [semantic versioning](https://semver.org/). Minor releases before v1.0 may change the API. A release that takes over a new ISO 4217 list says so in the [changelog](CHANGELOG.md), since a code that was withdrawn is then no longer found by `Lookup`.

## Contributing

Questions, bug reports and pull requests are welcome. See the [contributing guide](https://github.com/luminyra/.github/blob/main/CONTRIBUTING.md) and [security policy](https://github.com/luminyra/.github/blob/main/SECURITY.md).

coin is released under the [MIT License](LICENSE).
