package coin

import (
	"encoding/json"
	"math"
	"testing"
)

func BenchmarkAdd(b *testing.B) {
	x, y := usd.Amount(1999), usd.Amount(501)
	for b.Loop() {
		_, _ = x.Add(y)
	}
}

func BenchmarkScale(b *testing.B) {
	x, rate := usd.Amount(1999), MustRate("8.25%")
	for b.Loop() {
		_, _ = x.Scale(rate, HalfEven)
	}
}

func BenchmarkConvert(b *testing.B) {
	rate := MustRate("7.1234")
	b.Run("64-bit", func(b *testing.B) {
		x := usd.Amount(1999)
		for b.Loop() {
			_, _ = x.Convert(jpy, rate, HalfEven)
		}
	})
	b.Run("big", func(b *testing.B) {
		x := wei.Amount(math.MaxInt64)
		for b.Loop() {
			_, _ = x.Convert(jpy, rate, HalfEven)
		}
	})
}

func BenchmarkParse(b *testing.B) {
	for b.Loop() {
		_, _ = Parse("1234.56 USD")
	}
}

func BenchmarkString(b *testing.B) {
	x := usd.Amount(123456)
	for b.Loop() {
		_ = x.String()
	}
}

func BenchmarkParseRate(b *testing.B) {
	for b.Loop() {
		_, _ = ParseRate("8.25%")
	}
}

func BenchmarkAllocate(b *testing.B) {
	x := usd.Amount(100_000)
	b.Run("64-bit", func(b *testing.B) {
		for b.Loop() {
			_, _ = x.Allocate(3, 7, 11, 13, 17)
		}
	})
	b.Run("big", func(b *testing.B) {
		for b.Loop() {
			_, _ = x.Allocate(math.MaxInt64, math.MaxInt64, math.MaxInt64, 13, 17)
		}
	})
}

func BenchmarkUnmarshalJSON(b *testing.B) {
	data := []byte(`{"amount":"19.99","currency":"USD"}`)
	for b.Loop() {
		var x Amount
		_ = json.Unmarshal(data, &x)
	}
}
