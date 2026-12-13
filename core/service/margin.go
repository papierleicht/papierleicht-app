package service

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/engine"
	"papierleicht.de/core/model"
)

// marginRate is the rate of the Differenzbesteuerung: always the standard
// rate, also for art and collectibles (§ 25a Abs. 5 Satz 1 UStG).
var marginRate = decimal.NewFromInt(19)

// marginTreatmentCodes maps the tax treatments of the Differenzbesteuerung to
// the VATEX code of their tax group.
var marginTreatmentCodes = map[string]string{"margin-goods": "VATEX-EU-F", "margin-art": "VATEX-EU-I", "margin-collectibles": "VATEX-EU-J"}

// Margin is the taxable margin of a sale under the Differenzbesteuerung
// (§ 25a UStG): the Umsatzsteuer is contained in it, Base plus Tax make
// Margin. Amounts are in euro, rounded to cents.
type Margin struct {
	Margin, Base, Tax decimal.Decimal
}

// itemMargin is the margin of one item before rounding: its sale price minus
// its purchase price (Einzeldifferenz, § 25a Abs. 3 UStG). A loss counts as
// zero; a returned item (negative sale) takes back at most its margin.
func itemMargin(sale, purchase decimal.Decimal) decimal.Decimal {
	return clampMargin(sale.Sub(purchase), sale.IsNegative())
}

func clampMargin(m decimal.Decimal, returned bool) decimal.Decimal {
	if returned {
		return decimal.Min(m, decimal.Zero)
	}
	return decimal.Max(m, decimal.Zero)
}

// splitMargin rounds a margin to cents and takes the tax out of it:
// base = margin / 1.19.
func splitMargin(m decimal.Decimal) Margin {
	m = m.Round(2)
	hundred := decimal.NewFromInt(100)
	base := m.Mul(hundred).Div(hundred.Add(marginRate)).Round(2)
	return Margin{Margin: m, Base: base, Tax: m.Sub(base)}
}

// SaleMargin is the margin of one item sold for sale and bought for
// purchase, both in euro, computed and rounded as for an issued invoice with
// this one item.
func SaleMargin(sale, purchase decimal.Decimal) Margin {
	return splitMargin(itemMargin(sale, purchase))
}

// LineMargin is the margin of one position of a draft under the
// Differenzbesteuerung.
type LineMargin struct {
	LineID string
	// Code is the VATEX code of the position's tax group.
	Code string
	// Sale is the position's amount after its share of the document's
	// allowances and charges; Purchase is quantity times purchase price.
	Sale, Purchase decimal.Decimal
	Margin
	// Known is false while the position has no valid purchase price; its
	// margin is zero then, and so is its group's.
	Known bool
}

// marginLines computes the positions of one Differenzbesteuerung tax group
// of a draft and the group's margin. basis is the group's amount in the
// invoice, as the document states it; it spreads document-level allowances
// and charges over the items. code is the group's VATEX code; an empty one
// takes every margin item. ok is false while an item of the group has no
// purchase price.
func marginLines(d model.InvoiceDraft, code string, basis decimal.Decimal) (lines []LineMargin, group Margin, ok bool) {
	return marginLinesWith(d, code, basis, nil)
}

// marginLinesWith is marginLines with the purchase price of some positions
// lowered afterwards: cuts holds, by line ID, how much the purchase price of
// the whole position fell (negative: rose). It never falls below zero.
func marginLinesWith(d model.InvoiceDraft, code string, basis decimal.Decimal, cuts map[string]decimal.Decimal) (lines []LineMargin, group Margin, ok bool) {
	total := decimal.Zero
	known := true
	for _, l := range d.Lines {
		treatment := d.TaxTreatment
		if treatment == "mixed" {
			treatment = l.TaxTreatment
		}
		c, margin := marginTreatmentCodes[treatment]
		if !margin || (code != "" && c != code) {
			continue
		}
		line := LineMargin{LineID: l.ID, Code: c}
		purchase, valid := parsePurchasePrice(l.PurchasePrice)
		// Drafts keep the decimal comma the user typed, as the engine reads it.
		qty, err1 := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(l.Quantity), ",", "."))
		price, err2 := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(l.UnitPrice), ",", "."))
		if err1 == nil && err2 == nil {
			line.Sale = qty.Mul(price)
			total = total.Add(line.Sale)
			line.Purchase = qty.Mul(purchase)
			if cut, ok := cuts[l.ID]; ok && line.Purchase.IsPositive() {
				line.Purchase = decimal.Max(line.Purchase.Sub(cut), decimal.Zero)
			}
		}
		line.Known = valid && err1 == nil && err2 == nil
		known = known && line.Known
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil, Margin{}, false
	}
	factor := decimal.NewFromInt(1)
	if !total.IsZero() {
		factor = basis.Div(total)
	}
	sum := decimal.Zero
	for i := range lines {
		returned := lines[i].Sale.IsNegative()
		sale := lines[i].Sale.Mul(factor)
		lines[i].Sale = sale.Round(2)
		if !lines[i].Known {
			continue
		}
		m := clampMargin(sale.Sub(lines[i].Purchase), returned)
		sum = sum.Add(m)
		lines[i].Margin = splitMargin(m)
	}
	if !known {
		return lines, Margin{}, false
	}
	return lines, splitMargin(sum), true
}

