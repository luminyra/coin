package coin

import "time"

// Prorate divides the price of the period from start to end at a moment in
// it, in proportion to the time before and after: what a subscription
// canceled at that moment has used, and what is left to refund. The time is
// exact to the nanosecond.
//
// The part before is rounded and the part after is the rest, so the two
// always add up to the amount. It returns [ErrInvalid] unless start is before
// end and at is neither before start nor after end, and for periods longer
// than a [time.Duration], about 292 years.
func (a Amount) Prorate(start, end, at time.Time, r Rounding) (before, after Amount, err error) {
	// Round(0) drops monotonic clock readings, which may disagree with the
	// wall clock.
	start, end, at = start.Round(0), end.Round(0), at.Round(0)
	if !start.Before(end) || at.Before(start) || at.After(end) {
		return Amount{}, Amount{}, fail(ErrInvalid, "prorate from %s to %s at %s", stamp(start), stamp(end), stamp(at))
	}
	whole := end.Sub(start)
	if !start.Add(whole).Equal(end) {
		return Amount{}, Amount{}, fail(ErrInvalid, "prorate from %s to %s: period too long", stamp(start), stamp(end))
	}
	return a.prorate(int64(at.Sub(start)), int64(whole), r)
}

// ProrateDays is like [Amount.Prorate] but counts calendar days and ignores
// the time of day. The day of end is the first one after the period, and the
// day of at counts as after: a period from March 1 to April 1 has 31 days,
// and at March 11 ten of them are before.
//
// Days are those of start's location, to which end and at are converted. A
// day counts as one whether it has 23, 24 or 25 hours. The period must have
// at least one day.
func (a Amount) ProrateDays(start, end, at time.Time, r Rounding) (before, after Amount, err error) {
	loc := start.Location()
	first, last, day := dayNumber(start), dayNumber(end.In(loc)), dayNumber(at.In(loc))
	if first >= last || day < first || day > last {
		return Amount{}, Amount{}, fail(ErrInvalid, "prorate days from %s to %s at %s", stamp(start), stamp(end), stamp(at))
	}
	return a.prorate(day-first, last-first, r)
}

func (a Amount) prorate(part, whole int64, r Rounding) (before, after Amount, err error) {
	v, err := mulDiv(a.minor, part, uint64(whole), 0, r)
	if err != nil {
		return Amount{}, Amount{}, err
	}
	// v lies between zero and a, so the difference cannot overflow.
	return a.currency.Amount(v), a.currency.Amount(a.minor - v), nil
}

// dayNumber numbers the calendar days of t's location.
func dayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60)
}

func stamp(t time.Time) string { return t.Format(time.RFC3339Nano) }
