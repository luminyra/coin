package coin

import (
	"cmp"
	"math/big"
	"math/bits"
	"slices"
)

// MaxParts is the most parts that [Amount.Split] and [Amount.Allocate]
// make.
const MaxParts = 1 << 20

// Split divides the amount into n parts that add up to it and differ by at
// most one minor unit. The larger parts come first: 10.00 in 3 is 3.34, 3.33
// and 3.33. A negative amount splits as its positive counterpart does, so
// the parts of a refund match those of the charge.
//
// It returns [ErrInvalid] unless n is between 1 and [MaxParts].
func (a Amount) Split(n int) ([]Amount, error) {
	if n < 1 || n > MaxParts {
		return nil, fail(ErrInvalid, "split into %d parts", n)
	}
	q, extra := abs(a.minor)/uint64(n), abs(a.minor)%uint64(n)
	parts := make([]Amount, n)
	for i := range parts {
		u := q
		if uint64(i) < extra {
			u++
		}
		parts[i] = a.currency.Amount(signed(a.minor < 0, u))
	}
	return parts, nil
}

// Allocate divides the amount in proportion to the weights, into parts that
// add up to it, in the order of the weights. Weights are relative: 1, 1, 2
// and 25, 25, 50 give the same parts.
//
// Each part is first rounded toward zero. The minor units left over, fewer
// than there are parts, go one each to the parts that lost the largest
// fractions, and among equal fractions to the earlier ones. So every part is
// less than one minor unit from its exact share, a part whose share is a
// whole number gets just that, and one of weight zero gets nothing. A
// negative amount is allocated as its positive counterpart is.
//
// It returns [ErrInvalid] for a negative weight, for no weight above zero,
// and for more than [MaxParts] weights.
func (a Amount) Allocate(weights ...int64) ([]Amount, error) {
	if len(weights) > MaxParts {
		return nil, fail(ErrInvalid, "%d weights", len(weights))
	}
	var sum uint128
	for i, w := range weights {
		if w < 0 {
			return nil, fail(ErrInvalid, "weight %d is %d", i, w)
		}
		var carry uint64
		sum.lo, carry = bits.Add64(sum.lo, uint64(w), 0)
		sum.hi += carry
	}
	if sum == (uint128{}) {
		return nil, fail(ErrInvalid, "no weight above zero")
	}

	type share struct {
		index int
		lost  uint128 // the fraction rounded away, times sum
	}
	units := abs(a.minor)
	left := units
	shares := make([]share, len(weights))
	quotas := make([]uint64, len(weights))
	for i, w := range weights {
		q, rem := mulDivMod(units, uint64(w), sum)
		quotas[i] = q
		left -= q
		shares[i] = share{i, rem}
	}
	if left > 0 {
		slices.SortFunc(shares, func(x, y share) int {
			return cmp.Or(y.lost.cmp(x.lost), cmp.Compare(x.index, y.index))
		})
		for _, s := range shares[:left] {
			quotas[s.index]++
		}
	}
	parts := make([]Amount, len(weights))
	for i, q := range quotas {
		parts[i] = a.currency.Amount(signed(a.minor < 0, q))
	}
	return parts, nil
}

type uint128 struct{ hi, lo uint64 }

func (u uint128) cmp(v uint128) int {
	return cmp.Or(cmp.Compare(u.hi, v.hi), cmp.Compare(u.lo, v.lo))
}

func (u uint128) big() *big.Int {
	n := new(big.Int).SetUint64(u.hi)
	return n.Lsh(n, 64).Or(n, new(big.Int).SetUint64(u.lo))
}

// mulDivMod returns the quotient and remainder of a × w ÷ sum, for a weight
// w that is part of sum.
func mulDivMod(a, w uint64, sum uint128) (uint64, uint128) {
	if sum.hi == 0 {
		// w <= sum, so the quotient is at most a and Div64 cannot overflow.
		hi, lo := bits.Mul64(a, w)
		q, rem := bits.Div64(hi, lo, sum.lo)
		return q, uint128{lo: rem}
	}
	n := new(big.Int).SetUint64(a)
	n.Mul(n, new(big.Int).SetUint64(w))
	q, rem := n.QuoRem(n, sum.big(), new(big.Int))
	lo := new(big.Int).SetUint64(rem.Uint64()) // the low 64 bits
	hi := new(big.Int).Rsh(rem, 64)
	return q.Uint64(), uint128{hi: hi.Uint64(), lo: lo.Uint64()}
}
