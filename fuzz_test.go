package coin

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"math/big"
	"regexp"
	"strings"
	"testing"
)

var decimalForm = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// FuzzParse checks that parsing accepts exactly the documented form, agrees
// with big.Rat and survives a round trip.
func FuzzParse(f *testing.F) {
	for _, s := range []string{"19.99", "-0.05", "1.005", "92233720368547758.08", "-92233720368547758.08", "00", "1e5", ".5", "5.", "1_0"} {
		f.Add(s, uint8(2), uint8(1))
	}
	f.Fuzz(func(t *testing.T, s string, digits, mode uint8) {
		c := MustCurrency("FUZZ", int(digits%(MaxDigits+1)))
		r := allRoundings[int(mode)%len(allRoundings)]
		a, err := c.ParseRound(s, r)
		exact, exactErr := c.Parse(s)
		if !decimalForm.MatchString(s) {
			wantErr(t, s, err, ErrSyntax)
			wantErr(t, s, exactErr, ErrSyntax)
			return
		}
		x, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("big.Rat refuses %q", s)
		}
		x.Mul(x, new(big.Rat).SetInt(new(big.Int).SetUint64(pow10[c.Digits()])))
		checkRef(t, s, a, err, refRound(x, r))
		if !x.IsInt() {
			wantErr(t, s, exactErr, ErrPrecision)
		} else {
			checkRef(t, s, exact, exactErr, x.Num())
		}
		if err == nil {
			if back, err := c.Parse(a.Decimal()); err != nil || back != a {
				t.Fatalf("%q: %v parses as %v, %v", s, a, back, err)
			}
		}
	})
}

// FuzzParseRate checks that a parsed rate is the number that was written.
func FuzzParseRate(f *testing.F) {
	for _, s := range []string{"8.25%", "0.0825", "1/3", "-7.2", "0.000000000000000001", "9223372036854775807/2", "1/0", "4611686018427387903.5", "010/1"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		r, err := ParseRate(s)
		if err != nil {
			if r != (Rate{}) {
				t.Fatalf("ParseRate(%q) = %v, %v", s, r, err)
			}
			return
		}
		number, percent := s, false
		if s[len(s)-1] == '%' {
			number, percent = s[:len(s)-1], true
		}
		x, ok := new(big.Rat), true
		if n, d, fraction := strings.Cut(number, "/"); fraction {
			// Rat.SetString reads a leading zero in a fraction as octal.
			num, ok1 := new(big.Int).SetString(n, 10)
			den, ok2 := new(big.Int).SetString(d, 10)
			if ok = ok1 && ok2; ok {
				x.SetFrac(num, den)
			}
		} else {
			x, ok = x.SetString(number)
		}
		if !ok {
			t.Fatalf("ParseRate accepts %q as %v", s, r)
		}
		if percent {
			x.Quo(x, big.NewRat(100, 1))
		}
		if r.rat().Cmp(x) != 0 {
			t.Fatalf("ParseRate(%q) = %v, want %v", s, r, x)
		}
		if back, err := ParseRate(r.String()); err != nil || back != r {
			t.Fatalf("%v parses as %v, %v", r, back, err)
		}
	})
}

