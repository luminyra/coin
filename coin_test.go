package coin

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

// The reference: exact arithmetic on big.Rat, rounded by definition from the
// integers below and above, which shares nothing with mulDiv.

var allRoundings = []Rounding{HalfEven, HalfAwayFromZero, HalfTowardZero, TowardZero, AwayFromZero, Floor, Ceiling}

func refRound(x *big.Rat, r Rounding) *big.Int {
	floor := new(big.Int).Div(x.Num(), x.Denom()) // Euclidean, so floor for a positive divisor
	frac := new(big.Rat).Sub(x, new(big.Rat).SetInt(floor))
	if frac.Sign() == 0 {
		return floor
	}
	ceil := new(big.Int).Add(floor, big.NewInt(1))
	toZero, fromZero := floor, ceil
	if x.Sign() < 0 {
		toZero, fromZero = ceil, floor
	}
	nearest := func(tie *big.Int) *big.Int {
		switch frac.Cmp(big.NewRat(1, 2)) {
		case -1:
			return floor
		case 1:
			return ceil
		}
		return tie
	}
	switch r {
	case HalfEven:
		if floor.Bit(0) == 0 {
			return nearest(floor)
		}
		return nearest(ceil)
	case HalfAwayFromZero:
		return nearest(fromZero)
	case HalfTowardZero:
		return nearest(toZero)
	case TowardZero:
		return toZero
	case AwayFromZero:
		return fromZero
	case Floor:
		return floor
	case Ceiling:
		return ceil
	}
	panic("no such rounding")
}

// checkRef compares a result with the exact one: equal if it fits an int64,
// and ErrOverflow if not.
func checkRef(t *testing.T, what string, got Amount, err error, want *big.Int) {
	t.Helper()
	if !want.IsInt64() {
		if !errors.Is(err, ErrOverflow) || got != (Amount{}) {
			t.Fatalf("%s = %v, %v; want ErrOverflow for %v", what, got, err, want)
		}
		return
	}
	if err != nil || got.Minor() != want.Int64() {
		t.Fatalf("%s = %v, %v; want %v", what, got, err, want)
	}
}

var edges = []int64{
	math.MinInt64, math.MinInt64 + 1, -1 << 32, -1000, -101, -100, -99, -3, -2, -1, 0,
	1, 2, 3, 99, 100, 101, 1000, 1 << 32, math.MaxInt64 / 2, math.MaxInt64 - 1, math.MaxInt64,
}

// randInt64 returns integers of every magnitude, often an edge.
func randInt64(rng *rand.Rand) int64 {
	if rng.IntN(5) == 0 {
		return edges[rng.IntN(len(edges))]
	}
	return int64(rng.Uint64()) >> rng.IntN(64)
}

func randRate(rng *rand.Rand) Rate {
	for {
		if r, err := NewRate(randInt64(rng), randInt64(rng)); err == nil {
			return r
		}
	}
}

func newRNG() *rand.Rand { return rand.New(rand.NewPCG(1, 2)) }

var (
	usd = MustLookup("USD")
	eur = MustLookup("EUR")
	jpy = MustLookup("JPY")
	kwd = MustLookup("KWD")
	pts = MustCurrency("PTS", 2)
	wei = MustCurrency("ETH", 18)
)

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: error %v, want %v", what, err, want)
	}
}

func mustPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	f()
}
