package service

import (
	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// Skonto and write-offs settle the rest of an issued invoice without money
// (§ 17 Abs. 1 Satz 1 and Abs. 2 Nr. 1 UStG). They change nothing in the EÜR:
// what never arrives was never income. Only under Soll-Versteuerung the tax
// was already declared, so it is corrected in the period of the Skonto or of the
// write-off (§ 17 Abs. 1 Satz 8 UStG). Under Ist-Versteuerung and for small
// businesses there is nothing to correct.

const adjustmentZMMessage = "Eine Ausbuchung oder ein Skonto betrifft eine Lieferung oder Leistung an einen Kunden in einem anderen EU-Land. Die Voranmeldung korrigiert die App dafür nicht. Melde die Änderung in der Zusammenfassenden Meldung und in der Voranmeldung selbst."

// adjustmentCorrections turns the Skonto and write-off entries into
// corrections of the issued invoices, dated like the entry. Groups that follow
// the document (intra-community deliveries, § 13b services to other member
// states) are left out, see adjustmentsWithoutCorrection.
func adjustmentCorrections(in financeInput) []issuedTax {
	if in.SmallBusiness || in.Settings.TaxBasis == "ist" {
		return nil
	}
	issued := map[string]issuedTax{}
	for _, v := range in.Issued {
		issued[v.ID] = v
	}
	var out []issuedTax
	for _, a := range in.Overview.Adjustments {
		v, ok := issued[a.InvoiceID]
		amount, err := decimal.NewFromString(a.Amount)
		if a.RevokedAt != "" || !ok || err != nil || v.Problem != "" || v.Currency != "EUR" || v.Credit || v.Advance || !v.Gross.IsPositive() {
			continue
		}
		share := amount.Div(v.Gross)
		label := "Skonto zu "
		if a.Method == model.PaymentWriteOff {
			label = "Ausbuchung zu "
		}
		c := issuedTax{ID: a.ID, Number: label + v.Number, Partner: v.Partner, Currency: v.Currency, Credit: true, Gross: amount.Neg(),
			TaxDate: a.Date, IssueDate: a.Date, BuyerCountry: v.BuyerCountry, BuyerVATID: v.BuyerVATID, Treatment: v.Treatment,
			Correction: true, CorrectsID: v.ID, Reason: model.CorrectionChange}
		for _, t := range v.Rates {
			if v.documentDated(t) {
				continue
			}
			scale := func(d decimal.Decimal) decimal.Decimal { return d.Mul(share).Round(2).Neg() }
			t.Basis, t.Amount = scale(t.Basis), scale(t.Amount)
			t.MarginBase, t.MarginTax = scale(t.MarginBase), scale(t.MarginTax)
			c.Rates = append(c.Rates, t)
		}
		if len(c.Rates) > 0 {
			out = append(out, c)
		}
	}
	return out
}

// adjustmentsWithoutCorrection lists the Skonto and write-off entries that
// touch a group following the document, which the app leaves to the user.
func adjustmentsWithoutCorrection(in financeInput) []FinanceEntry {
	if in.SmallBusiness || in.Settings.TaxBasis == "ist" {
		return nil
	}
	issued := map[string]issuedTax{}
	for _, v := range in.Issued {
		issued[v.ID] = v
	}
	var out []FinanceEntry
	for _, a := range in.Overview.Adjustments {
		v, ok := issued[a.InvoiceID]
		if a.RevokedAt != "" || !ok || v.Problem != "" || !inPeriod(a.Date, in.From, in.To) {
			continue
		}
		for _, t := range v.Rates {
			if v.documentDated(t) {
				out = append(out, FinanceEntry{Kind: "invoice", ID: v.ID, Date: a.Date, Label: invoiceLabel(v.Number, v.Partner), Amount: a.Amount})
				break
			}
		}
	}
	return out
}
