# Changelog

All notable changes to this project are documented in this file. The format
is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.1.0] - 2026-12-23

Released as `v0.1.0`.

### Added

- `Amount`, an int64 of minor units with its `Currency`. `Add`, `Sub`, `Neg`, `Mul` and `Cmp` are exact and return `ErrOverflow` or `ErrMismatch` rather than wrap around or mix currencies.
- `Lookup` and `All` for the ISO 4217 list published on 2026-09-17, with numeric codes and decimal places. `NewCurrency` makes other currencies, and a `Set` looks them up, without a registry. `make iso` compares the table with the list published now.
- `Parse`, `Currency.Parse` and `Currency.ParseRound` for decimal numbers, exact unless a rounding is given; `Amount.String` and `Amount.Decimal` write them.
- `Rate`, an exact fraction for percentages and exchange rates, with `ParseRate`, `NewRate`, `Add`, `Mul`, `Inverse` and `Cmp`.
- Seven `Rounding` modes. Every function that rounds takes one; the zero value is an error.
- `Amount.Scale` and `Amount.Convert`, which round once.
- `Amount.Split`, `Amount.Allocate`, `Amount.Prorate` and `Amount.ProrateDays`, whose parts always add up to the amount.
- `Amount.AddTax` and `Amount.ExtractTax` for prices without and with tax. Net plus tax is always gross.
- JSON, text and `database/sql` support for `Amount`, `Currency` and `Rate`.
