package coin

import (
	"database/sql"
	"encoding/json"
	"math"
	"math/big"
	"strings"
	"testing"
)

func TestParseRate(t *testing.T) {
	for _, tt := range []struct {
		in       string
		num, den int64
		out      string
	}{
		{"0.0825", 33, 400, "0.0825"}, {"8.25%", 33, 400, "0.0825"}, {"33/400", 33, 400, "0.0825"}, {"82500/1000000", 33, 400, "0.0825"},
		{"7.2", 36, 5, "7.2"}, {"1", 1, 1, "1"}, {"100%", 1, 1, "1"}, {"250%", 5, 2, "2.5"}, {"0", 0, 1, "0"}, {"-0.00%", 0, 1, "0"},
		{"1/3", 1, 3, "1/3"}, {"-2/6", -1, 3, "-1/3"}, {"-0.5", -1, 2, "-0.5"}, {"0/5", 0, 1, "0"},
		{"0.000000000000000001", 1, 1e18, "0.000000000000000001"},
		{"0.0000000000000001%", 1, 1e18, "0.000000000000000001"},
		{"0.500000000000000000000000000000", 1, 2, "0.5"},
		{"9223372036854775807", math.MaxInt64, 1, "9223372036854775807"},
		{"4611686018427387903.5", math.MaxInt64, 2, "4611686018427387903.5"},
		{"-9223372036854775808/2", -1 << 62, 1, "-4611686018427387904"},
		{"1/9223372036854775807", 1, math.MaxInt64, "1/9223372036854775807"},
	} {
		r, err := ParseRate(tt.in)
		if err != nil || r.Num() != tt.num || r.Den() != tt.den || r.String() != tt.out {
			t.Errorf("ParseRate(%s) = %v (%d/%d), %v", tt.in, r, r.Num(), r.Den(), err)
		}
	}
	for in, want := range map[string]error{
		"": ErrSyntax, "%": ErrSyntax, "-": ErrSyntax, "8,25": ErrSyntax, "8.25 %": ErrSyntax, "8.25%%": ErrSyntax, "+1": ErrSyntax,
		"1e2": ErrSyntax, "1/": ErrSyntax, "/2": ErrSyntax, "1/-2": ErrSyntax, "1/2/3": ErrSyntax, "1.5/2": ErrSyntax, "1/2%": ErrSyntax, "--1/2": ErrSyntax,
		"0.0000000000000000001":              ErrPrecision,
		"0.00000000000000001%":               ErrPrecision,
		"0.1" + strings.Repeat("1", 100_000): ErrPrecision,
		"9223372036854775808":                ErrOverflow,
		"-9223372036854775808":               ErrOverflow,
		"123456.123456789012345":             ErrOverflow,
		strings.Repeat("9", 100_000):         ErrOverflow,
		"9223372036854775808/3":              ErrOverflow,
		"3/9223372036854775808":              ErrOverflow,
		"1/0":                                ErrInvalid,
	} {
		r, err := ParseRate(in)
		wantErr(t, clip(in), err, want)
		if r != (Rate{}) || err != nil && len(err.Error()) > 200 {
			t.Errorf("ParseRate(%s) = %v, %v", clip(in), r, err)
		}
	}
	mustPanic(t, func() { MustRate("x") })
}

// sameRate compares a result with the exact one, which a Rate may be too
// small to hold.
func sameRate(t *testing.T, what string, got Rate, err error, want *big.Rat) {
	t.Helper()
	limit := big.NewInt(math.MaxInt64)
	if want.Num().CmpAbs(limit) > 0 || want.Denom().Cmp(limit) > 0 {
		wantErr(t, what, err, ErrOverflow)
		return
	}
	if err != nil || got.rat().Cmp(want) != 0 || got.Den() <= 0 || got.Num() != want.Num().Int64() {
		t.Fatalf("%s = %v, %v; want %v", what, got, err, want)
	}
}

func TestRateArithmetic(t *testing.T) {
	rng := newRNG()
	for range 50_000 {
		n, d := randInt64(rng), randInt64(rng)
		r, err := NewRate(n, d)
		if d == 0 {
			wantErr(t, "NewRate", err, ErrInvalid)
			continue
		}
		sameRate(t, "NewRate", r, err, new(big.Rat).SetFrac(big.NewInt(n), big.NewInt(d)))
		if err != nil {
			continue
		}
		s := randRate(rng)
		if got, want := r.Cmp(s), r.rat().Cmp(s.rat()); got != want || (r == s) != (want == 0) || r.Cmp(r) != 0 {
			t.Fatalf("Cmp(%v, %v) = %d", r, s, got)
		}
		sum, err := r.Add(s)
		sameRate(t, "Add", sum, err, new(big.Rat).Add(r.rat(), s.rat()))
		product, err := r.Mul(s)
		sameRate(t, "Mul", product, err, new(big.Rat).Mul(r.rat(), s.rat()))
		inverse, err := r.Inverse()
		if r.Sign() == 0 {
			wantErr(t, "Inverse", err, ErrInvalid)
		} else if back, err2 := inverse.Inverse(); err != nil || err2 != nil || back != r {
			t.Fatalf("Inverse(%v) = %v, %v", r, inverse, err)
		}
		if back, err := ParseRate(r.String()); err != nil || back != r {
			t.Fatalf("ParseRate(%v) = %v, %v", r, back, err)
		}
	}
}

func TestRateEncoding(t *testing.T) {
	for _, r := range []Rate{MustRate("8.25%"), MustRate("1/3"), {}} {
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		got := MustRate("9")
		if err := json.Unmarshal(data, &got); err != nil || got != r {
			t.Errorf("%s decodes to %v, %v", data, got, err)
		}
		v, _ := r.Value()
		got = MustRate("9")
		if err := got.Scan(v); err != nil || got != r {
			t.Errorf("Scan(%v) = %v, %v", v, got, err)
		}
	}
	r := MustRate("9")
	if json.Unmarshal([]byte("0.0825"), &r) == nil {
		t.Error("a JSON number decodes")
	}
	wantErr(t, "NULL", r.Scan(nil), ErrInvalid)
	wantErr(t, "float64", r.Scan(0.0825), ErrInvalid)
	wantErr(t, "MinInt64", r.Scan(int64(math.MinInt64)), ErrOverflow)
	wantErr(t, "text", r.Scan("x"), ErrSyntax)
	if r != MustRate("9") {
		t.Errorf("failed Scan changed the rate to %v", r)
	}
	if err := r.Scan(int64(3)); err != nil || r != MustRate("3") {
		t.Errorf("Scan(3) = %v, %v", r, err)
	}
	if err := r.Scan([]byte("0.082500")); err != nil || r != MustRate("8.25%") {
		t.Errorf("Scan = %v, %v", r, err)
	}
	var null sql.Null[Rate]
	if err := null.Scan(nil); err != nil || null.Valid {
		t.Errorf("sql.Null = %v, %v", null, err)
	}
}
