package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// RemainderAdvance is an advance invoice a Restrechnung can take over, as the
// user sees it in the choice: what it states, what has come in and what is open.
type RemainderAdvance struct {
	ID        string `json:"id"`
	Number    string `json:"number"`
	IssueDate string `json:"issueDate"`
	Gross     string `json:"gross"`
	Received  string `json:"received"`
	// Skonto is what the customer deducted as Skonto; it counts as settled.
	Skonto string `json:"skonto,omitempty"`
	Open   string `json:"open"`
	// WrittenOff is the amount given up as uncollectable. Such an advance cannot be
	// chosen until its write-offs (WriteOffIDs) are revoked.
	WrittenOff   string   `json:"writtenOff,omitempty"`
	WriteOffIDs  []string `json:"writeOffIds,omitempty"`
	WriteOffDate string   `json:"writeOffDate,omitempty"`
	// Groups are the tax groups of the advance with the amounts it states.
	Groups []model.FinalGroup `json:"groups"`
	// Planned is the day of the supply the advance names, if it does.
	Planned string `json:"planned,omitempty"`
}

// RemainderTotal is the whole supply of one tax group, without Umsatzsteuer. The
// remainder is what is left after the advances paid their part of it.
type RemainderTotal struct {
	Category string `json:"category"`
	Rate     string `json:"rate"`
	Net      string `json:"net"`
}

// advancesOf collects the advance invoices of one customer that no invoice holds
// and that have no credit note. An invoice that credit notes took back in full
// holds none any more. writeOffs holds the live
// write-offs per advance: such an advance is listed but cannot be taken over.
func (s *InvoiceService) advancesOf(customer model.Customer, currency string) (advances []finalAdvance, byID map[string]store.IssuedDocument, writeOffs map[string][]store.Payment, err error) {
	docs, err := s.store.IssuedDocuments()
	if err != nil {
		return nil, nil, nil, err
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return nil, nil, nil, err
	}
	cancelled, err := s.store.CancelledInvoices()
	if err != nil {
		return nil, nil, nil, err
	}
	byID = map[string]store.IssuedDocument{}
	writeOffs = map[string][]store.Payment{}
	taken, corrected := map[string]bool{}, map[string]bool{}
	// A write-off gave the rest up; the advance waits until it is revoked. A Skonto
	// does not hold it back: it counts as settled.
	for _, a := range overview.Adjustments {
		if a.RevokedAt == "" && a.Method == model.PaymentWriteOff && a.Direction == "outgoing" {
			writeOffs[a.InvoiceID] = append(writeOffs[a.InvoiceID], a)
		}
	}
	for _, doc := range docs {
		byID[doc.Draft.ID] = doc
		if _, gone := cancelled[doc.Draft.ID]; doc.Draft.FinalBilling != nil && !gone {
			for _, a := range doc.Draft.FinalBilling.Advances {
				taken[a.InvoiceID] = true
			}
		}
		if doc.Draft.CorrectsInvoiceID != "" {
			corrected[doc.Draft.CorrectsInvoiceID] = true
		}
	}
	out := []finalAdvance{}
	for _, doc := range docs {
		d := doc.Draft
		if d.Kind != "invoice" || !d.AdvancePayment || taken[d.ID] || corrected[d.ID] || currencyOrEUR(d.Currency) != currencyOrEUR(currency) {
			continue
		}
		same := (d.Customer.ID != "" && d.Customer.ID == customer.ID) || (d.Customer.ID == "" && d.Customer.Name == customer.Name && d.Customer.VATID == customer.VATID)
		if !same {
			continue
		}
		tax := issuedFromDocument(doc)
		if tax.Problem != "" {
			continue
		}
		out = append(out, finalAdvance{Doc: advanceDoc{ID: d.ID, IssueDate: d.IssueDate, Gross: tax.Gross.Abs()}, Groups: groupsOf(tax.Rates)})
	}
	return out, byID, writeOffs, nil
}

func currencyOrEUR(c string) string {
	if c == "" {
		return "EUR"
	}
	return c
}

// RemainderAdvances lists the advance invoices of the customer of the given
// advance that a Restrechnung can take over. The given one comes first.
func (s *InvoiceService) RemainderAdvances(id string) ([]RemainderAdvance, error) {
	first, err := s.store.Invoice(id)
	if err != nil {
		return nil, err
	}
	if first.Status == "draft" || first.Kind != "invoice" || !first.AdvancePayment {
		return nil, errors.New("Eine Restrechnung rechnet Anzahlungsrechnungen ab.")
	}
	return s.remainderOptions(first.Customer, first.Currency, id)
}

// OpenAdvances lists the advance invoices of the customer of a draft that no
// invoice has taken over yet. A new invoice for such a customer may be meant as
// the remainder: the user is pointed to "Rest abrechnen" instead, so the
// advances are not asked for a second time. It is empty for anything but a plain
// invoice draft.
func (s *InvoiceService) OpenAdvances(d model.InvoiceDraft) ([]RemainderAdvance, error) {
	if d.Status != "draft" || d.Kind != "invoice" || d.AdvancePayment || d.FinalBilling != nil || d.CorrectsInvoiceID != "" ||
		(d.Customer.ID == "" && strings.TrimSpace(d.Customer.Name) == "") {
		return []RemainderAdvance{}, nil
	}
	return s.remainderOptions(d.Customer, d.Currency, "")
}

