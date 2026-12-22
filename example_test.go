package coin_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/luminyra/coin"
)

func Example() {
	price, err := coin.New(1999, "USD") // as stored: 1999 cents
	if err != nil {
		log.Fatal(err)
	}
	subtotal, err := price.Mul(3)
	if err != nil {
		log.Fatal(err)
	}
	bill, err := subtotal.AddTax(coin.MustRate("8.25%"), coin.HalfAwayFromZero)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(bill.Net, "+", bill.Tax, "=", bill.Gross)

	shares, err := bill.Gross.Split(2)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(shares[0], "and", shares[1])
	fmt.Println(shares[0].Minor(), shares[0].Currency().Code())
	// Output:
	// 59.97 USD + 4.95 USD = 64.92 USD
	// 32.46 USD and 32.46 USD
	// 3246 USD
}

func ExampleAmount_Add() {
	var total coin.Amount // the zero Amount adds to any currency
	usd, eur := coin.MustLookup("USD"), coin.MustLookup("EUR")
	for _, a := range []coin.Amount{usd.Amount(1999), usd.Amount(501), eur.Amount(100)} {
		sum, err := total.Add(a)
		if errors.Is(err, coin.ErrMismatch) {
			fmt.Println(err)
			continue
		}
		total = sum
	}
	fmt.Println(total)
	// Output:
	// coin: currency mismatch: "USD" and "EUR"
	// 25.00 USD
}

func ExampleCurrency_Parse() {
	usd, jpy := coin.MustLookup("USD"), coin.MustLookup("JPY")
	a, _ := usd.Parse("19.9")
	fmt.Println(a, a.Minor())
	b, _ := jpy.Parse("1500")
	fmt.Println(b, b.Minor())

	_, err := usd.Parse("19.995")
	fmt.Println(err)
	c, _ := usd.ParseRound("19.995", coin.HalfEven)
	fmt.Println(c)
	// Output:
	// 19.90 USD 1990
	// 1500 JPY 1500
	// coin: too many decimal places: "19.995" has more than the 2 of USD
	// 20.00 USD
}

func ExampleAmount_Scale() {
	usd := coin.MustLookup("USD")
	discount, _ := usd.Amount(4550).Scale(coin.MustRate("15%"), coin.HalfEven) // 6.825
	fmt.Println(discount)
	discount, _ = usd.Amount(4550).Scale(coin.MustRate("15%"), coin.HalfAwayFromZero)
	fmt.Println(discount)
	// Output:
	// 6.82 USD
	// 6.83 USD
}

func ExampleAmount_Allocate() {
	usd := coin.MustLookup("USD")
	parts, _ := usd.Amount(10_000).Allocate(1, 1, 1)
	fmt.Println(parts)
	parts, _ = usd.Amount(-10_000).Allocate(1, 1, 1)
	fmt.Println(parts)
	parts, _ = usd.Amount(5).Allocate(70, 0, 30) // 3.5, 0 and 1.5 cents
	fmt.Println(parts)
	// Output:
	// [33.34 USD 33.33 USD 33.33 USD]
	// [-33.34 USD -33.33 USD -33.33 USD]
	// [0.04 USD 0.00 USD 0.01 USD]
}

func ExampleAmount_Prorate() {
	plan := coin.MustLookup("USD").Amount(3000)
	start := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)
	canceled := time.Date(2026, 4, 11, 18, 0, 0, 0, time.UTC)

	used, unused, _ := plan.Prorate(start, end, canceled, coin.HalfEven)
	fmt.Println(used, "+", unused)
	used, unused, _ = plan.ProrateDays(start, end, canceled, coin.HalfEven)
	fmt.Println(used, "+", unused)
	// Output:
	// 10.75 USD + 19.25 USD
	// 10.00 USD + 20.00 USD
}

func ExampleAmount_ExtractTax() {
	price := coin.MustLookup("EUR").Amount(9999) // VAT included
	t, _ := price.ExtractTax(coin.MustRate("19%"), coin.HalfAwayFromZero)
	fmt.Println(t.Net, "+", t.Tax, "=", t.Gross)
	// Output:
	// 84.03 EUR + 15.96 EUR = 99.99 EUR
}

func ExampleAmount_Convert() {
	usd, jpy, kwd := coin.MustLookup("USD"), coin.MustLookup("JPY"), coin.MustLookup("KWD")
	rate := coin.MustRate("156.42") // yen for a dollar
	yen, _ := usd.Amount(1999).Convert(jpy, rate, coin.HalfEven)
	fmt.Println(yen)

	back, _ := rate.Inverse() // exact, 50/7821
	dollars, _ := yen.Convert(usd, back, coin.HalfEven)
	fmt.Println(dollars)

	dinars, _ := usd.Amount(1999).Convert(kwd, coin.MustRate("0.3071"), coin.HalfEven)
	fmt.Println(dinars)
	// Output:
	// 3127 JPY
	// 19.99 USD
	// 6.139 KWD
}

func ExampleRate() {
	a, _ := coin.ParseRate("8.25%")
	b, _ := coin.ParseRate("0.0825")
	c, _ := coin.NewRate(825, 10_000) // 825 basis points
	fmt.Println(a, a == b, b == c)

	third, _ := coin.NewRate(1, 3)
	fmt.Println(third)
	// Output:
	// 0.0825 true true
	// 1/3
}

func ExampleSet() {
	currencies := coin.Set{coin.MustCurrency("CREDITS", 2)}

	// A row from a ledger: an int64 and a code.
	a, _ := currencies.New(1250, "CREDITS")
	fmt.Println(a)
	b, _ := currencies.New(1250, "KWD")
	fmt.Println(b)
	_, err := currencies.New(1250, "POINTS")
	fmt.Println(err)
	// Output:
	// 12.50 CREDITS
	// 1.250 KWD
	// coin: invalid currency: unknown code "POINTS"
}

func ExampleAmount_MarshalJSON() {
	type order struct {
		Total coin.Amount `json:"total"`
	}
	data, _ := json.Marshal(order{Total: coin.MustLookup("USD").Amount(1999)})
	fmt.Println(string(data))

	var o order
	fmt.Println(json.Unmarshal(data, &o), o.Total.Minor())
	err := json.Unmarshal([]byte(`{"total":{"amount":1999,"currency":"USD"}}`), &o)
	fmt.Println(errors.Is(err, coin.ErrSyntax))
	// Output:
	// {"total":{"amount":"19.99","currency":"USD"}}
	// <nil> 1999
	// true
}

func ExampleAmount_UnmarshalJSON_ownCurrency() {
	// The receiver tells how many decimal places CREDITS have.
	a := coin.MustCurrency("CREDITS", 2).Amount(0)
	err := json.Unmarshal([]byte(`{"amount":"12.5","currency":"CREDITS"}`), &a)
	fmt.Println(a, a.Minor(), err)
	// Output:
	// 12.50 CREDITS 1250 <nil>
}