// MarginsAt computes the positions of one Differenzbesteuerung tax group of
// a draft and the group's margin as if the group came to basis instead of
// what the invoice states: after a Skonto or a write-off lowered the price.
// code and ok as in marginLines.
func MarginsAt(d model.InvoiceDraft, code string, basis decimal.Decimal) ([]LineMargin, Margin, bool) {
	return marginLines(d, code, basis)
}

// draftMargin computes the taxable margin of one Differenzbesteuerung tax
// group of an invoice: per item the sale price minus the purchase price, a
// negative margin counting as zero (see marginLines). The Umsatzsteuer is
// contained in the margin: base = margin / 1.19.
func draftMargin(d model.InvoiceDraft, code string, basis decimal.Decimal) (base, tax decimal.Decimal, ok bool) {
	return draftMarginWith(d, code, basis, nil)
}

// draftMarginWith is draftMargin with later changes of purchase prices, see
// marginLinesWith.
func draftMarginWith(d model.InvoiceDraft, code string, basis decimal.Decimal, cuts map[string]decimal.Decimal) (base, tax decimal.Decimal, ok bool) {
	_, group, ok := marginLinesWith(d, code, basis, cuts)
	if !ok {
		return decimal.Zero, decimal.Zero, false
	}
	return group.Base, group.Tax, true
}

// DraftMargins computes the margin of each Differenzbesteuerung position of
// a draft and of each of its tax groups (by VATEX code), the way the issued
// invoice enters the finances, the Voranmeldung and the DATEV export. Only
// the groups are rounded as a whole, as the tax is: the rounded positions of
// a group can differ from it by a cent. A group whose positions lack a
// purchase price is missing from groups, and so is an exempt group in which
// several kinds of the Differenzbesteuerung meet: the invoice names no single
// code for it, and the finances cannot tell its margin either. An error
// means the draft cannot be built into an invoice yet.
func DraftMargins(d model.InvoiceDraft, c model.Company) ([]LineMargin, map[string]Margin, error) {
	if d.Number == "" {
		d.Number = "PREVIEW"
	}
	inv, err := engine.New().Build(d, c)
	if err != nil {
		return nil, nil, err
	}
	var lines []LineMargin
	groups := map[string]Margin{}
	for _, t := range inv.TradeTaxes {
		// The finances and DATEV take a group the same way.
		if t.CategoryCode != "E" || !marginCodes[t.ExemptionReasonCode] && !strings.HasPrefix(d.TaxTreatment, "margin-") {
			continue
		}
		items, group, ok := marginLines(d, t.ExemptionReasonCode, t.BasisAmount)
		lines = append(lines, items...)
		if ok {
			groups[t.ExemptionReasonCode] = group
		}
	}
	return lines, groups, nil
}

// parsePurchasePrice reads a purchase price; German decimal commas are fine.
// An empty or negative price is not a price.
func parsePurchasePrice(s string) (decimal.Decimal, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, false
	}
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	}
	v, err := decimal.NewFromString(s)
	if err != nil || v.IsNegative() {
		return decimal.Zero, false
	}
	return v, true
}

// reductionAdvice hints at the positions of a credit note under the
// Differenzbesteuerung that lower the price of the invoice they correct but
// still carry a purchase price. The correction copies the invoice with its
// purchase prices, which is right for goods that come back: the credit note
// then takes their margin back. For a mere price reduction it is not: the
// margin of the position is its lower price minus the full purchase price,
// so the credit note takes back no margin or too little, and the tax on the
// margin stays too high. With a purchase price of 0 the margin goes down by
// the amount of the credit note. Like every advice it never blocks.
func (s *InvoiceService) reductionAdvice(d model.InvoiceDraft) []model.ValidationIssue {
	if d.Kind != "credit-note" || d.CorrectsInvoiceID == "" {
		return nil
	}
	original, err := s.store.Invoice(d.CorrectsInvoiceID)
	if err != nil {
		return nil
	}
	before := map[string]decimal.Decimal{}
	for _, l := range original.Lines {
		if price, err := draftNumber(l.UnitPrice); err == nil {
			before[l.ID] = price
		}
	}
	var issues []model.ValidationIssue
	for i, l := range d.Lines {
		treatment := d.TaxTreatment
		if treatment == "mixed" {
			treatment = l.TaxTreatment
		}
		if _, margin := marginTreatmentCodes[treatment]; !margin {
			continue
		}
		purchase, valid := parsePurchasePrice(l.PurchasePrice)
		price, err := draftNumber(l.UnitPrice)
		invoiced, known := before[l.ID]
		if !valid || !purchase.IsPositive() || err != nil || !known || !price.LessThan(invoiced) {
			continue
		}
		name := strings.TrimSpace(l.Name)
		if utf8.RuneCountInString(name) > 40 {
			name = string([]rune(name)[:40]) + "…"
		}
		issues = append(issues, model.ValidationIssue{
			Stage: "advice", RuleID: "APP-MARGIN-REDUCTION", Severity: "information", Field: fmt.Sprintf("lines.%d.purchasePrice", i),
			Message: fmt.Sprintf("Position %d („%s“): Der Preis ist niedriger als in der Rechnung, und in der Position steht noch ein Einkaufspreis. So nimmt die Gutschrift keine oder zu wenig Marge zurück. Mindert sie nur den Preis, trage als Einkaufspreis 0 ein. Dann sinkt die Marge um den Betrag der Gutschrift.", i+1, name),
		})
	}
	return issues
}

// draftNumber reads a quantity or price of a draft, which keeps the decimal
// comma the user typed.
func draftNumber(s string) (decimal.Decimal, error) {
	return decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(s), ",", "."))
}
