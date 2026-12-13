package service

import (
	"sort"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// Skonto and write-offs settle the rest of an issued invoice without money
// (§ 17 Abs. 1 Satz 1 and Abs. 2 Nr. 1 UStG). They change nothing in the EÜR:
// what never arrives was never income. Only under Soll-Versteuerung the tax
// was already declared, so it is corrected in the period of the Skonto or of the
// write-off (§ 17 Abs. 1 Satz 8 UStG). Under Ist-Versteuerung only the margin
// of a Differenzbesteuerung group is corrected (see adjustmentCorrections);
// small businesses have nothing to correct.

const adjustmentZMMessage = "Eine Ausbuchung oder ein Skonto betrifft eine Lieferung oder Leistung an einen Kunden in einem anderen EU-Land. Die Voranmeldung korrigiert die App dafür nicht. Melde die Änderung in der Zusammenfassenden Meldung und in der Voranmeldung selbst."

// adjustmentCorrections turns the Skonto and write-off entries into
// corrections of the issued invoices, dated like the entry. Groups that follow
// the document (intra-community deliveries, § 13b services to other member
// states) are left out, see adjustmentsWithoutCorrection.
//
// Under Ist-Versteuerung the tax follows the payments, which carry the
// margin of a Differenzbesteuerung group in proportion to the price. Paid in
// full but for a Skonto or a write-off, that leaves more margin than the sale
// made; the entry then carries the rest of the correction for those groups
// alone (IstMargin), dated like the entry.
//
// Later changes of a purchase price that modules report (in.MarginChanges)
// change only the margin of their group, on their day, under Soll- and
// Ist-Versteuerung alike. Entries and changes of one invoice are taken in
// the order of their days: each starts from the margin the earlier ones left.
func adjustmentCorrections(in financeInput) []issuedTax {
	if in.SmallBusiness {
		return nil
	}
	ist := in.Settings.TaxBasis == "ist"
	issued := map[string]issuedTax{}
	for _, v := range in.Issued {
		issued[v.ID] = v
	}
	type event struct {
		date, id string
		payment  *store.Payment
		change   *marginChange
	}
	var events []event
	for i := range in.Overview.Adjustments {
		a := &in.Overview.Adjustments[i]
		events = append(events, event{date: a.Date, id: a.ID, payment: a})
	}
	changes, _ := readMarginChanges(in.MarginChanges)
	for i := range changes {
		c := &changes[i]
		events = append(events, event{date: c.Date, id: c.ID, change: c})
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].date != events[j].date {
			return events[i].date < events[j].date
		}
		return events[i].id < events[j].id
	})
	settled := map[string]decimal.Decimal{}
	cuts := map[string]map[string]decimal.Decimal{}
	withCut := func(invoice, line string, cut decimal.Decimal) map[string]decimal.Decimal {
		next := map[string]decimal.Decimal{}
		for k, v := range cuts[invoice] {
			next[k] = v
		}
		next[line] = next[line].Add(cut)
		return next
	}
	var out []issuedTax
	for _, ev := range events {
		if c := ev.change; c != nil {
			v, ok := issued[c.InvoiceID]
			if !ok || v.Problem != "" || v.Currency != "EUR" || v.Credit || v.Advance || v.Final != nil || !v.Gross.IsPositive() {
				continue
			}
			before, after := cuts[v.ID], withCut(v.ID, c.LineID, c.Cut)
			cuts[v.ID] = after
			price := settled[v.ID]
			corr := issuedTax{ID: c.ID, Number: c.Label + " zu " + v.Number, Partner: v.Partner, Currency: v.Currency,
				TaxDate: c.Date, IssueDate: c.Date, BuyerCountry: v.BuyerCountry, BuyerVATID: v.BuyerVATID, Treatment: v.Treatment,
				Correction: true, CorrectsID: v.ID, Reason: model.CorrectionChange, IstMargin: ist, MarginOnly: true}
			for _, t := range v.Rates {
				if !t.MarginKnown || t.marginAt == nil || v.documentDated(t) {
					continue
				}
				gross := t.Basis.Add(t.Amount)
				basis := t.Basis.Sub(gross.Mul(price).Div(v.Gross))
				base0, tax0 := t.marginAt(basis, before)
				base1, tax1 := t.marginAt(basis, after)
				base, tax := base1.Sub(base0), tax1.Sub(tax0)
				if base.IsZero() && tax.IsZero() {
					continue
				}
				// Only the margin changes: the price stays as invoiced.
				t.Basis, t.Amount, t.MarginBase, t.MarginTax = base.Add(tax), decimal.Zero, base, tax
				corr.Gross = corr.Gross.Add(t.Basis)
				corr.Rates = append(corr.Rates, t)
			}
			if len(corr.Rates) > 0 {
				out = append(out, corr)
			}
			continue
		}
		a := *ev.payment
		v, ok := issued[a.InvoiceID]
		amount, err := decimal.NewFromString(a.Amount)
		if a.RevokedAt != "" || !ok || err != nil || v.Problem != "" || v.Currency != "EUR" || v.Credit || v.Advance || !v.Gross.IsPositive() {
			continue
		}
		before := settled[v.ID]
		settled[v.ID] = before.Add(amount)
		share := amount.Div(v.Gross)
		label := "Skonto zu "
		if a.Method == model.PaymentWriteOff {
			label = "Ausbuchung zu "
		}
		c := issuedTax{ID: a.ID, Number: label + v.Number, Partner: v.Partner, Currency: v.Currency, Credit: true, Gross: amount.Neg(),
			TaxDate: a.Date, IssueDate: a.Date, BuyerCountry: v.BuyerCountry, BuyerVATID: v.BuyerVATID, Treatment: v.Treatment,
			Correction: true, CorrectsID: v.ID, Reason: model.CorrectionChange, IstMargin: ist, MarginOnly: ist}
		if ist {
			c.Gross = decimal.Zero
		}
		for _, t := range v.Rates {
			if v.documentDated(t) {
				continue
			}
			scale := func(d decimal.Decimal) decimal.Decimal { return d.Mul(share).Round(2).Neg() }
			marginBase, marginTax := scale(t.MarginBase), scale(t.MarginTax)
			if t.MarginKnown && t.marginAt != nil && v.Final == nil {
				// § 25a: the entry lowers the sale price of the group by its
				// share of the invoice, and the margin by all of it, item by
				// item and at most to zero (§ 25a Abs. 3, § 17 Abs. 1 UStG).
				gross := t.Basis.Add(t.Amount)
				cut := func(settled decimal.Decimal) decimal.Decimal { return t.Basis.Sub(gross.Mul(settled).Div(v.Gross)) }
				base0, tax0 := t.marginAt(cut(before), cuts[v.ID])
				base1, tax1 := t.marginAt(cut(before.Add(amount)), cuts[v.ID])
				exactBase, exactTax := base1.Sub(base0), tax1.Sub(tax0)
				if ist {
					// The payments took the margin down in proportion
					// (marginBase, marginTax); the entry adds what is left.
					exactBase, exactTax = exactBase.Sub(marginBase), exactTax.Sub(marginTax)
				}
				marginBase, marginTax = exactBase, exactTax
			} else if ist {
				continue
			}
			t.Basis, t.Amount = scale(t.Basis), scale(t.Amount)
			t.MarginBase, t.MarginTax = marginBase, marginTax
			if ist {
				// Only the margin changes: the rest of the price, the
				// purchase price, stays as the payments left it.
				t.Basis, t.Amount = marginBase.Add(marginTax), decimal.Zero
				if marginBase.IsZero() && marginTax.IsZero() {
					continue
				}
				c.Gross = c.Gross.Add(t.Basis)
			}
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

const receivedSkontoMessage = "Du hast Skonto auf eine Eingangsrechnung abgezogen, deren Vorsteuer die App nicht einfach nach dem Rechnungsdatum einrechnet: eine Anzahlung, ein von dir festgelegter Betrag oder ein Beleg, der die Rechnung ersetzt. Die Vorsteuer ist um den Anteil des Skontos zu kürzen (§ 17 Abs. 1 Satz 2 UStG). Das rechnet die App hier nicht aus."

// receivedSkonto is the correction of the Vorsteuer for a Skonto taken on a
// received invoice: the tax groups the invoice counted, scaled to the Skonto and
// reversed, dated like the Skonto (§ 17 Abs. 1 Satz 2 und 8 UStG). It counts
// under Soll- and Ist-Versteuerung alike, because the Vorsteuer follows the
// invoice, not the payment.
type receivedSkonto struct {
	Entry     taxforms.Entry
	Purchases []taxforms.Purchase
}

// receivedAdjustments lists the Skonto entries of received invoices in the
// period, and those it cannot correct, which are left to the user.
func receivedAdjustments(in financeInput) ([]receivedSkonto, []taxforms.Entry) {
	linked := map[string]bool{}
	for _, x := range in.Expenses {
		if x.ReceivedID != "" {
			linked[x.ReceivedID] = true
		}
	}
	received := map[string]model.ReceivedInvoice{}
	for _, v := range in.Received {
		received[v.ID] = v
	}
	var out []receivedSkonto
	var review []taxforms.Entry
	for _, a := range in.Overview.Adjustments {
		v, ok := received[a.InvoiceID]
		amount, err := decimal.NewFromString(a.Amount)
		if a.Direction != "incoming" || a.Method != model.PaymentDiscount || a.RevokedAt != "" || !ok || err != nil || !inPeriod(a.Date, in.From, in.To) ||
			v.Status == "misimport" || v.Inspection.IssueDate == "" {
			continue
		}
		t, parsed := in.ReceivedTax[v.ID]
		if t.Credit {
			continue
		}
		e := taxforms.Entry{Kind: "payment", ID: a.ID, Date: a.Date, Amount: a.Amount, Note: "Skonto",
			Label: "Skonto zu " + invoiceLabel(v.Inspection.InvoiceNumber, v.Inspection.SellerName)}
		var choice *model.InputTaxChoice
		if !in.SmallBusiness {
			choice = choiceOf(in.InputTaxChoices, v.ID)
		}
		counted := inputTaxFor(v, choice)
		if counted.Review != "" || counted.Excluded {
			continue // nothing of the invoice was counted
		}
		if linked[v.ID] || counted.OnPayment || counted.Fixed || (choice != nil && parsed && !taxGroupsMatch(t, counted.Tax)) {
			review = append(review, e)
			continue
		}
		payable, _ := decimal.NewFromString(v.Inspection.Totals.Gross)
		if counted.Remainder {
			payable, _ = decimal.NewFromString(v.Inspection.Totals.Due)
		}
		if !payable.IsPositive() {
			continue
		}
		share := decimal.Min(amount.Div(payable), decimal.NewFromInt(1))
		item := receivedSkonto{Entry: e}
		for _, p := range countedPurchases(v, t, parsed, counted, choice, in.SmallBusiness, e) {
			p.Net, p.Tax = p.Net.Mul(share).Round(2).Neg(), p.Tax.Mul(share).Round(2).Neg()
			item.Purchases = append(item.Purchases, p)
		}
		if len(item.Purchases) > 0 {
			out = append(out, item)
		}
	}
	return out, review
}
