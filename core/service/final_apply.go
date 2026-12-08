package service

import (
	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// issuedFinal is what a final or remainder invoice adds to issuedTax.
type issuedFinal struct {
	// Soll holds the tax groups that count with the supply under
	// Soll-Versteuerung: the whole supply less what the advances paid up to then.
	Soll []taxRate
}

// sollRates are the tax groups the invoice counts with its supply. For a final
// or remainder invoice that is less than Rates, which holds what payments divide.
func (v issuedTax) sollRates() []taxRate {
	if v.Final != nil {
		return v.Final.Soll
	}
	return v.Rates
}

func groupsOf(rates []taxRate) finalGroups {
	out := finalGroups{}
	for _, r := range rates {
		k := finalKeyOf(r)
		out[k] = out[k].add(finalAmount{Basis: r.Basis, Tax: r.Amount})
	}
	return out
}

func groupsOfModel(list []model.FinalGroup) finalGroups {
	out := finalGroups{}
	for _, g := range list {
		basis, _ := decimal.NewFromString(g.Basis)
		tax, _ := decimal.NewFromString(g.Tax)
		k := finalKey{g.Category, g.Rate}
		out[k] = out[k].add(finalAmount{Basis: basis, Tax: tax})
	}
	return out
}

// ratesOf turns groups back into tax groups, keeping the reason code of the group
// of the document they came from.
func ratesOf(g finalGroups, base []taxRate) []taxRate {
	out := []taxRate{}
	for _, k := range g.keys() {
		a := g[k]
		if a.Basis.IsZero() && a.Tax.IsZero() {
			continue
		}
		percent, _ := decimal.NewFromString(k.Rate)
		t := taxRate{Category: k.Category, Percent: percent, Basis: a.Basis, Amount: a.Tax}
		for _, b := range base {
			if finalKeyOf(b) == k {
				t.ReasonCode = b.ReasonCode
			}
		}
		out = append(out, t)
	}
	return out
}

// applyFinalBilling prepares the final and remainder invoices among the issued
// documents for every evaluation at once, so none counts the advances twice.
// Afterwards Rates and Gross of such an invoice are what the payments on it
// divide (under Ist-Versteuerung and for the Einnahmenüberschussrechnung), Final
// holds what counts with the supply (Soll-Versteuerung), and the advances it took
// over know the day from which their payments count with it. See final_tax.go.
//
// An invoice that credit notes took back in full is left as it is: it counts
// what it states, its credit notes take that back, and the advances count on
// their own again.
func applyFinalBilling(issued []issuedTax, payments []store.Payment) {
	byID := map[string]int{}
	for i, v := range issued {
		byID[v.ID] = i
	}
	for i := range issued {
		v := &issued[i]
		if v.Billing == nil || v.Cancelled != "" || v.Problem != "" || v.Currency != "EUR" {
			continue
		}
		in := finalInput{
			Remainder: v.Billing.Mode == model.FinalModeRemainder,
			Supplied:  v.TaxDate, Issued: v.IssueDate,
			Own: groupsOf(v.Rates), Payments: payments, Snapshot: map[string]finalGroups{},
		}
		for _, a := range v.Billing.Advances {
			j, ok := byID[a.InvoiceID]
			if !ok || issued[j].Problem != "" {
				continue
			}
			advance := issued[j]
			in.Advances = append(in.Advances, finalAdvance{Doc: advance.advance(), Groups: groupsOf(advance.Rates)})
			in.Snapshot[a.InvoiceID] = groupsOfModel(a.Groups)
			issued[j].TakenOver, issued[j].TakenOverBy = v.TaxDate, v.ID
		}
		res := in.compute()
		v.Final = &issuedFinal{Soll: ratesOf(res.Soll, v.Rates)}
		v.Rates = ratesOf(res.Rest, v.Rates)
		v.Gross = res.Due
	}
}

// applyFinalDatev prepares the export the same way. The export books by the day
// of the invoice, so the line is the day of issue, not the day of the supply: a
// final invoice books only what is left of each group after the advances, and an
// advance that was booked whole gets its unpaid part back on that day. A Skonto
// on the advance is no unpaid part: the firm books it as a reduction of the
// revenue (see "payment_adjustment"), so it is not booked back a second time.
//
// An invoice that credit notes took back in full no longer holds its advances.
// What it booked back stays booked on its day, and the same amount is booked
// against the advance again on the day of the credit note that completed the
// cancellation: the books of both months stay as they were exported.
func applyFinalDatev(issued []datevDoc, payments, adjustments []store.Payment) {
	byID := map[string]int{}
	for i, v := range issued {
		byID[v.ID] = i
	}
	groupsOfDatev := func(taxes []datevTax) finalGroups {
		out := finalGroups{}
		for _, t := range taxes {
			k := finalKey{t.Category, t.Percent.StringFixed(2)}
			out[k] = out[k].add(finalAmount{Basis: t.Basis, Tax: t.Amount})
		}
		return out
	}
	taxesOf := func(g finalGroups, base []datevTax) []datevTax {
		out := []datevTax{}
		for _, k := range g.keys() {
			a := g[k]
			if a.Basis.IsZero() && a.Tax.IsZero() {
				continue
			}
			percent, _ := decimal.NewFromString(k.Rate)
			t := datevTax{Category: k.Category, Percent: percent, Basis: a.Basis, Amount: a.Tax}
			for _, b := range base {
				if b.Category == k.Category && b.Percent.StringFixed(2) == k.Rate {
					t.ReasonCode, t.Reason = b.ReasonCode, b.Reason
				}
			}
			out = append(out, t)
		}
		return out
	}
	for i := range issued {
		v := &issued[i]
		if v.Billing == nil || v.Problem != "" || v.Currency != "EUR" {
			continue
		}
		in := finalInput{
			Remainder: v.Billing.Mode == model.FinalModeRemainder,
			Supplied:  v.Date, Issued: v.Date,
			Own: groupsOfDatev(v.Taxes), Payments: payments, Snapshot: map[string]finalGroups{},
		}
		for _, a := range v.Billing.Advances {
			j, ok := byID[a.InvoiceID]
			if !ok || issued[j].Problem != "" {
				continue
			}
			advance := &issued[j]
			doc := advance.advance()
			doc.TakenOver = ""
			in.Advances = append(in.Advances, finalAdvance{Doc: doc, Groups: groupsOfDatev(advance.Taxes)})
			in.Snapshot[a.InvoiceID] = groupsOfModel(a.Groups)
			advance.ReversedOn, advance.ReversedBy, advance.ReopenedOn = v.Date, v.Number, v.Cancelled
			if v.Cancelled == "" {
				advance.TakenOver, advance.TakenOverBy = v.Date, v.Number
			}
		}
		if v.Cancelled != "" {
			// What it booked back was fixed on its day: payments the advance took
			// since, on its own again, change nothing about that.
			live := []store.Payment{}
			for _, p := range payments {
				if p.Date <= v.Date {
					live = append(live, p)
				}
			}
			in.Payments = live
		}
		res := in.compute()
		if !in.Remainder {
			v.Taxes = taxesOf(res.Rest, v.Taxes)
		}
		for _, taken := range res.Absorbed {
			j := byID[taken.AdvanceID]
			advance := &issued[j]
			skonto, _ := finalAdvance{Doc: advance.advance(), Groups: groupsOfDatev(advance.Taxes)}.skonto(adjustments)
			left := groupsOfDatev(advance.Taxes).minus(taken.Groups).minus(skonto)
			advance.Reversal = taxesOf(left, advance.Taxes)
		}
	}
}
