package coin

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
)

// Rounding says how a result between two minor units becomes one of them.
// The zero Rounding is invalid and makes every function that takes one
// return [ErrInvalid], so that a rounding is always chosen, never assumed.
type Rounding uint8

const (
	_ Rounding = iota
	// HalfEven rounds to the nearest unit, and a half to the even one, so
	// that halves do not add up in one direction: 2.5 to 2, 3.5 to 4. It is
	// also called banker's rounding.
	HalfEven
	// HalfAwayFromZero rounds to the nearest unit, and a half away from
	// zero: 2.5 to 3, -2.5 to -3. It is the rounding taught at school,
	// often called half up.
	HalfAwayFromZero
	// HalfTowardZero rounds to the nearest unit, and a half toward zero:
	// 2.5 to 2, -2.5 to -2.
	HalfTowardZero
	// TowardZero drops the fraction: 2.9 to 2, -2.9 to -2.
	TowardZero
	// AwayFromZero rounds any fraction away from zero: 2.1 to 3, -2.1 to -3.
	AwayFromZero
	// Floor rounds down: 2.9 to 2, -2.1 to -3.
	Floor
	// Ceiling rounds up: 2.1 to 3, -2.9 to -2.
	Ceiling
)

var roundingNames = [...]string{
	"invalid", "HalfEven", "HalfAwayFromZero", "HalfTowardZero", "TowardZero", "AwayFromZero", "Floor", "Ceiling",
}

// String returns the name of the rounding, such as "HalfEven".
func (r Rounding) String() string {
	if int(r) < len(roundingNames) {
		return roundingNames[r]
	}
	return "Rounding(" + strconv.Itoa(int(r)) + ")"
}

func (r Rounding) check() error {
	if r < HalfEven || r > Ceiling {
		return fail(ErrInvalid, "rounding %s", r)
	}
	return nil
}

// away reports whether a result with a fraction rounds to the magnitude
// above it. half compares the fraction with one half.
func (r Rounding) away(neg, odd bool, half int) bool {
	switch r {
	case HalfEven:
		return half > 0 || half == 0 && odd
	case HalfAwayFromZero:
		return half >= 0
	case HalfTowardZero:
		return half > 0
	case AwayFromZero:
		return true
	case Floor:
		return neg
	case Ceiling:
		return !neg
	}
	return false // TowardZero
}

// finish rounds the magnitude q, with a fraction if inexact, and gives it
// its sign.
func (r Rounding) finish(neg bool, q uint64, inexact bool, half int) (int64, error) {
	limit := uint64(math.MaxInt64)
	if neg {
		limit++ // -2^63 fits
	}
	if q <= limit && inexact && r.away(neg, q&1 == 1, half) {
		q++
	}
	if q > limit {
		return 0, ErrOverflow
	}
	return signed(neg, q), nil
}

// abs returns the magnitude of v, which fits a uint64 even for MinInt64.
func abs(v int64) uint64 {
	if v < 0 {
		return -uint64(v)
	}
	return uint64(v)
}

// signed returns the magnitude u, at most 2^63 if neg and 2^63-1 if not,
// with its sign.
func signed(neg bool, u uint64) int64 {
	if neg {
		return int64(-u)
	}
	return int64(u)
}

// pow10 holds the powers of ten that a uint64 of minor units needs.
var pow10 = [MaxDigits + 1]uint64{
	1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18,
}

// mulDiv returns v × num ÷ den × 10^shift, rounded once. den is positive
// and shift between -MaxDigits and MaxDigits.
func mulDiv(v, num int64, den uint64, shift int, r Rounding) (int64, error) {
	if err := r.check(); err != nil {
		return 0, err
	}
	neg := (v < 0) != (num < 0)
	scaleNum, scaleDen := uint64(1), uint64(1)
	if shift >= 0 {
		scaleNum = pow10[shift]
	} else {
		scaleDen = pow10[-shift]
	}
	nHi, n := bits.Mul64(abs(num), scaleNum)
	dHi, d := bits.Mul64(den, scaleDen)
	if nHi != 0 || dHi != 0 {
		return mulDivBig(neg, abs(v), abs(num), scaleNum, den, scaleDen, r)
	}
	hi, lo := bits.Mul64(abs(v), n)
	if hi >= d {
		return 0, ErrOverflow
	}
	q, rem := bits.Div64(hi, lo, d)
	// Compare rem with d-rem rather than 2×rem with d, which may overflow.
	return r.finish(neg, q, rem != 0, compare(rem, d-rem))
}

// mulDivBig is mulDiv for factors whose products exceed 64 bits.
func mulDivBig(neg bool, v, num, scaleNum, den, scaleDen uint64, r Rounding) (int64, error) {
	n := new(big.Int).SetUint64(v)
	n.Mul(n, new(big.Int).SetUint64(num))
	n.Mul(n, new(big.Int).SetUint64(scaleNum))
	d := new(big.Int).SetUint64(den)
	d.Mul(d, new(big.Int).SetUint64(scaleDen))
	q, rem := n.QuoRem(n, d, new(big.Int))
	if !q.IsUint64() {
		return 0, ErrOverflow
	}
	inexact := rem.Sign() != 0
	return r.finish(neg, q.Uint64(), inexact, rem.Lsh(rem, 1).Cmp(d))
}

func compare(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
