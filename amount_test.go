package coin

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"
)

var (
	_ driver.Valuer = Amount{}
	_ sql.Scanner   = (*Amount)(nil)
	_ driver.Valuer = Rate{}
	_ sql.Scanner   = (*Rate)(nil)
	_ driver.Valuer = Currency{}
	_ sql.Scanner   = (*Currency)(nil)
)

func TestArithmetic(t *testing.T) {
	check := func(x, y int64) {
		t.Helper()
		a, b, bx, by := usd.Amount(x), usd.Amount(y), big.NewInt(x), big.NewInt(y)
		sum, err := a.Add(b)
		checkRef(t, fmt.Sprintf("%d + %d", x, y), sum, err, new(big.Int).Add(bx, by))
		diff, err := a.Sub(b)
		checkRef(t, fmt.Sprintf("%d - %d", x, y), diff, err, new(big.Int).Sub(bx, by))
		product, err := a.Mul(y)
		checkRef(t, fmt.Sprintf("%d × %d", x, y), product, err, new(big.Int).Mul(bx, by))
		neg, err := a.Neg()
		checkRef(t, fmt.Sprintf("-(%d)", x), neg, err, new(big.Int).Neg(bx))
		if c, err := a.Cmp(b); err != nil || c != bx.Cmp(by) || a.Sign() != bx.Sign() {
			t.Fatalf("Cmp(%d, %d) = %d, %v", x, y, c, err)
		}
	}
	for _, x := range edges {
		for _, y := range edges {
			check(x, y)
		}
	}
	rng := newRNG()
	for range 100_000 {
		check(randInt64(rng), randInt64(rng))
	}
}

func TestMismatch(t *testing.T) {
	bare := Currency{}.Amount(5)
	for _, pair := range [][2]Amount{
		{usd.Amount(1), eur.Amount(1)}, {usd.Amount(0), eur.Amount(0)},
		{pts.Amount(1), MustCurrency("PTS", 0).Amount(1)}, {bare, usd.Amount(1)}, {usd.Amount(0), bare},
	} {
		a, b := pair[0], pair[1]
		_, err := a.Add(b)
		wantErr(t, "Add", err, ErrMismatch)
		_, err = a.Sub(b)
		wantErr(t, "Sub", err, ErrMismatch)
		_, err = a.Cmp(b)
		wantErr(t, "Cmp", err, ErrMismatch)
	}
}

func TestZeroAmount(t *testing.T) {
	var zero Amount
	for _, a := range []Amount{usd.Amount(5), usd.Amount(-5), usd.Amount(0), zero} {
		if got, err := zero.Add(a); err != nil || got != a {
			t.Errorf("0 + %v = %v, %v", a, got, err)
		}
		if got, err := a.Add(zero); err != nil || got != a {
			t.Errorf("%v + 0 = %v, %v", a, got, err)
		}
		if got, err := a.Sub(zero); err != nil || got != a {
			t.Errorf("%v - 0 = %v, %v", a, got, err)
		}
		neg, _ := a.Neg()
		if got, err := zero.Sub(a); err != nil || got != neg {
			t.Errorf("0 - %v = %v, %v", a, got, err)
		}
		if got, err := a.Cmp(zero); err != nil || got != a.Sign() {
			t.Errorf("Cmp(%v, 0) = %v, %v", a, got, err)
		}
	}
	_, err := zero.Sub(usd.Amount(math.MinInt64))
	wantErr(t, "0 - MinInt64", err, ErrOverflow)
	if zero == usd.Amount(0) {
		t.Error("the zero Amount equals 0.00 USD")
	}
}

