package service

import (
	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// skonto is the Skonto the customer took on an advance, split over its groups
// the way a payment is. Customers often may deduct a Skonto from each advance. A
// remainder invoice counts that part as settled: the customer earned it and does
// not pay it with the rest. It needs no tax correction of its own, because the
// tax of an advance follows the money that came in (adjustmentCorrections leaves
// advances out). The cents rounding leaves over go to the largest group.
func (a finalAdvance) skonto(adjustments []store.Payment) (finalGroups, decimal.Decimal) {
	amount := decimal.Zero
	for _, p := range adjustments {
		if p.InvoiceID != a.Doc.ID || p.Direction != "outgoing" || p.RevokedAt != "" || p.Method != model.PaymentDiscount {
			continue
		}
		if v, err := decimal.NewFromString(p.Amount); err == nil {
			amount = amount.Add(v)
		}
	}
	out := finalGroups{}
	if !amount.IsPositive() || !a.Doc.Gross.IsPositive() {
		return out, decimal.Zero
	}
	amount = decimal.Min(amount, a.Doc.Gross)
	share := amount.Div(a.Doc.Gross)
	sum := decimal.Zero
	for k, g := range a.Groups {
		out[k] = finalAmount{Basis: g.Basis.Mul(share).Round(2), Tax: g.Tax.Mul(share).Round(2)}
		sum = sum.Add(out[k].gross())
	}
	if rest := amount.Sub(sum); !rest.IsZero() {
		if k, ok := out.largest(); ok {
			v := out[k]
			v.Basis = v.Basis.Add(rest)
			out[k] = v
		}
	}
	return out, amount
}

// net is the net amount of all groups.
func (g finalGroups) net() decimal.Decimal {
	sum := decimal.Zero
	for _, v := range g {
		sum = sum.Add(v.Basis)
	}
	return sum
}
