package coin

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestLookup(t *testing.T) {
	for _, tt := range []struct {
		code, numeric string
		digits        int
	}{
		{"USD", "840", 2}, {"EUR", "978", 2}, {"CNY", "156", 2}, {"ALL", "008", 2}, {"JPY", "392", 0},
		{"KRW", "410", 0}, {"KWD", "414", 3}, {"BHD", "048", 3}, {"CLF", "990", 4}, {"UYW", "927", 4},
		{"AED", "784", 2}, {"ZWG", "924", 2}, {"CHE", "947", 2},
	} {
		c, err := Lookup(tt.code)
		if err != nil || c.Code() != tt.code || c.Numeric() != tt.numeric || c.Digits() != tt.digits || c.String() != tt.code {
			t.Errorf("Lookup(%s) = %v %s %d, %v", tt.code, c, c.Numeric(), c.Digits(), err)
		}
	}
	for _, code := range []string{"", "usd", "US", "USDX", "BGN", "HRK", "XAU", "XXX", "XTS", "XDR", "PTS", " USD", strings.Repeat("A", 1000)} {
		c, err := Lookup(code)
		wantErr(t, "Lookup "+clip(code), err, ErrCurrency)
		if c != (Currency{}) || len(err.Error()) > 150 {
			t.Errorf("Lookup(%s) = %v, %v", clip(code), c, err)
		}
	}
	mustPanic(t, func() { MustLookup("XAU") })
}

func TestTable(t *testing.T) {
	if !slices.IsSortedFunc(iso[:], func(a, b isoCurrency) int { return strings.Compare(a.code, b.code) }) {
		t.Error("table is not sorted")
	}
	numerics := map[uint16]bool{}
	var without []string
	for _, e := range iso {
		if len(e.code) != 3 || !validCode(e.code) || e.numeric == 0 || e.numeric > 999 || numerics[e.numeric] {
			t.Errorf("bad entry %v", e)
		}
		numerics[e.numeric] = true
		if e.digits == none {
			without = append(without, e.code)
		}
	}
	want := "XAG XAU XBA XBB XBC XBD XDR XPD XPT XSU XTS XUA XXX"
	if got := strings.Join(without, " "); got != want {
		t.Errorf("without minor unit: %s", got)
	}
	n := 0
	for c := range All() {
		if got, err := Lookup(c.Code()); err != nil || got != c {
			t.Errorf("Lookup(%s) = %v, %v", c, got, err)
		}
		n++
	}
	if n != len(iso)-len(without) {
		t.Errorf("All yields %d currencies", n)
	}
	for range All() {
		break
	}
}

// TestPublishedList compares the table with SIX's list-one.xml, which make
// iso downloads.
func TestPublishedList(t *testing.T) {
	path := os.Getenv("COIN_ISO_LIST")
	if path == "" {
		t.Skip("COIN_ISO_LIST is not set; run make iso")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Published string `xml:"Pblshd,attr"`
		Entries   []struct {
			Code    string `xml:"Ccy"`
			Numeric uint16 `xml:"CcyNbr"`
			Units   string `xml:"CcyMnrUnts"`
		} `xml:"CcyTbl>CcyNtry"`
	}
	if err := xml.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	published := map[string]isoCurrency{}
	for _, e := range list.Entries {
		if e.Code == "" {
			continue // a territory without a currency of its own
		}
		digits := int8(none)
		if e.Units != "N.A." {
			if _, err := fmt.Sscan(e.Units, &digits); err != nil {
				t.Fatalf("%s: minor units %q", e.Code, e.Units)
			}
		}
		published[e.Code] = isoCurrency{e.Code, e.Numeric, digits}
	}
	for _, e := range iso {
		if p, ok := published[e.code]; !ok {
			t.Errorf("%s is no longer on the list", e.code)
		} else if p != e {
			t.Errorf("%s is now %v, was %v", e.code, p, e)
		}
		delete(published, e.code)
	}
	for _, p := range published {
		t.Errorf("%v is new", p)
	}
	if list.Published != ISO4217Published {
		t.Errorf("list published on %s, table is from %s", list.Published, ISO4217Published)
	}
	t.Logf("%d codes agree with the list published on %s", len(iso), list.Published)
}