func TestParseFormat(t *testing.T) {
	for _, tt := range []struct {
		c     Currency
		text  string
		minor int64
		out   string
	}{
		{usd, "19.99", 1999, "19.99"}, {usd, "0", 0, "0.00"}, {usd, "-0", 0, "0.00"}, {usd, "-0.05", -5, "-0.05"},
		{usd, "5", 500, "5.00"}, {usd, "5.1", 510, "5.10"}, {usd, "005.10", 510, "5.10"}, {usd, "19.990000", 1999, "19.99"},
		{usd, "92233720368547758.07", math.MaxInt64, "92233720368547758.07"},
		{usd, "-92233720368547758.08", math.MinInt64, "-92233720368547758.08"},
		{jpy, "500", 500, "500"}, {jpy, "500.00", 500, "500"}, {jpy, "-9223372036854775808", math.MinInt64, "-9223372036854775808"},
		{kwd, "1.234", 1234, "1.234"}, {kwd, "-0.001", -1, "-0.001"},
		{wei, "9.223372036854775807", math.MaxInt64, "9.223372036854775807"}, {wei, "0.000000000000000001", 1, "0.000000000000000001"},
	} {
		a, err := tt.c.Parse(tt.text)
		if err != nil || a != tt.c.Amount(tt.minor) || a.Decimal() != tt.out || a.String() != tt.out+" "+tt.c.Code() {
			t.Errorf("Parse(%s %s) = %v (%d), %v", tt.text, tt.c, a, a.Minor(), err)
		}
	}
	for _, tt := range []struct {
		c    Currency
		text string
		want error
	}{
		{usd, "", ErrSyntax}, {usd, "-", ErrSyntax}, {usd, ".", ErrSyntax}, {usd, ".5", ErrSyntax}, {usd, "5.", ErrSyntax},
		{usd, "+5", ErrSyntax}, {usd, "--5", ErrSyntax}, {usd, "1,000", ErrSyntax}, {usd, "1e3", ErrSyntax}, {usd, " 1", ErrSyntax},
		{usd, "1 ", ErrSyntax}, {usd, "1.2.3", ErrSyntax}, {usd, "NaN", ErrSyntax}, {usd, "0x10", ErrSyntax}, {usd, "１", ErrSyntax},
		{usd, "1.\x00", ErrSyntax}, {usd, "99999999999999999999999x", ErrSyntax},
		{usd, "19.999", ErrPrecision}, {usd, "0.001", ErrPrecision}, {jpy, "1.5", ErrPrecision}, {kwd, "1.2345", ErrPrecision},
		{usd, "92233720368547758.08", ErrOverflow}, {usd, "-92233720368547758.09", ErrOverflow},
		{jpy, "18446744073709551616", ErrOverflow}, {jpy, strings.Repeat("9", 100_000), ErrOverflow}, {wei, "10", ErrOverflow},
		{Currency{}, "1", ErrCurrency},
	} {
		a, err := tt.c.Parse(tt.text)
		wantErr(t, fmt.Sprintf("Parse(%q %s)", clip(tt.text), tt.c), err, tt.want)
		if a != (Amount{}) || err != nil && len(err.Error()) > 200 {
			t.Errorf("Parse(%q) = %v, %v", clip(tt.text), a, err)
		}
	}
	if s := (Amount{}).String(); s != "0" {
		t.Errorf("zero Amount prints %q", s)
	}
}

func TestParseRound(t *testing.T) {
	rng := newRNG()
	currencies := []Currency{usd, jpy, kwd, wei}
	check := func(c Currency, text string) {
		t.Helper()
		x, _ := new(big.Rat).SetString(text)
		x.Mul(x, new(big.Rat).SetInt(new(big.Int).SetUint64(pow10[c.Digits()])))
		for _, r := range allRoundings {
			a, err := c.ParseRound(text, r)
			checkRef(t, fmt.Sprintf("ParseRound(%s %s, %s)", text, c, r), a, err, refRound(x, r))
		}
	}
	for _, text := range []string{
		"0.005", "0.015", "-0.005", "-0.015", "0.0050000000000000000000000001", "0.00499999999999999999999999", "0.5", "1.5", "-2.5",
		"-0.0000000000000000000000001", "92233720368547758.074999", "92233720368547758.075", "-92233720368547758.085", "-92233720368547758.084",
		"9223372036854775807.5", "-9223372036854775808.5", "18446744073709551615.9",
	} {
		for _, c := range currencies {
			check(c, text)
		}
	}
	for range 20_000 {
		text := fmt.Sprintf("%d.%0*d", randInt64(rng), 1+rng.IntN(25), rng.IntN(1000))
		check(currencies[rng.IntN(len(currencies))], text)
	}
	_, err := usd.ParseRound("1", 0)
	wantErr(t, "no rounding", err, ErrInvalid)
	_, err = usd.ParseRound("x", Floor)
	wantErr(t, "syntax", err, ErrSyntax)
}

