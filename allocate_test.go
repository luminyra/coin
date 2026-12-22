package coin

import (
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func minors(parts []Amount) []int64 {
	out := make([]int64, len(parts))
	for i, p := range parts {
		out[i] = p.Minor()
	}
	return out
}

func TestSplit(t *testing.T) {
	for _, tt := range []struct {
		minor int64
		n     int
		want  []int64
	}{
		{1000, 3, []int64{334, 333, 333}}, {-1000, 3, []int64{-334, -333, -333}}, {2, 4, []int64{1, 1, 0, 0}},
		{0, 2, []int64{0, 0}}, {7, 1, []int64{7}}, {math.MinInt64, 1, []int64{math.MinInt64}},
		{math.MinInt64, 3, []int64{-3074457345618258603, -3074457345618258603, -3074457345618258602}},
	} {
		parts, err := usd.Amount(tt.minor).Split(tt.n)
		if err != nil || !slices.Equal(minors(parts), tt.want) || parts[0].Currency() != usd {
			t.Errorf("Split(%d, %d) = %v, %v", tt.minor, tt.n, parts, err)
		}
	}
	for _, n := range []int{0, -1, math.MinInt, math.MaxInt, MaxParts + 1} {
		_, err := usd.Amount(1).Split(n)
		wantErr(t, "Split", err, ErrInvalid)
	}
}

func TestAllocate(t *testing.T) {
	const big = math.MaxInt64
	for _, tt := range []struct {
		minor   int64
		weights []int64
		want    []int64
	}{
		{100, []int64{50, 25, 25}, []int64{50, 25, 25}},
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{5, []int64{3, 7}, []int64{2, 3}}, // 1.5 and 3.5: a tie goes to the first
		{10, []int64{1, 2, 3, 0}, []int64{2, 3, 5, 0}},
		{1, []int64{1, 5}, []int64{0, 1}}, // the larger fraction, though later
		{-1, []int64{1, 5}, []int64{0, -1}},
		{1, []int64{0, 0, 1, 1}, []int64{0, 0, 1, 0}},
		{0, []int64{1, 2}, []int64{0, 0}},
		{big, []int64{big, big, big}, []int64{big/3 + 1, big / 3, big / 3}},
		{math.MinInt64, []int64{big, big, big, big}, []int64{-1 << 61, -1 << 61, -1 << 61, -1 << 61}},
		{math.MinInt64, []int64{0, big}, []int64{0, math.MinInt64}},
	} {
		parts, err := usd.Amount(tt.minor).Allocate(tt.weights...)
		if tt.minor == big {
			checkAllocation(t, tt.minor, tt.weights, parts, err)
			continue
		}
		if err != nil || !slices.Equal(minors(parts), tt.want) {
			t.Errorf("Allocate(%d, %v) = %v, %v", tt.minor, tt.weights, parts, err)
		}
	}
	for _, weights := range [][]int64{nil, {0}, {0, 0}, {1, -1}, {math.MinInt64, 1}, make([]int64, MaxParts+1)} {
		_, err := usd.Amount(1).Allocate(weights...)
		wantErr(t, "Allocate", err, ErrInvalid)
	}
}

// checkAllocation compares parts with the reference: exact shares on
// big.Rat, and the leftover units given out one by one to the part that is
// furthest below its share.
func checkAllocation(t *testing.T, minor int64, weights []int64, parts []Amount, err error) {
	t.Helper()
	if err != nil || len(parts) != len(weights) {
		t.Fatalf("Allocate(%d, %v) = %v, %v", minor, weights, parts, err)
	}
	total := new(big.Int)
	for _, w := range weights {
		total.Add(total, big.NewInt(w))
	}
	units := new(big.Int).Abs(big.NewInt(minor))
	left := new(big.Int).Set(units)
	want := make([]*big.Int, len(weights))
	short := make([]*big.Rat, len(weights))
	for i, w := range weights {
		share := new(big.Rat).SetFrac(new(big.Int).Mul(units, big.NewInt(w)), total)
		want[i] = refRound(share, Floor)
		short[i] = share.Sub(share, new(big.Rat).SetInt(want[i]))
		left.Sub(left, want[i])
	}
	for ; left.Sign() > 0; left.Sub(left, big.NewInt(1)) {
		most := 0
		for i := range short {
			if short[i].Cmp(short[most]) > 0 {
				most = i
			}
		}
		want[most].Add(want[most], big.NewInt(1))
		short[most].Sub(short[most], big.NewRat(1, 1))
	}
	sum := new(big.Int)
	for i, p := range parts {
		w := want[i]
		if minor < 0 {
			w.Neg(w)
		}
		if w.Cmp(big.NewInt(p.Minor())) != 0 || p.Currency() != usd || weights[i] == 0 && p.Minor() != 0 {
			t.Fatalf("Allocate(%d, %v) = %v; want %v", minor, weights, parts, want)
		}
		sum.Add(sum, big.NewInt(p.Minor()))
	}
	if sum.Cmp(big.NewInt(minor)) != 0 {
		t.Fatalf("Allocate(%d, %v) adds up to %v", minor, weights, sum)
	}
}

func TestAllocateReference(t *testing.T) {
	rng := newRNG()
	for range 20_000 {
		minor := randInt64(rng)
		weights := randWeights(rng)
		parts, err := usd.Amount(minor).Allocate(weights...)
		checkAllocation(t, minor, weights, parts, err)

		// Equal weights are a split.
		n := len(weights)
		split, err := usd.Amount(minor).Split(n)
		if err != nil {
			t.Fatal(err)
		}
		same, err := usd.Amount(minor).Allocate(slices.Repeat([]int64{weights[0] | 1}, n)...)
		if err != nil || !slices.Equal(split, same) {
			t.Fatalf("Split(%d, %d) = %v, Allocate = %v, %v", minor, n, split, same, err)
		}
	}
}

// randWeights returns weights with at least one, the first, above zero.
func randWeights(rng *rand.Rand) []int64 {
	weights := make([]int64, 1+rng.IntN(8))
	huge := rng.IntN(3) == 0
	for i := range weights {
		weights[i] = randInt64(rng) & math.MaxInt64
		if huge {
			weights[i] |= 1 << 62
		}
	}
	weights[0] |= 1
	return weights
}