func TestNewCurrency(t *testing.T) {
	for _, tt := range []struct {
		code    string
		digits  int
		numeric string
	}{
		{"CREDITS", 0, ""}, {"PTS", 2, ""}, {"A", 18, ""}, {"GPU_HOURS_2", 6, ""}, {"ABCDEFGHIJKLMNOP", 1, ""},
		{"XAU", 4, "959"}, {"BGN", 2, ""}, {"USD", 2, "840"},
	} {
		c, err := NewCurrency(tt.code, tt.digits)
		if err != nil || c.Code() != tt.code || c.Digits() != tt.digits || c.Numeric() != tt.numeric {
			t.Errorf("NewCurrency(%s, %d) = %v, %v", tt.code, tt.digits, c, err)
		}
	}
	if MustCurrency("USD", 2) != usd {
		t.Error("NewCurrency(USD, 2) is not Lookup(USD)")
	}
	for _, tt := range []struct {
		code   string
		digits int
	}{
		{"", 2}, {"credits", 2}, {"1UP", 2}, {"_A", 2}, {"A-B", 2}, {"A B", 2}, {"É", 2}, {"ABCDEFGHIJKLMNOPQ", 2},
		{"PTS", -1}, {"PTS", 19}, {"PTS", 258}, {"USD", 3}, {"JPY", 2},
	} {
		_, err := NewCurrency(tt.code, tt.digits)
		wantErr(t, fmt.Sprintf("NewCurrency(%q, %d)", tt.code, tt.digits), err, ErrCurrency)
	}
	mustPanic(t, func() { MustCurrency("JPY", 2) })
}

func TestSet(t *testing.T) {
	set := Set{pts, wei, pts, {}}
	for code, want := range map[string]Currency{"PTS": pts, "ETH": wei, "USD": usd} {
		if got, err := set.Lookup(code); err != nil || got != want {
			t.Errorf("Lookup(%s) = %v, %v", code, got, err)
		}
	}
	for _, code := range []string{"", "NOPE", "XAU"} {
		_, err := set.Lookup(code)
		wantErr(t, "Lookup "+code, err, ErrCurrency)
	}
	_, err := Set{pts, MustCurrency("PTS", 0)}.Lookup("PTS")
	wantErr(t, "two of a code", err, ErrCurrency)

	if a, err := set.New(1250, "PTS"); err != nil || a != pts.Amount(1250) {
		t.Errorf("New = %v, %v", a, err)
	}
	if a, err := set.Parse("12.5 PTS"); err != nil || a != pts.Amount(1250) {
		t.Errorf("Parse = %v, %v", a, err)
	}
	_, err = set.New(1, "NOPE")
	wantErr(t, "New", err, ErrCurrency)
	_, err = Parse("12.50 PTS")
	wantErr(t, "Parse without the set", err, ErrCurrency)
}

func TestCurrencyEncoding(t *testing.T) {
	type row struct{ C Currency }
	for _, c := range []Currency{usd, {}} {
		data, err := json.Marshal(row{c})
		if err != nil {
			t.Fatal(err)
		}
		got := row{eur}
		if err := json.Unmarshal(data, &got); err != nil || got.C != c {
			t.Errorf("%s decodes to %v, %v", data, got.C, err)
		}
		v, err := c.Value()
		if err != nil {
			t.Fatal(err)
		}
		scanned := eur
		if err := scanned.Scan(v); err != nil || scanned != c {
			t.Errorf("Scan(%v) = %v, %v", v, scanned, err)
		}
	}
	c := pts
	if err := c.Scan([]byte("PTS")); err != nil || c != pts {
		t.Errorf("Scan into its own currency = %v, %v", c, err)
	}
	wantErr(t, "unknown", c.Scan("NOPE"), ErrCurrency)
	wantErr(t, "number", c.Scan(int64(840)), ErrInvalid)
	if c != pts {
		t.Errorf("failed Scan changed the currency to %v", c)
	}
}