func TestNewAndParse(t *testing.T) {
	if a, err := New(1999, "USD"); err != nil || a != usd.Amount(1999) || a.Currency() != usd {
		t.Errorf("New = %v, %v", a, err)
	}
	_, err := New(1, "nope")
	wantErr(t, "New", err, ErrCurrency)
	if a, err := Parse("-19.99 USD"); err != nil || a != usd.Amount(-1999) {
		t.Errorf("Parse = %v, %v", a, err)
	}
	for text, want := range map[string]error{
		"": ErrSyntax, "19.99": ErrSyntax, "19.99USD": ErrSyntax, "19.99\tUSD": ErrSyntax, " USD": ErrSyntax,
		"19.99 usd": ErrCurrency, "19.99  USD": ErrCurrency, "19.99 ": ErrCurrency, "19.99 USD ": ErrCurrency, "USD 19.99": ErrCurrency,
		"19.999 USD": ErrPrecision,
	} {
		_, err := Parse(text)
		wantErr(t, fmt.Sprintf("Parse(%q)", text), err, want)
	}
}

func TestJSON(t *testing.T) {
	type order struct {
		Price Amount `json:"price"`
		Tip   Amount `json:"tip,omitzero"`
	}
	in := order{Price: usd.Amount(0)}
	data, err := json.Marshal(in)
	if err != nil || string(data) != `{"price":{"amount":"0.00","currency":"USD"}}` {
		t.Fatalf("%s, %v", data, err)
	}
	if data, err = json.Marshal(Amount{}); err != nil || string(data) != "null" {
		t.Errorf("zero Amount is %s, %v", data, err)
	}
	a := usd.Amount(1)
	if err := json.Unmarshal([]byte("null"), &a); err != nil || a != (Amount{}) {
		t.Errorf("null decodes to %v, %v", a, err)
	}
	a = pts.Amount(0)
	if err := json.Unmarshal([]byte(`{"amount":"12.5","currency":"PTS"}`), &a); err != nil || a != pts.Amount(1250) {
		t.Errorf("own currency decodes to %v, %v", a, err)
	}
	if err := json.Unmarshal([]byte(`{"amount":"5","currency":"JPY","note":1}`), &a); err != nil || a != jpy.Amount(5) {
		t.Errorf("other currency decodes to %v, %v", a, err)
	}
	for text, want := range map[string]error{
		`{"amount":1999,"currency":"USD"}`:    ErrSyntax,
		`{"amount":"19.99"}`:                  ErrSyntax,
		`{"currency":"USD"}`:                  ErrSyntax,
		`{}`:                                  ErrSyntax,
		`[]`:                                  ErrSyntax,
		`"19.99 USD"`:                         ErrSyntax,
		`{"amount":"","currency":"USD"}`:      ErrSyntax,
		`{"amount":"1.001","currency":"USD"}`: ErrPrecision,
		`{"amount":"1","currency":"PTS"}`:     ErrCurrency,
		`{"amount":"1","currency":""}`:        ErrCurrency,
		`{"amount":"1e30","currency":"USD"}`:  ErrSyntax,
		`{"amount":"9999999999999999999999","currency":"USD"}`: ErrOverflow,
	} {
		a := eur.Amount(7)
		wantErr(t, text, json.Unmarshal([]byte(text), &a), want)
		if a != eur.Amount(7) {
			t.Errorf("%s changed the amount to %v", text, a)
		}
	}
	_, err = json.Marshal(Currency{}.Amount(5))
	wantErr(t, "no currency", err, ErrCurrency)

	// As a map key an amount is text.
	data, err = json.Marshal(map[Amount]int{usd.Amount(1999): 1})
	if err != nil || string(data) != `{"19.99 USD":1}` {
		t.Errorf("map key is %s, %v", data, err)
	}
}