// FuzzDecode checks that whatever text and JSON decode to encodes back to
// the same amount.
func FuzzDecode(f *testing.F) {
	for _, s := range []string{`{"amount":"19.99","currency":"USD"}`, `{"amount":5,"currency":"JPY"}`, "null", "19.99 USD", "1.000 KWD", "1 PTS", `{"amount":"1"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		a := pts.Amount(0)
		if json.Unmarshal(data, &a) == nil {
			out, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			back := pts.Amount(0)
			if err := json.Unmarshal(out, &back); err != nil || back != a {
				t.Fatalf("%s: %s decodes to %v, %v", data, out, back, err)
			}
		}
		a = pts.Amount(0)
		if a.UnmarshalText(data) == nil {
			out, err := a.MarshalText()
			if err != nil {
				t.Fatal(err)
			}
			back := pts.Amount(0)
			if err := back.UnmarshalText(out); err != nil || back != a {
				t.Fatalf("%s: %s decodes to %v, %v", data, out, back, err)
			}
		}
	})
}

func addInts(f *testing.F) {
	f.Add(int64(math.MinInt64), int64(math.MaxInt64), int64(1), uint8(0), uint8(0))
	f.Add(int64(math.MaxInt64), int64(math.MaxInt64), int64(math.MaxInt64), uint8(2), uint8(18))
	f.Add(int64(5), int64(1), int64(2), uint8(1), uint8(3))
	f.Add(int64(-1999), int64(825), int64(10000), uint8(5), uint8(20))
}

// FuzzScale checks scaling, both taxes and proration against big.Rat.
func FuzzScale(f *testing.F) {
	addInts(f)
	f.Fuzz(func(t *testing.T, v, num, den int64, mode, _ uint8) {
		rate, err := NewRate(num, den)
		if err != nil {
			return
		}
		r := allRoundings[int(mode)%len(allRoundings)]
		a := usd.Amount(v)
		x := new(big.Rat).Mul(new(big.Rat).SetInt64(v), rate.rat())
		got, err := a.Scale(rate, r)
		checkRef(t, "Scale", got, err, refRound(x, r))
		if rate.Sign() < 0 {
			return
		}
		inner, err := a.ExtractTax(rate, r)
		if sum, addErr := inner.Net.Add(inner.Tax); err != nil || addErr != nil || sum != a {
			t.Fatalf("ExtractTax(%v, %v) = %v, %v", a, rate, inner, err)
		}
		if taxed, err := a.AddTax(rate, r); err == nil {
			if back, err := taxed.Gross.ExtractTax(rate, r); err != nil || back != taxed {
				t.Fatalf("AddTax %v, ExtractTax %v, %v", taxed, back, err)
			}
		}
		if num >= 0 && den > 0 && num <= den {
			before, after, err := a.prorate(num, den, r)
			checkRef(t, "prorate", before, err, refRound(x, r))
			if sum, err := before.Add(after); err != nil || sum != a {
				t.Fatalf("%v + %v is not %v", before, after, a)
			}
		}
	})
}

// FuzzConvert checks conversion between any numbers of decimal places.
func FuzzConvert(f *testing.F) {
	addInts(f)
	f.Fuzz(func(t *testing.T, v, num, den int64, mode, places uint8) {
		rate, err := NewRate(num, den)
		if err != nil || rate.Sign() <= 0 {
			return
		}
		r := allRoundings[int(mode)%len(allRoundings)]
		from := MustCurrency("FROM", int(places)%(MaxDigits+1))
		to := MustCurrency("TO", int(places)/(MaxDigits+1))
		x := new(big.Rat).Mul(new(big.Rat).SetInt64(v), rate.rat())
		x.Mul(x, new(big.Rat).SetFrac(new(big.Int).SetUint64(pow10[to.Digits()]), new(big.Int).SetUint64(pow10[from.Digits()])))
		got, err := from.Amount(v).Convert(to, rate, r)
		checkRef(t, "Convert", got, err, refRound(x, r))
	})
}

// FuzzAllocate checks allocation by any weights against the reference.
func FuzzAllocate(f *testing.F) {
	f.Add(int64(100), []byte{1, 1, 1}, uint8(0))
	f.Add(int64(math.MinInt64), []byte{255, 255, 255, 255}, uint8(56))
	f.Fuzz(func(t *testing.T, minor int64, data []byte, shift uint8) {
		if len(data) > 32 {
			return
		}
		weights := make([]int64, len(data))
		positive := false
		for i, b := range data {
			var word [8]byte
			word[0], word[3], word[7] = b, b^0x5a, b
			w := int64(binary.LittleEndian.Uint64(word[:]) >> 1)
			weights[i] = w >> (shift % 63)
			positive = positive || weights[i] > 0
		}
		parts, err := usd.Amount(minor).Allocate(weights...)
		if !positive {
			wantErr(t, "no weight", err, ErrInvalid)
			return
		}
		checkAllocation(t, minor, weights, parts, err)
	})
}
