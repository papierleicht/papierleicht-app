package taxforms

import "github.com/shopspring/decimal"

// TradeTaxAllowance is the Freibetrag of a natural person or partnership
// (§ 11 Abs. 1 Satz 3 Nr. 1 GewStG).
var TradeTaxAllowance = decimal.NewFromInt(24500)

// TradeTaxEstimate is the Gewerbesteuer on a profit.
type TradeTaxEstimate struct {
	// Base is the Gewerbeertrag after rounding and the Freibetrag, Measure
	// the Steuermessbetrag and Tax the Gewerbesteuer at the municipality's rate.
	Base, Measure, Tax decimal.Decimal
}

// EstimateTradeTax computes the Gewerbesteuer of a sole trader from the
// profit, taken as the Gewerbeertrag: rounded down to full 100 €, less the
// Freibetrag, times the Steuermesszahl of 3.5 % (§ 11 GewStG), the result
// rounded down to full euros (R 14.1 Satz 3 GewStR), times the Hebesatz in
// percent (§ 16 GewStG). Hinzurechnungen and Kürzungen (§§ 8, 9 GewStG) and a
// loss carried forward are not part of it.
func EstimateTradeTax(profit, rate decimal.Decimal) TradeTaxEstimate {
	hundred := decimal.NewFromInt(100)
	base := decimal.Max(profit.Div(hundred).Floor().Mul(hundred).Sub(TradeTaxAllowance), decimal.Zero)
	measure := base.Mul(dec("0.035")).Floor()
	return TradeTaxEstimate{Base: base, Measure: measure, Tax: measure.Mul(rate).Div(hundred).Round(2)}
}
