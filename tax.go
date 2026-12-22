package coin

// Taxed is an amount with its tax. Net plus Tax is always Gross.
type Taxed struct {
	// Net is the amount without tax.
	Net Amount `json:"net"`
	// Tax is the tax.
	Tax Amount `json:"tax"`
	// Gross is the amount with tax.
	Gross Amount `json:"gross"`
}

// AddTax returns the tax on an amount that does not include it: a is the
// net amount, the tax is a × rate, rounded, and the gross amount their sum.
// It returns [ErrInvalid] for a negative rate; zero is a valid one.
func (a Amount) AddTax(rate Rate, r Rounding) (Taxed, error) {
	if rate.num < 0 {
		return Taxed{}, fail(ErrInvalid, "tax rate %s is negative", rate)
	}
	tax, err := a.Scale(rate, r)
	if err != nil {
		return Taxed{}, err
	}
	gross, err := a.Add(tax)
	if err != nil {
		return Taxed{}, err
	}
	return Taxed{Net: a, Tax: tax, Gross: gross}, nil
}

// ExtractTax returns the tax in an amount that includes it: a is the gross
// amount, the tax is a × rate ÷ (1 + rate), rounded, and the net amount the
// rest. It returns [ErrInvalid] for a negative rate; zero is a valid one.
//
// It undoes [Amount.AddTax]: with the same rate and rounding, the gross
// amount gives back the net amount and the tax it was made from.
func (a Amount) ExtractTax(rate Rate, r Rounding) (Taxed, error) {
	if rate.num < 0 {
		return Taxed{}, fail(ErrInvalid, "tax rate %s is negative", rate)
	}
	v, err := mulDiv(a.minor, rate.num, uint64(rate.num)+rate.denominator(), 0, r)
	if err != nil {
		return Taxed{}, err
	}
	// v lies between zero and a, so the difference cannot overflow.
	return Taxed{Net: a.currency.Amount(a.minor - v), Tax: a.currency.Amount(v), Gross: a}, nil
}