// remainderOptions describes the advances of a customer for the choice; first
// comes first.
func (s *InvoiceService) remainderOptions(customer model.Customer, currency, first string) ([]RemainderAdvance, error) {
	advances, byID, writeOffs, err := s.advancesOf(customer, currency)
	if err != nil {
		return nil, err
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return nil, err
	}
	today := time.Now().Format(time.DateOnly)
	in := finalInput{Supplied: today, Issued: today, Advances: advances, Payments: overview.Payments}
	taken := in.absorb(today)
	out := []RemainderAdvance{}
	for i, a := range advances {
		doc := byID[a.Doc.ID]
		_, skonto := a.skonto(overview.Adjustments)
		item := RemainderAdvance{ID: a.Doc.ID, Number: doc.Draft.Number, IssueDate: doc.Draft.IssueDate, Gross: a.Doc.Gross.StringFixed(2),
			Received: taken[i].Amount.StringFixed(2), Open: decimal.Max(decimal.Zero, a.Doc.Gross.Sub(taken[i].Amount).Sub(skonto)).StringFixed(2),
			Planned: firstNonEmpty(doc.Draft.DeliveryDate, doc.Draft.PeriodEnd)}
		if skonto.IsPositive() {
			item.Skonto = skonto.StringFixed(2)
		}
		if list := writeOffs[a.Doc.ID]; len(list) > 0 {
			sum := decimal.Zero
			for _, w := range list {
				if v, err := decimal.NewFromString(w.Amount); err == nil {
					sum = sum.Add(v)
				}
				item.WriteOffIDs = append(item.WriteOffIDs, w.ID)
				item.WriteOffDate = w.Date
			}
			item.WrittenOff, item.Open = sum.StringFixed(2), "0.00"
		}
		for _, k := range a.Groups.keys() {
			g := a.Groups[k]
			item.Groups = append(item.Groups, model.FinalGroup{Category: k.Category, Rate: k.Rate, Basis: g.Basis.StringFixed(2), Tax: g.Tax.StringFixed(2)})
		}
		if a.Doc.ID == first {
			out = append([]RemainderAdvance{item}, out...)
		} else {
			out = append(out, item)
		}
	}
	return out, nil
}

// RemainderDraft creates the draft of a Restrechnung over advance invoices. The
// user names the whole supply per tax group; the draft states what is left after
// the advances received their part of it and the Skonto taken on them, one line
// per group. The draft is
// saved and the user completes it like any other.
//
// When all chosen advances come from the same accepted quote, the draft is that
// quote's invoice over the rest, as if written from the quote.
func (s *InvoiceService) RemainderDraft(ids []string, totals []RemainderTotal) (model.InvoiceView, error) {
	draft, err := s.remainderDraft(ids, totals)
	if err != nil {
		return model.InvoiceView{}, err
	}
	if q, ok := s.remainderQuote(ids); ok {
		return s.quoteRemainderInvoice(q, draft)
	}
	return s.SaveInvoice(draft)
}

// remainderQuote is the quote all the advances come from, if it still waits
// for the invoice over its rest.
func (s *InvoiceService) remainderQuote(ids []string) (model.Quote, bool) {
	quote := ""
	for _, id := range ids {
		d, err := s.store.Invoice(id)
		if err != nil || d.QuoteID == "" || (quote != "" && d.QuoteID != quote) {
			return model.Quote{}, false
		}
		quote = d.QuoteID
	}
	q, err := s.store.Quote(quote)
	if err != nil || q.Status != "accepted" {
		return model.Quote{}, false
	}
	return q, true
}

