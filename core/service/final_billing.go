package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// finalModeOpen says whether a final invoice that deducts the advances in the
// document (BT-113) can be issued. Only the remainder invoice, which states what
// is left, is offered so far; the arithmetic and the records are ready for the
// other.
var finalModeOpen = false

// finalBilling completes what the user chose on a draft: for each advance the
// payments, the tax groups and the amounts the invoice takes over at this moment.
// Values from the outside never count; the draft is read for the mode and the
// advances only. It reports what the arithmetic cannot settle as an error the
// user can fix.
func (s *InvoiceService) finalBilling(d model.InvoiceDraft, company model.Company) (*model.FinalBilling, error) {
	f := d.FinalBilling.Chosen()
	if f == nil {
		return nil, nil
	}
	if f.Mode != model.FinalModeFinal && f.Mode != model.FinalModeRemainder {
		return nil, errors.New("Wähle, ob du eine Schlussrechnung oder eine Restrechnung ausstellst.")
	}
	if f.Mode == model.FinalModeFinal && !finalModeOpen {
		return nil, errors.New("Eine Schlussrechnung, die die Anzahlungen absetzt, schreibt die App noch nicht. Stelle eine Restrechnung aus: Sie nennt nur den Rest und die Steuer darauf.")
	}
	switch {
	case d.Kind != "invoice":
		return nil, errors.New("Nur eine Rechnung kann Anzahlungen abrechnen.")
	case d.AdvancePayment:
		return nil, errors.New("Eine Anzahlungsrechnung kann nicht zugleich eine Anzahlungsrechnung abrechnen.")
	case d.PrepaidAmount != "":
		return nil, errors.New("Bei einer Rechnung mit bereits bezahltem Betrag lassen sich keine Anzahlungen abrechnen.")
	case d.CorrectsInvoiceID != "":
		return nil, errors.New("Eine Korrektur kann keine Anzahlungen abrechnen.")
	case d.Currency != "" && d.Currency != "EUR":
		return nil, errors.New("Anzahlungen lassen sich nur in Euro abrechnen.")
	case strings.HasPrefix(d.TaxTreatment, "margin-"):
		return nil, errors.New("Bei der Differenzbesteuerung lassen sich Anzahlungen nicht in der Rechnung abrechnen.")
	}
	inv, err := s.engine.Build(d, company)
	if err != nil {
		return nil, err
	}
	own := finalGroups{}
	for _, t := range inv.TradeTaxes {
		if t.CategoryCode == "K" || t.CategoryCode == "G" || marginCodes[t.ExemptionReasonCode] {
			return nil, errors.New("Bei Lieferungen und Leistungen ins Ausland und bei der Differenzbesteuerung lassen sich Anzahlungen nicht in der Rechnung abrechnen.")
		}
		k := finalKeyOf(taxRate{Category: t.CategoryCode, Percent: t.Percent})
		own[k] = own[k].add(finalAmount{Basis: t.BasisAmount, Tax: t.CalculatedAmount})
	}
	docs, err := s.store.IssuedDocuments()
	if err != nil {
		return nil, err
	}
	byID := map[string]store.IssuedDocument{}
	for _, doc := range docs {
		byID[doc.Draft.ID] = doc
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return nil, err
	}
	in := finalInput{
		Remainder:   f.Mode == model.FinalModeRemainder,
		Supplied:    firstNonEmpty(d.DeliveryDate, d.PeriodEnd, d.IssueDate),
		Issued:      d.IssueDate,
		Own:         own,
		Payments:    overview.Payments,
		Adjustments: overview.Adjustments,
	}
	for _, chosen := range f.Advances {
		doc, ok := byID[chosen.InvoiceID]
		if !ok {
			return nil, errors.New("Eine der gewählten Anzahlungsrechnungen gibt es nicht mehr.")
		}
		tax := issuedFromDocument(doc)
		if tax.Problem != "" {
			return nil, fmt.Errorf("Die Anzahlungsrechnung %s lässt sich nicht auswerten: %s.", doc.Draft.Number, tax.Problem)
		}
		groups := finalGroups{}
		for _, r := range tax.Rates {
			k := finalKeyOf(r)
			groups[k] = groups[k].add(finalAmount{Basis: r.Basis, Tax: r.Amount})
		}
		in.Advances = append(in.Advances, finalAdvance{Doc: advanceDoc{ID: doc.Draft.ID, IssueDate: doc.Draft.IssueDate, Gross: tax.Gross.Abs()}, Groups: groups})
	}
	res := in.compute()
	if len(res.Issues) > 0 {
		return nil, errors.New(finalIssueMessage(res.Issues[0]))
	}
	out := &model.FinalBilling{Mode: f.Mode, Construction: f.Construction}
	if f.Mode == model.FinalModeRemainder {
		out.Note = remainderNote(in, res, byID)
	}
	for i, taken := range res.Absorbed {
		doc := byID[taken.AdvanceID]
		a := model.FinalAdvance{
			InvoiceID: taken.AdvanceID, Number: doc.Draft.Number, IssueDate: doc.Draft.IssueDate,
			Amount:   taken.Amount.StringFixed(2),
			Absorbed: decimal.Max(decimal.Zero, in.Advances[i].Doc.Gross.Sub(taken.Amount)).StringFixed(2),
		}
		for _, part := range taken.Parts {
			a.Payments = append(a.Payments, model.FinalPayment{PaymentID: part.PaymentID, Date: part.Date, Amount: part.Amount.StringFixed(2)})
		}
		for _, k := range taken.Groups.keys() {
			g := taken.Groups[k]
			if g.Basis.IsZero() && g.Tax.IsZero() {
				continue
			}
			a.Groups = append(a.Groups, model.FinalGroup{Category: k.Category, Rate: k.Rate, Basis: g.Basis.StringFixed(2), Tax: g.Tax.StringFixed(2)})
		}
		out.Advances = append(out.Advances, a)
	}
	return out, nil
}