func TestTextAndSQL(t *testing.T) {
	for _, a := range []Amount{usd.Amount(-1999), jpy.Amount(math.MinInt64), kwd.Amount(1), {}} {
		text, err := a.MarshalText()
		if err != nil {
			t.Fatal(err)
		}
		got := eur.Amount(1)
		if err := got.UnmarshalText(text); err != nil || got != a {
			t.Errorf("%q decodes to %v, %v", text, got, err)
		}
		v, err := a.Value()
		if err != nil || !driver.IsValue(v) {
			t.Fatalf("Value = %v, %v", v, err)
		}
		got = eur.Amount(1)
		if err := got.Scan(v); err != nil || got != a {
			t.Errorf("Scan(%v) = %v, %v", v, got, err)
		}
	}
	a := pts.Amount(0)
	if err := a.Scan([]byte("1.5 PTS")); err != nil || a != pts.Amount(150) {
		t.Errorf("Scan = %v, %v", a, err)
	}
	wantErr(t, "Scan int64", a.Scan(int64(5)), ErrInvalid)
	wantErr(t, "Scan float64", a.Scan(5.0), ErrInvalid)
	wantErr(t, "Scan text", a.Scan("5"), ErrSyntax)
	if a != pts.Amount(150) {
		t.Errorf("failed Scan changed the amount to %v", a)
	}
	bare := Currency{}.Amount(5)
	_, err := bare.MarshalText()
	wantErr(t, "MarshalText", err, ErrCurrency)
	_, err = bare.Value()
	wantErr(t, "Value", err, ErrCurrency)
}

func TestScaleAndConvert(t *testing.T) {
	rng := newRNG()
	currencies := []Currency{usd, jpy, kwd, wei, pts}
	check := func(v int64, rate Rate, from, to Currency) {
		t.Helper()
		x := new(big.Rat).SetInt64(v)
		x.Mul(x, rate.rat())
		a := from.Amount(v)
		for _, r := range allRoundings {
			got, err := a.Scale(rate, r)
			checkRef(t, fmt.Sprintf("%d × %s %s", v, rate, r), got, err, refRound(x, r))
			if err == nil && got.Currency() != from {
				t.Fatalf("Scale returns %v", got)
			}
		}
		if rate.Sign() <= 0 {
			_, err := a.Convert(to, rate, HalfEven)
			wantErr(t, "Convert at "+rate.String(), err, ErrInvalid)
			return
		}
		x.Mul(x, new(big.Rat).SetInt(new(big.Int).SetUint64(pow10[to.Digits()])))
		x.Quo(x, new(big.Rat).SetInt(new(big.Int).SetUint64(pow10[from.Digits()])))
		for _, r := range allRoundings {
			got, err := a.Convert(to, rate, r)
			checkRef(t, fmt.Sprintf("%d %s to %s at %s %s", v, from, to, rate, r), got, err, refRound(x, r))
			if err == nil && got.Currency() != to {
				t.Fatalf("Convert returns %v", got)
			}
		}
	}
	var rates []Rate
	for _, n := range edges {
		for _, d := range edges {
			if r, err := NewRate(n, d); err == nil {
				rates = append(rates, r)
			}
		}
	}
	for _, v := range edges {
		for _, rate := range rates {
			check(v, rate, currencies[rng.IntN(len(currencies))], currencies[rng.IntN(len(currencies))])
		}
	}
	for range 20_000 {
		check(randInt64(rng), randRate(rng), currencies[rng.IntN(len(currencies))], currencies[rng.IntN(len(currencies))])
	}
}

func TestConvertErrors(t *testing.T) {
	one := MustRate("1")
	_, err := Amount{}.Convert(usd, one, HalfEven)
	wantErr(t, "from nothing", err, ErrCurrency)
	_, err = usd.Amount(1).Convert(Currency{}, one, HalfEven)
	wantErr(t, "to nothing", err, ErrCurrency)
	_, err = usd.Amount(1).Convert(eur, Rate{}, HalfEven)
	wantErr(t, "zero rate", err, ErrInvalid)
	for _, r := range []Rounding{0, Ceiling + 1, 255} {
		_, err = usd.Amount(1).Convert(eur, one, r)
		wantErr(t, "Convert rounding "+r.String(), err, ErrInvalid)
		_, err = usd.Amount(1).Scale(one, r)
		wantErr(t, "Scale rounding "+r.String(), err, ErrInvalid)
	}
}

func TestRoundingString(t *testing.T) {
	for r, want := range map[Rounding]string{0: "invalid", HalfEven: "HalfEven", Ceiling: "Ceiling", 9: "Rounding(9)"} {
		if r.String() != want {
			t.Errorf("%d prints %s", r, r)
		}
	}
}
