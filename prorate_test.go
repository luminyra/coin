package coin

import (
	"math"
	"math/big"
	"testing"
	"time"
	_ "time/tzdata"
)

func TestProrate(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	start, end := at("2026-04-01T00:00:00Z"), at("2026-05-01T00:00:00Z")
	for _, tt := range []struct {
		at            string
		before, after int64
	}{
		{"2026-04-01T00:00:00Z", 0, 3000}, {"2026-05-01T00:00:00Z", 3000, 0}, {"2026-04-16T00:00:00Z", 1500, 1500},
		{"2026-04-16T02:00:00+02:00", 1500, 1500}, {"2026-04-01T07:12:00Z", 30, 2970},
	} {
		before, after, err := usd.Amount(3000).Prorate(start, end, at(tt.at), HalfEven)
		if err != nil || before != usd.Amount(tt.before) || after != usd.Amount(tt.after) {
			t.Errorf("at %s: %v, %v, %v", tt.at, before, after, err)
		}
	}
	for _, tt := range [][3]time.Time{
		{end, start, start}, {start, start, start}, {start, end, start.Add(-1)}, {start, end, end.Add(1)}, {start, start.AddDate(300, 0, 0), end},
	} {
		_, _, err := usd.Amount(1).Prorate(tt[0], tt[1], tt[2], HalfEven)
		wantErr(t, "Prorate", err, ErrInvalid)
	}
	_, _, err := usd.Amount(1).Prorate(start, end, start, 0)
	wantErr(t, "no rounding", err, ErrInvalid)

	rng := newRNG()
	for range 20_000 {
		minor := randInt64(rng)
		whole := 1 + rng.Int64N(math.MaxInt64)>>rng.IntN(63)
		part := rng.Int64N(whole + min(1, math.MaxInt64-whole))
		r := allRoundings[rng.IntN(len(allRoundings))]
		s := time.Unix(rng.Int64N(1<<32), rng.Int64N(1e9))
		before, after, err := usd.Amount(minor).Prorate(s, s.Add(time.Duration(whole)), s.Add(time.Duration(part)), r)
		x := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(minor), big.NewInt(part)), big.NewInt(whole))
		checkRef(t, "Prorate", before, err, refRound(x, r))
		if sum, err := before.Add(after); err != nil || sum != usd.Amount(minor) {
			t.Fatalf("%v + %v = %v, %v; want %d", before, after, sum, err, minor)
		}
	}
}

func TestProrateDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	day := func(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 30, 0, 0, berlin) }
	for _, tt := range []struct {
		name           string
		start, end, at time.Time
		before, after  int64
	}{
		{"March has 31 days though an hour short", day(3, 1, 9), day(4, 1, 9), day(3, 11, 23), 1000, 2100},
		{"the time of day does not count", day(3, 1, 23), day(4, 1, 0), day(3, 11, 0), 1000, 2100},
		{"the day after the clocks change", day(3, 29, 0), day(3, 31, 0), day(3, 30, 0), 1550, 1550},
		{"first day", day(3, 1, 9), day(4, 1, 9), day(3, 1, 0), 0, 3100},
		{"last day", day(3, 1, 9), day(4, 1, 9), day(4, 1, 23), 3100, 0},
		// 22:30 UTC on March 10 is March 10 in Berlin, 23:30; an hour later is March 11.
		{"another location", day(3, 1, 9), day(4, 1, 9), time.Date(2026, 3, 10, 22, 30, 0, 0, time.UTC), 900, 2200},
		{"another location, next day", day(3, 1, 9), day(4, 1, 9), time.Date(2026, 3, 10, 23, 30, 0, 0, time.UTC), 1000, 2100},
		{"before 1970", time.Date(1969, 12, 31, 1, 0, 0, 0, time.UTC), time.Date(1970, 1, 2, 1, 0, 0, 0, time.UTC), time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC), 1550, 1550},
	} {
		before, after, err := usd.Amount(3100).ProrateDays(tt.start, tt.end, tt.at, HalfEven)
		if err != nil || before != usd.Amount(tt.before) || after != usd.Amount(tt.after) {
			t.Errorf("%s: %v, %v, %v", tt.name, before, after, err)
		}
	}
	for _, tt := range [][3]time.Time{
		{day(3, 1, 0), day(3, 1, 23), day(3, 1, 5)}, {day(4, 1, 0), day(3, 1, 0), day(3, 5, 0)},
		{day(3, 2, 0), day(4, 1, 0), day(3, 1, 23)}, {day(3, 1, 0), day(4, 1, 0), day(4, 2, 0)},
	} {
		_, _, err := usd.Amount(1).ProrateDays(tt[0], tt[1], tt[2], HalfEven)
		wantErr(t, "ProrateDays", err, ErrInvalid)
	}
}
