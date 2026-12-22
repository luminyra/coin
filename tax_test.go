package coin

import (
	"math"
	"math/big"
	"testing"
)

func TestTax(t *testing.T) {
	vat := MustRate("19%")
	for _, tt := range []struct {
		name            string
		got             func() (Taxed, error)
		net, tax, gross int64
	}{
		{"add", func() (Taxed, error) { return usd.Amount(1050).AddTax(vat, HalfAwayFromZero) }, 1050, 200, 1250},
		{"add half even", func() (Taxed, error) { return usd.Amount(1050).AddTax(vat, HalfEven) }, 1050, 200, 1250},
		{"extract", func() (Taxed, error) { return usd.Amount(1250).ExtractTax(vat, HalfAwayFromZero) }, 1050, 200, 1250},
		{"refund", func() (Taxed, error) { return usd.Amount(-1250).ExtractTax(vat, HalfAwayFromZero) }, -1050, -200, -1250},
		{"zero rate", func() (Taxed, error) { return usd.Amount(1250).ExtractTax(Rate{}, HalfEven) }, 1250, 0, 1250},
		{"smallest", func() (Taxed, error) { return usd.Amount(math.MinInt64).ExtractTax(MustRate("1"), HalfEven) }, -1 << 62, -1 << 62, math.MinInt64},
	} {
		got, err := tt.got()
		if want := (Taxed{usd.Amount(tt.net), usd.Amount(tt.tax), usd.Amount(tt.gross)}); err != nil || got != want {
			t.Errorf("%s = %v, %v", tt.name, got, err)
		}
	}
	for _, f := range []func(Amount, Rate, Rounding) (Taxed, error){Amount.AddTax, Amount.ExtractTax} {
		_, err := f(usd.Amount(1), MustRate("-1%"), HalfEven)
		wantErr(t, "negative rate", err, ErrInvalid)
		_, err = f(usd.Amount(1), vat, 0)
		wantErr(t, "no rounding", err, ErrInvalid)
	}
	_, err := usd.Amount(math.MaxInt64).AddTax(vat, HalfEven)
	wantErr(t, "gross beyond int64", err, ErrOverflow)
	_, err = usd.Amount(math.MaxInt64).AddTax(MustRate("200%"), HalfEven)
	wantErr(t, "tax beyond int64", err, ErrOverflow)
}

func TestTaxReference(t *testing.T) {
	rng := newRNG()
	one := big.NewRat(1, 1)
	added := 0
	for range 50_000 {
		a, rate := usd.Amount(randInt64(rng)), randRate(rng)
		if rng.IntN(2) == 0 { // a rate as taxes have
			rate, _ = NewRate(rng.Int64N(30_000), 100_000)
		}
		if rate.Sign() < 0 {
			continue
		}
		r := allRoundings[rng.IntN(len(allRoundings))]
		x := new(big.Rat).SetInt64(a.Minor())
		x.Mul(x, rate.rat())

		taxed, err := a.AddTax(rate, r)
		tax := refRound(x, r)
		gross := new(big.Int).Add(tax, big.NewInt(a.Minor()))
		if tax.IsInt64() {
			checkRef(t, "AddTax", taxed.Gross, err, gross)
		} else {
			wantErr(t, "AddTax", err, ErrOverflow)
		}
		if err == nil {
			added++
			if sum, err := taxed.Net.Add(taxed.Tax); err != nil || sum != taxed.Gross || taxed.Net != a {
				t.Fatalf("%v + %v is not %v", taxed.Net, taxed.Tax, taxed.Gross)
			}
			if back, err := taxed.Gross.ExtractTax(rate, r); err != nil || back != taxed {
				t.Fatalf("%v at %s %s: AddTax %v, ExtractTax %v, %v", a, rate, r, taxed, back, err)
			}
		}

		inner, err := a.ExtractTax(rate, r)
		x.Quo(x, new(big.Rat).Add(one, rate.rat()))
		checkRef(t, "ExtractTax", inner.Tax, err, refRound(x, r))
		if sum, err := inner.Net.Add(inner.Tax); err != nil || sum != a || inner.Gross != a {
			t.Fatalf("%v + %v is not %v", inner.Net, inner.Tax, a)
		}
	}
	if added < 10_000 {
		t.Errorf("only %d amounts were taxed", added)
	}
}
