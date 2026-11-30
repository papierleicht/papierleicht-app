package service

import (
	"sort"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// Anzahlungsrechnungen under Soll-Versteuerung: the Umsatzsteuer arises with the
// money, not with the supply (§ 13 Abs. 1 Nr. 1 Buchst. a Satz 4 UStG). The user
// marks such an invoice; the app never derives it from a date. The remaining
// invoice stays an ordinary one.
//
// Once the supply is made, the tax arises on the whole amount whether paid or
// not (sentence 1). The user records that day (SuppliedOn): what is still unpaid
// then counts in its period, and later payments change nothing. A credit note
// takes the unpaid part back at once and the paid part with the payout.

const (
	advanceOpenMessage     = "Diese Anzahlungsrechnungen sind laut App noch nicht voll bezahlt. Vor der Leistung zählt ihre Umsatzsteuer erst mit dem Zahlungseingang. Ist schon Geld gekommen, erfasse die Zahlung. Ist die Leistung schon ausgeführt, entsteht die Umsatzsteuer in der Regel auch ohne Zahlung (§ 13 Abs. 1 Nr. 1 Buchst. a Satz 1 UStG). Trage dann bei der Rechnung unter „Leistung ausgeführt“ ein, wann."
	advanceDueMessage      = "Bei diesen Anzahlungsrechnungen ist das genannte Leistungsdatum vorbei, aber nicht alles war bis dahin bezahlt. Ist die Leistung ausgeführt, entsteht die Umsatzsteuer in der Regel auch ohne Zahlung, im Zeitraum der Leistung (§ 13 Abs. 1 Nr. 1 Buchst. a Satz 1 UStG). Trage dann bei der Rechnung ein, wann die Leistung ausgeführt war."
	advanceOverpaidMessage = "Auf diese Anzahlungsrechnungen ist mehr eingegangen, als sie ausweisen. Die App rechnet nur den Rechnungsbetrag ein. Was mit dem Rest gilt, klärst du am besten mit deiner Steuerberatung."
	advanceLateMessage     = "Diese Zahlungen auf Anzahlungsrechnungen oder Angaben unter „Leistung ausgeführt“ wurden nach der Festschreibung erfasst oder zurückgenommen. Die Steuer folgt dem Datum der Zahlung oder der Leistung, das Ergebnis des festgeschriebenen Zeitraums ändert sich also. Ist die Voranmeldung schon abgegeben, prüfe eine Berichtigung."
)

// advanceDraft reports a document marked as an advance. A credit note counts only
// as the correction of one: it then inherits the mark and follows its payouts.
func advanceDraft(d model.InvoiceDraft) bool {
	return d.AdvancePayment && (d.Kind != "credit-note" || d.CorrectsInvoiceID != "")
}

// advanceDoc is what the walk through the payments needs from an invoice.
type advanceDoc struct {
	ID, CorrectsID, IssueDate, SuppliedOn string
	// TakenOver is the day of the supply of the invoice that took the advance
	// over. The payments after it count with that invoice, and nothing about the
	// advance waits for the supply any more.
	TakenOver string
	Credit    bool
	// Gross is the invoice amount, positive on credit notes too: money paid out
	// on a credit note is a positive payment.
	Gross decimal.Decimal
}

func (v issuedTax) advance() advanceDoc {
	return advanceDoc{ID: v.ID, CorrectsID: v.CorrectsID, IssueDate: v.IssueDate, SuppliedOn: v.SuppliedOn, TakenOver: v.TakenOver, Credit: v.Credit, Gross: v.Gross.Abs()}
}

func (doc datevDoc) advance() advanceDoc {
	gross := decimal.Zero
	for _, t := range doc.Taxes {
		gross = gross.Add(t.Basis).Add(t.Amount)
	}
	return advanceDoc{ID: doc.ID, CorrectsID: doc.CorrectsID, IssueDate: doc.Date, SuppliedOn: doc.SuppliedOn, TakenOver: doc.TakenOver, Credit: doc.Credit, Gross: gross.Abs()}
}

// advancePart is what one payment adds to the paid share of an invoice. A
// returned payment takes its part back in the period of the refund. Supplied
// marks a part that comes from the supply or a credit note instead of a payment.
type advancePart struct {
	Payment       store.Payment
	Supplied      bool
	Date          string
	Before, After decimal.Decimal
	Overpaid      bool
}

// of cuts a part out of an amount of the invoice. Taking the difference of the
// rounded totals keeps the parts adding up to the amount.
func (p advancePart) of(amount decimal.Decimal) decimal.Decimal {
	return amount.Mul(p.After).Round(2).Sub(amount.Mul(p.Before).Round(2))
}

func wholeAmount(amount decimal.Decimal) decimal.Decimal { return amount.Round(2) }

func shareOf(share decimal.Decimal) func(decimal.Decimal) decimal.Decimal {
	return func(amount decimal.Decimal) decimal.Decimal { return amount.Mul(share).Round(2) }
}

// walkAdvance goes through the live payments on an invoice by date and hands
// each one the paid amount before and after it, held between zero and the
// invoice amount. So an overpayment adds nothing, and refunding it takes nothing
// back.
func walkAdvance(doc advanceDoc, payments []store.Payment, visit func(p store.Payment, before, after, total decimal.Decimal)) {
	own := []store.Payment{}
	for _, p := range payments {
		if p.Direction == "outgoing" && p.InvoiceID == doc.ID && p.RevokedAt == "" {
			own = append(own, p)
		}
	}
	sort.SliceStable(own, func(i, j int) bool {
		if own[i].Date != own[j].Date {
			return own[i].Date < own[j].Date
		}
		return own[i].CreatedAt < own[j].CreatedAt
	})
	total, paid := decimal.Zero, decimal.Zero
	for _, p := range own {
		amount, err := decimal.NewFromString(p.Amount)
		if err != nil {
			continue
		}
		total = total.Add(amount)
		after := decimal.Max(decimal.Zero, decimal.Min(total, doc.Gross))
		visit(p, paid, after, total)
		paid = after
	}
}

func advanceParts(doc advanceDoc, payments []store.Payment) []advancePart {
	parts := []advancePart{}
	if !doc.Gross.IsPositive() {
		return parts
	}
	walkAdvance(doc, payments, func(p store.Payment, before, after, total decimal.Decimal) {
		if !after.Equal(before) {
			parts = append(parts, advancePart{Payment: p, Date: p.Date, Before: before.Div(doc.Gross), After: after.Div(doc.Gross), Overpaid: total.GreaterThan(doc.Gross)})
		}
	})
	return parts
}

// advanceSchedule is when the tax of a marked invoice or credit note arises: with
// the payments, and from the recorded day of the supply on the whole amount.
func advanceSchedule(doc advanceDoc, all []advanceDoc, payments []store.Payment) []advancePart {
	original := doc
	if doc.Credit {
		for _, o := range all {
			if !o.Credit && o.ID == doc.CorrectsID {
				original = o
			}
		}
	}
	parts := advanceParts(doc, payments)
	if original.TakenOver != "" {
		kept := []advancePart{}
		for _, part := range parts {
			if part.Date <= original.TakenOver {
				kept = append(kept, part)
			}
		}
		return kept
	}
	if original.SuppliedOn == "" || !doc.Gross.IsPositive() {
		return parts
	}
	before := decimal.Zero
	kept := []advancePart{}
	for _, part := range parts {
		if part.Date <= original.SuppliedOn {
			kept, before = append(kept, part), part.After
		}
	}
	step := func(date string, amount decimal.Decimal) {
		after := amount.Div(doc.Gross)
		if !after.Equal(before) {
			kept = append(kept, advancePart{Supplied: true, Date: date, Before: before, After: after})
			before = after
		}
	}
	if !doc.Credit {
		step(original.SuppliedOn, doc.Gross)
		return kept
	}
	credits := []advanceDoc{}
	dates := []string{original.SuppliedOn}
	add := func(date string) {
		if date > original.SuppliedOn {
			dates = append(dates, date)
		}
	}
	own := map[string]bool{original.ID: true}
	for _, c := range all {
		if c.Credit && c.CorrectsID == original.ID {
			credits, own[c.ID] = append(credits, c), true
			add(c.IssueDate)
		}
	}
	sort.SliceStable(credits, func(i, j int) bool {
		if credits[i].IssueDate != credits[j].IssueDate {
			return credits[i].IssueDate < credits[j].IssueDate
		}
		return credits[i].ID < credits[j].ID
	})
	for _, p := range payments {
		if own[p.InvoiceID] {
			add(p.Date)
		}
	}
	sort.Strings(dates)
	for _, date := range dates {
		step(date, creditEffect(doc, original, credits, payments, date))
	}
	return kept
}

// creditEffect is how much of a credit note reduces the tax of a supplied advance
// by the end of a day: what was paid out on it, and as far as the advance is
// unpaid the rest as well. Paid money only counts once it has gone back
// (Abschnitt 17.1 Abs. 2 UStAE).
func creditEffect(doc, original advanceDoc, credits []advanceDoc, payments []store.Payment, until string) decimal.Decimal {
	unpaid := original.Gross.Sub(advancePaid(original, payments, until))
	for _, c := range credits {
		out := advancePaid(c, payments, until)
		rest := decimal.Zero
		if c.IssueDate <= until {
			rest = decimal.Max(decimal.Zero, decimal.Min(c.Gross.Sub(out), unpaid))
			unpaid = unpaid.Sub(rest)
		}
		if c.ID == doc.ID {
			return out.Add(rest)
		}
	}
	return decimal.Zero
}

// overpaidParts lists payments that add nothing because the invoice is already
// fully paid.
func overpaidParts(doc advanceDoc, payments []store.Payment) []advancePart {
	parts := []advancePart{}
	walkAdvance(doc, payments, func(p store.Payment, before, after, total decimal.Decimal) {
		amount, _ := decimal.NewFromString(p.Amount)
		if after.Equal(before) && amount.IsPositive() && total.GreaterThan(doc.Gross) {
			parts = append(parts, advancePart{Payment: p, Date: p.Date, Overpaid: true})
		}
	})
	return parts
}

// allDates is later than any payment date.
const allDates = "9999-12-31"

// advancePaid is the amount paid on an invoice up to and including a day.
func advancePaid(doc advanceDoc, payments []store.Payment, until string) decimal.Decimal {
	paid := decimal.Zero
	walkAdvance(doc, payments, func(p store.Payment, _, after, _ decimal.Decimal) {
		if p.Date <= until {
			paid = after
		}
	})
	return paid
}

// advanceOpen is what is still to come on an invoice as things stand now, not
// as they stood when a period ended: a past period needs no action once a later
// payment has arrived. A credit note closes an advance nobody paid. On a credit
// note itself only money the customer has paid can still go back.
func advanceOpen(doc advanceDoc, all []advanceDoc, payments []store.Payment) decimal.Decimal {
	paid := advancePaid(doc, payments, allDates)
	if doc.Credit {
		for _, original := range all {
			if original.ID == doc.CorrectsID {
				refundable := decimal.Min(doc.Gross, advancePaid(original, payments, allDates))
				return decimal.Max(refundable.Sub(paid), decimal.Zero)
			}
		}
		return decimal.Zero
	}
	open := doc.Gross.Sub(paid)
	for _, credit := range all {
		if credit.Credit && credit.CorrectsID == doc.ID {
			open = open.Sub(credit.Gross)
		}
	}
	return decimal.Max(open, decimal.Zero)
}

func advanceOpenNote(open decimal.Decimal) string {
	return "offen " + taxforms.FormatGerman(open.StringFixed(2), true) + " €"
}

// paidAdvance is what one payment adds to the Umsatzsteuer of a period.
type paidAdvance struct {
	Invoice issuedTax
	Part    advancePart
	Entry   FinanceEntry
}

type issuedAdvanceList struct {
	Paid                      []paidAdvance
	Open, Due, Overpaid, Late []FinanceEntry
}

// issuedAdvances lists what the marked invoices add to the period in in, for
// the finance report and the Voranmeldung alike. Invoices the report cannot
// evaluate stay out here and are reported with their date of supply.
func issuedAdvances(in financeInput) issuedAdvanceList {
	var out issuedAdvanceList
	all := []advanceDoc{}
	for _, v := range in.Issued {
		if v.Advance {
			all = append(all, v.advance())
		}
	}
	for _, v := range in.Issued {
		if !v.Advance || v.Problem != "" || v.Currency != "EUR" || v.Gross.IsZero() {
			continue
		}
		doc := v.advance()
		label := invoiceLabel(v.Number, v.Partner)
		for _, part := range advanceSchedule(doc, all, in.Overview.Payments) {
			if !inPeriod(part.Date, in.From, in.To) {
				continue
			}
			e := FinanceEntry{Kind: "payment", ID: part.Payment.ID, Date: part.Date, Label: "Zahlung zu Anzahlungsrechnung " + label}
			if part.Supplied {
				e.Kind, e.ID, e.Label = "invoice", v.ID, "Anzahlungsrechnung "+label+", Leistung ausgeführt"
				if v.Credit {
					e.Label = "Gutschrift zu Anzahlungsrechnung " + label
				}
			}
			e.Note = "anteilig " + part.After.Sub(part.Before).Mul(decimal.NewFromInt(100)).Round(1).String() + " %"
			out.Paid = append(out.Paid, paidAdvance{Invoice: v, Part: part, Entry: e})
		}
		for _, part := range advanceParts(doc, in.Overview.Payments) {
			if part.Overpaid && inPeriod(part.Date, in.From, in.To) {
				out.Overpaid = append(out.Overpaid, FinanceEntry{Kind: "payment", ID: part.Payment.ID, Date: part.Date, Label: label})
			}
		}
		for _, part := range overpaidParts(doc, in.Overview.Payments) {
			if inPeriod(part.Date, in.From, in.To) {
				out.Overpaid = append(out.Overpaid, FinanceEntry{Kind: "payment", ID: part.Payment.ID, Date: part.Date, Label: label})
			}
		}
		if v.TakenOver != "" {
			// What is unpaid is part of the invoice that took it over.
		} else if v.SuppliedOn != "" {
			if inPeriod(v.SuppliedOn, in.From, in.To) && recordedAfterLock(v.SuppliedOn, v.SuppliedRecordedAt, in.Locks) {
				out.Late = append(out.Late, FinanceEntry{Kind: "invoice", ID: v.ID, Date: v.SuppliedOn, Label: label})
			}
		} else if advanceDue(v, all, in) {
			// Asks for more than the open payment, so it stands in for that hint.
			out.Due = append(out.Due, FinanceEntry{Kind: "invoice", ID: v.ID, Date: v.Planned, Label: label, Note: "Leistungsdatum " + germanDate(v.Planned)})
		} else if open := advanceOpen(doc, all, in.Overview.Payments); open.IsPositive() && v.IssueDate <= in.To {
			out.Open = append(out.Open, FinanceEntry{Kind: "invoice", ID: v.ID, Date: v.IssueDate, Label: label, Note: advanceOpenNote(open)})
		}
		for _, p := range in.Overview.Payments {
			if p.Direction == "outgoing" && p.InvoiceID == v.ID && inPeriod(p.Date, in.From, in.To) && changedAfterLock(p, in.Locks) {
				out.Late = append(out.Late, FinanceEntry{Kind: "payment", ID: p.ID, Date: p.Date, Label: label})
			}
		}
	}
	return out
}

// advanceDue reports an advance whose named day of supply has passed although
// not all of it was paid by then, so its tax may be due without a payment. It is
// asked in the period of that day, while money is open, and where it came late.
func advanceDue(v issuedTax, all []advanceDoc, in financeInput) bool {
	if v.Credit || v.SuppliedOn != "" || v.Planned == "" || v.Planned > in.To {
		return false
	}
	doc, counts := v.advance(), false
	for _, t := range v.Rates {
		counts = counts || !v.documentDated(t)
	}
	unpaid := doc.Gross.Sub(advancePaid(doc, in.Overview.Payments, v.Planned))
	for _, c := range all {
		if c.Credit && c.CorrectsID == doc.ID && c.IssueDate <= v.Planned {
			unpaid = unpaid.Sub(c.Gross)
		}
	}
	if !counts || !unpaid.IsPositive() {
		return false
	}
	if inPeriod(v.Planned, in.From, in.To) || advanceOpen(doc, all, in.Overview.Payments).IsPositive() {
		return true
	}
	for _, part := range advanceParts(doc, in.Overview.Payments) {
		if part.Date > v.Planned && inPeriod(part.Date, in.From, in.To) {
			return true
		}
	}
	return false
}

// recordedAfterLock reports an entry made after the period of its day was closed
// by hand.
func recordedAfterLock(date, at string, locks []store.PeriodLock) bool {
	for _, l := range locks {
		if date <= l.To && (l.From == "" || date >= l.From) && at > l.At {
			return true
		}
	}
	return false
}

// changedAfterLock reports a payment recorded or revoked after the period of its
// date was closed by hand. Payments stay append-only, so a late one is possible.
func changedAfterLock(p store.Payment, locks []store.PeriodLock) bool {
	for _, l := range locks {
		if p.Date > l.To || (l.From != "" && p.Date < l.From) {
			continue
		}
		if p.CreatedAt > l.At || p.RevokedAt > l.At {
			return true
		}
	}
	return false
}