// finalGroupLabel names a tax group for the user.
func finalGroupLabel(k finalKey) string {
	switch k.Category {
	case "S":
		return strings.TrimSuffix(strings.TrimSuffix(k.Rate, "0"), ".0") + " % Umsatzsteuer"
	case "AE":
		return "Steuerschuld beim Empfänger (§ 13b UStG)"
	}
	return "Steuerbefreit"
}

func finalIssueMessage(i finalIssue) string {
	label := finalGroupLabel(i.Key)
	switch i.Code {
	case finalGroupMissing:
		return fmt.Sprintf("Eine Anzahlungsrechnung weist „%s“ aus, die Rechnung nicht. Das lässt sich nicht absetzen. Rechne diesen Teil mit einer Restrechnung ab.", label)
	case finalRestNegative:
		return fmt.Sprintf("In der Gruppe „%s“ hast du mehr Anzahlung erhalten, als die Leistung kostet.", label)
	case finalOverpaid:
		return fmt.Sprintf("Auf die Anzahlungen sind %s € mehr eingegangen, als die Rechnung ausweist. Zahle den Betrag zurück und erfasse die Erstattung bei der Anzahlungsrechnung.", i.Amount.StringFixed(2))
	}
	return "Die Anzahlungen lassen sich nicht abrechnen."
}

// remainderNote is the text of a Restrechnung about the whole supply (Abschnitt
// 14.8 Abs. 11 Satz 3 UStAE): the total without Umsatzsteuer and what the
// advances took in before the supply, also without. Money that came in after the
// supply is no Teilentgelt received in advance and stands apart. A Skonto lowered
// the total. The customer still holds the advance invoices: the note says which
// of them were not paid in full and need no longer be paid on their own.
func remainderNote(in finalInput, res finalResult, byID map[string]store.IssuedDocument) string {
	eur := func(v decimal.Decimal) string { return taxforms.FormatGerman(v.StringFixed(2), true) + " EUR" }
	before := in.absorb(in.Supplied)
	beforeGroups, _ := sumAbsorbed(before)
	upToIssue, _ := sumAbsorbed(res.Absorbed)
	paid, open := []string{}, []string{}
	skontoNet := decimal.Zero
	for i, a := range in.Advances {
		number := byID[a.Doc.ID].Draft.Number
		groups, skonto := a.skonto(in.Adjustments)
		skontoNet = skontoNet.Add(groups.net())
		if before[i].Amount.IsPositive() {
			paid = append(paid, number)
		}
		if a.Doc.Gross.Sub(res.Absorbed[i].Amount).Sub(skonto).IsPositive() {
			open = append(open, number)
		}
	}
	invoices := func(numbers []string, one, many string) string {
		if len(numbers) == 1 {
			return one + " " + numbers[0]
		}
		return many + " " + strings.Join(numbers, ", ")
	}
	note := "Restrechnung. Gesamtentgelt ohne Umsatzsteuer " + eur(res.Total.net())
	if skontoNet.IsPositive() {
		note += " nach " + eur(skontoNet) + " Skonto"
	}
	if len(paid) > 0 {
		note += ", abzüglich im Voraus vereinnahmter Teilentgelte ohne Umsatzsteuer " + eur(beforeGroups.net()) +
			" (" + invoices(paid, "Anzahlungsrechnung", "Anzahlungsrechnungen") + ")."
	} else {
		note += "."
	}
	if later := upToIssue.net().Sub(beforeGroups.net()); later.IsPositive() {
		note += " Nach der Leistung eingegangen: " + eur(later) + " ohne Umsatzsteuer."
	}
	if len(open) > 0 {
		note += " Was von " + invoices(open, "der Anzahlungsrechnung", "den Anzahlungsrechnungen") +
			" noch offen war, ist in dieser Rechnung enthalten und nicht mehr gesondert zu zahlen."
	}
	return note
}