// remainderDraft builds the draft of a Restrechnung without saving it.
func (s *InvoiceService) remainderDraft(ids []string, totals []RemainderTotal) (model.InvoiceDraft, error) {
	if len(ids) == 0 {
		return model.InvoiceDraft{}, errors.New("Wähle mindestens eine Anzahlungsrechnung.")
	}
	first, err := s.store.Invoice(ids[0])
	if err != nil {
		return model.InvoiceDraft{}, err
	}
	if first.Status == "draft" || first.Kind != "invoice" || !first.AdvancePayment {
		return model.InvoiceDraft{}, errors.New("Eine Restrechnung rechnet Anzahlungsrechnungen ab.")
	}
	available, byID, writeOffs, err := s.advancesOf(first.Customer, first.Currency)
	if err != nil {
		return model.InvoiceDraft{}, err
	}
	chosen, seen := []finalAdvance{}, map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		found := false
		for _, a := range available {
			if a.Doc.ID == id {
				chosen, found = append(chosen, a), true
			}
		}
		if !found {
			return model.InvoiceDraft{}, errors.New("Eine der Anzahlungsrechnungen gehört einem anderen Kunden oder ist schon abgerechnet.")
		}
		if len(writeOffs[id]) > 0 {
			return model.InvoiceDraft{}, fmt.Errorf("Die Anzahlungsrechnung %s ist ausgebucht. Hebe die Ausbuchung auf, wenn ihr Betrag in diese Rechnung gehört.", byID[id].Draft.Number)
		}
	}
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return model.InvoiceDraft{}, err
	}
	today := time.Now().Format(time.DateOnly)
	in := finalInput{Supplied: today, Issued: today, Advances: chosen, Payments: overview.Payments}
	received, _ := sumAbsorbed(in.absorb(today))
	for _, a := range chosen {
		skonto, _ := a.skonto(overview.Adjustments)
		received = received.plus(skonto)
	}

	lines := []model.InvoiceLine{}
	for _, t := range totals {
		net, err := decimal.NewFromString(t.Net)
		if err != nil || net.IsNegative() {
			return model.InvoiceDraft{}, errors.New("Gib die Leistung je Steuersatz als Betrag ohne Umsatzsteuer an.")
		}
		rate, err := decimal.NewFromString(t.Rate)
		if err != nil {
			return model.InvoiceDraft{}, errors.New("Der Steuersatz ist ungültig.")
		}
		got := received[finalKey{t.Category, rate.StringFixed(2)}]
		rest := net.Sub(got.Basis)
		if rest.IsNegative() {
			return model.InvoiceDraft{}, fmt.Errorf("Bei %s %% Umsatzsteuer ist die Anzahlung höher als die Leistung.", rate.String())
		}
		if rest.IsZero() {
			continue
		}
		lines = append(lines, model.InvoiceLine{ID: fmt.Sprint(len(lines) + 1), Name: "Restliches Entgelt", Description: "Gesamtleistung abzüglich der Anzahlungen",
			Quantity: "1", Unit: "C62", UnitPrice: rest.StringFixed(2), TaxRate: rate.String(), TaxCategory: t.Category})
	}
	if len(lines) == 0 {
		return model.InvoiceDraft{}, errors.New("Die Anzahlungen decken die Leistung schon ganz. Dann bleibt keine Restrechnung.")
	}

	// Like a copy, the draft leaves the links of modules with the advance: a
	// module links its own records to the invoices it made.
	draft := model.WithoutModuleLinks(first)
	draft.ID, draft.Number, draft.Kind, draft.Status = "", "", "invoice", "draft"
	draft.AutomaticNumber = true
	draft.CreatedAt, draft.UpdatedAt, draft.IssuedAt, draft.PaidAt = "", "", "", ""
	draft.OriginalXML, draft.GeneratedXML, draft.GeneratedAt, draft.LastValidationState = "", "", "", ""
	draft.IssuerSnapshot = nil
	draft.QuoteID, draft.QuoteNumber, draft.RecurringID, draft.RecurringName = "", "", "", ""
	draft.PrepaidAmount, draft.SourceTaxes = "", nil
	draft.AdvancePayment, draft.SuppliedOn, draft.SuppliedRecordedAt = false, "", ""
	draft.CorrectsInvoiceID, draft.PrecedingInvoiceNumber, draft.PrecedingInvoiceDate, draft.CorrectionReason = "", "", "", ""
	draft.CorrectionPurpose, draft.CorrectionGround, draft.ReplacesInvoiceID = "", "", ""
	draft.MarkedSentAt = ""
	draft.IssueDate = today
	if day := suppliedOn(chosen, byID); day != "" {
		draft.DeliveryDate = day
	}
	draft.DueDate, draft.PaymentReference, draft.Notes = remainderDue(first, today), "", ""
	draft.Lines, draft.Adjustments = lines, nil
	draft.FinalBilling = &model.FinalBilling{Mode: model.FinalModeRemainder}
	for _, a := range chosen {
		draft.FinalBilling.Advances = append(draft.FinalBilling.Advances, model.FinalAdvance{InvoiceID: a.Doc.ID})
	}
	return draft, nil
}

// suppliedOn is the day of the supply the advances recorded ("Leistung
// ausgeführt"), the latest if they name several. Without one the draft keeps
// the day the first advance planned, and the user enters the day.
func suppliedOn(chosen []finalAdvance, byID map[string]store.IssuedDocument) string {
	day := ""
	for _, a := range chosen {
		if on := byID[a.Doc.ID].Draft.SuppliedOn; on > day {
			day = on
		}
	}
	return day
}

// remainderDue gives the remainder the payment term of its advance, like a
// copied invoice. An advance that names its term in words only has no date
// to carry over; the draft keeps the words.
func remainderDue(advance model.InvoiceDraft, today string) string {
	start, err := time.Parse(time.DateOnly, today)
	if err != nil || advance.DueDate == "" {
		return ""
	}
	days := 14
	if advance.Customer.PaymentTermDays != nil {
		days = *advance.Customer.PaymentTermDays
	}
	issued, issuedErr := time.Parse(time.DateOnly, advance.IssueDate)
	due, dueErr := time.Parse(time.DateOnly, advance.DueDate)
	if issuedErr == nil && dueErr == nil && !due.Before(issued) {
		days = int(due.Sub(issued).Hours() / 24)
	}
	return start.AddDate(0, 0, days).Format(time.DateOnly)
}
