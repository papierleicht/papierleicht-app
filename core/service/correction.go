package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"papierleicht.de/core/model"
)

// CreateCorrectionDraft creates a separate credit note referencing the original.
// The original remains issued; only issuing the new document makes the correction final.
func (s *InvoiceService) CreateCorrectionDraft(id string) (model.InvoiceView, error) {
	recordUse("rechnung_korrektur")
	original, err := s.store.Invoice(id)
	if err != nil {
		return model.InvoiceView{}, err
	}
	if err = s.correctable(original); err != nil {
		return model.InvoiceView{}, err
	}
	draft := creditFor(original)
	draft.Notes = fmt.Sprintf("Rechnungskorrektur zu Rechnung %s vom %s.", original.Number, original.IssueDate)
	return s.SaveInvoice(draft)
}

// CorrectInvoice starts what "Stornieren oder korrigieren" was chosen for:
// a Stornorechnung (PurposeCancel), a Rechnungskorrektur with its ground
// (PurposeReduce), a Nachberechnung (PurposeCharge) or the invoice that
// replaces a faulty one (PurposeReplace). Each is a draft; the original stays
// as it is until the new document is issued.
func (s *InvoiceService) CorrectInvoice(id, purpose, ground string) (model.InvoiceView, error) {
	recordUse("rechnung_korrektur")
	original, err := s.store.Invoice(id)
	if err != nil {
		return model.InvoiceView{}, err
	}
	if err = s.correctable(original); err != nil {
		return model.InvoiceView{}, err
	}
	if replaced, err := s.store.ReplacingCancellation(original.ID); err != nil {
		return model.InvoiceView{}, err
	} else if replaced != "" {
		return model.InvoiceView{}, fmt.Errorf("Die Rechnung %s ist storniert und durch eine neue ersetzt. Korrigiere die neue Rechnung.", original.Number)
	}
	reference := fmt.Sprintf("Rechnung %s vom %s", original.Number, model.FormatMoment(original.IssueDate))
	switch purpose {
	case model.PurposeCancel, model.PurposeReduce:
		draft := creditFor(original)
		draft.CorrectionPurpose = purpose
		if purpose == model.PurposeReduce {
			draft.CorrectionGround = firstNonEmpty(ground, model.GroundDiscount)
			draft.Notes = "Rechnungskorrektur zu " + reference + ": " + model.GroundLabel(draft.CorrectionGround) + "."
		} else {
			draft.Notes = "Storno der " + reference + "."
		}
		draft.PaymentTerms = s.creditTerms(original)
		return s.SaveInvoice(draft)
	case model.PurposeCharge:
		draft := followingInvoice(original)
		draft.CorrectionPurpose = model.PurposeCharge
		draft.Lines = []model.InvoiceLine{blankLineLike(original)}
		draft.Adjustments = nil
		draft.Notes = "Nachberechnung zu " + reference + "."
		return s.SaveInvoice(draft)
	case model.PurposeReplace:
		if original.AdvancePayment || original.FinalBilling != nil {
			return model.InvoiceView{}, errors.New("Eine Anzahlungs- oder Restrechnung ersetzt du so nicht. Storniere sie ganz und schreibe sie neu.")
		}
		draft := followingInvoice(original)
		draft.ReplacesInvoiceID = original.ID
		draft.Notes = strings.TrimSpace("Ersetzt " + reference + ".\n" + original.Notes)
		return s.SaveInvoice(draft)
	}
	return model.InvoiceView{}, errors.New("Wähle, was mit der Rechnung passieren soll.")
}

// issueReplacement issues the invoice that replaces a faulty one ("Fehler
// beheben") together with the Stornorechnung of the faulty one: first the
// Stornorechnung, then the new invoice. The new invoice is checked before
// either is issued, and a Stornorechnung issued by an earlier attempt is not
// issued twice. Payments of the faulty invoice then count for the new one
// (see store.creditSettlements). The caller holds issueMu.
func (s *InvoiceService) issueReplacement(d model.InvoiceDraft) (model.InvoiceView, error) {
	original, err := s.store.Invoice(d.ReplacesInvoiceID)
	if err != nil {
		return model.InvoiceView{}, err
	}
	existing, err := s.store.ReplacingCancellation(original.ID)
	if err != nil {
		return model.InvoiceView{}, err
	}
	if existing == "" {
		if err = s.correctable(original); err != nil {
			return model.InvoiceView{}, err
		}
	}
	checked, err := s.view(d, true)
	if err != nil {
		return checked, err
	}
	if checked.Validation.State != "valid" {
		return checked, errors.New("Die Rechnung lässt sich noch nicht ausstellen. Behebe zuerst die angezeigten Hinweise.")
	}
	if existing == "" {
		cancellation := creditFor(original)
		cancellation.CorrectionPurpose = model.PurposeReplace
		cancellation.Notes = fmt.Sprintf("Storno der Rechnung %s vom %s. Sie wird durch eine neue Rechnung ersetzt.", original.Number, model.FormatMoment(original.IssueDate))
		cancellation.PaymentTerms = "Wird mit der neuen Rechnung verrechnet."
		storno, err := s.issueLocked(cancellation)
		if err != nil {
			return storno, fmt.Errorf("Die Stornorechnung zu %s ließ sich nicht ausstellen: %w", original.Number, err)
		}
	}
	return s.issueLocked(d)
}

// creditFor is the draft of a credit note over all of an invoice.
func creditFor(original model.InvoiceDraft) model.InvoiceDraft {
	draft := original
	draft.CorrectsInvoiceID = original.ID
	draft.PrecedingInvoiceNumber, draft.PrecedingInvoiceDate = original.Number, original.IssueDate
	draft.ID, draft.Number, draft.Kind, draft.Status = "", "", "credit-note", "draft"
	draft.CreatedAt, draft.UpdatedAt, draft.IssuedAt, draft.PaidAt = "", "", "", ""
	draft.OriginalXML, draft.GeneratedXML, draft.GeneratedAt, draft.LastValidationState = "", "", "", ""
	draft.IssuerSnapshot = nil
	draft.QuoteID, draft.QuoteNumber = "", ""
	draft.RecurringID, draft.RecurringName = "", ""
	draft.PrepaidAmount = ""
	draft.FinalBilling = nil
	draft.CorrectionPurpose, draft.CorrectionGround, draft.ReplacesInvoiceID = "", "", ""
	// Unchanged, the credit note takes the remainder invoice back; the user may
	// mark it as a cut instead (see model.RemainderEffect).
	draft.RemainderEffect = ""
	if original.FinalBilling != nil && original.FinalBilling.Mode == model.FinalModeRemainder {
		draft.RemainderEffect = model.RemainderCancel
	}
	draft.IssueDate = time.Now().Format("2006-01-02")
	draft.DueDate, draft.PaymentReference = "", ""
	draft.PaymentTerms = "Erstattung oder Verrechnung nach Vereinbarung."
	draft.Lines = append([]model.InvoiceLine(nil), original.Lines...)
	draft.Adjustments = append([]model.InvoiceAdjustment(nil), original.Adjustments...)
	return draft
}

// followingInvoice is a new invoice to the customer of an issued one, dated
// today, that names it as the preceding invoice (BT-25).
func followingInvoice(original model.InvoiceDraft) model.InvoiceDraft {
	draft := creditFor(original)
	draft.Kind, draft.CorrectsInvoiceID, draft.RemainderEffect = "invoice", "", ""
	draft.AdvancePayment, draft.SuppliedOn, draft.SuppliedRecordedAt = false, "", ""
	// Same customer, same terms; only the due date moves with today.
	draft.PaymentTerms = original.PaymentTerms
	draft.MarkedSentAt = ""
	draft.AutomaticNumber = true
	if original.DueDate != "" && original.IssueDate != "" {
		issued, err1 := time.Parse("2006-01-02", original.IssueDate)
		due, err2 := time.Parse("2006-01-02", original.DueDate)
		if err1 == nil && err2 == nil && !due.Before(issued) {
			draft.DueDate = time.Now().AddDate(0, 0, int(due.Sub(issued).Hours()/24)).Format("2006-01-02")
		}
	}
	return draft
}

// creditTerms says what happens with the money of a credit note: set off
// against what is open, paid back for what was paid.
func (s *InvoiceService) creditTerms(original model.InvoiceDraft) string {
	overview, err := s.store.PaymentOverview()
	if err != nil {
		return "Erstattung oder Verrechnung nach Vereinbarung."
	}
	for _, b := range overview.Invoices {
		if b.Direction != "outgoing" || b.ID != original.ID {
			continue
		}
		paid, _ := decimal.NewFromString(b.Paid)
		open, _ := decimal.NewFromString(b.Remaining)
		switch {
		case paid.IsPositive() && open.IsPositive():
			return fmt.Sprintf("Wird mit dem offenen Betrag der Rechnung %s verrechnet, der Rest wird erstattet.", original.Number)
		case paid.IsPositive():
			return "Der Betrag wird erstattet."
		}
		return fmt.Sprintf("Wird mit Rechnung %s verrechnet.", original.Number)
	}
	return fmt.Sprintf("Wird mit Rechnung %s verrechnet.", original.Number)
}

// blankLineLike is an empty line with the tax of the first line of an invoice,
// so a Nachberechnung starts like the invoice it follows.
func blankLineLike(d model.InvoiceDraft) model.InvoiceLine {
	line := model.InvoiceLine{Quantity: "1", Unit: "C62", UnitPrice: "0"}
	if len(d.Lines) > 0 {
		first := d.Lines[0]
		line.TaxTreatment, line.ExemptionCode, line.ExemptionReason = first.TaxTreatment, first.ExemptionCode, first.ExemptionReason
		line.TaxCategory, line.TaxRate = first.TaxCategory, first.TaxRate
	}
	return line
}

// correctable says why a credit note cannot correct this invoice, or nil.
func (s *InvoiceService) correctable(original model.InvoiceDraft) error {
	if original.Status == "draft" || original.Kind != "invoice" {
		return errors.New("Stornieren oder korrigieren kannst du nur eine ausgestellte Rechnung.")
	}
	// A remainder invoice states only what is left, so its credit note is an
	// ordinary one. Taken back in full, it frees the advances it took over. A final
	// invoice deducts the advances in the document; its credit note would have to
	// repeat them.
	if original.FinalBilling != nil && original.FinalBilling.Mode != model.FinalModeRemainder {
		return errors.New("Eine Schlussrechnung lässt sich noch nicht stornieren oder korrigieren.")
	}
	if original.AdvancePayment {
		links, _, err := s.store.InvoiceLinks(original.ID)
		if err != nil {
			return err
		}
		if len(links.TakenOverBy) > 0 {
			return fmt.Errorf("Die Anzahlungsrechnung ist in Rechnung %s enthalten. Eine Stornorechnung oder Rechnungskorrektur ist nicht möglich, solange diese Rechnung gilt.", strings.Join(links.TakenOverBy, ", "))
		}
	}
	return nil
}

// referencedInvoice is the issued invoice of the app that a credit note or
// correction names in "zu Rechnung": same number, same customer, same date if
// one is given, and one a credit note may correct. Only one may fit.
func (s *InvoiceService) referencedInvoice(d model.InvoiceDraft) (model.InvoiceDraft, bool) {
	number := strings.TrimSpace(d.PrecedingInvoiceNumber)
	if number == "" || d.CorrectsInvoiceID != "" || (d.Kind != "credit-note" && d.Kind != "corrected-invoice") {
		return model.InvoiceDraft{}, false
	}
	candidates, err := s.store.IssuedInvoicesNumbered(number)
	if err != nil {
		return model.InvoiceDraft{}, false
	}
	var found []model.InvoiceDraft
	for _, c := range candidates {
		sameCustomer := c.CustomerID != "" && c.CustomerID == d.CustomerID ||
			(c.CustomerID == "" || d.CustomerID == "") && foldedText(c.Customer.Name) == foldedText(d.Customer.Name)
		if c.ID == d.ID || !sameCustomer || d.PrecedingInvoiceDate != "" && c.IssueDate != d.PrecedingInvoiceDate ||
			firstNonEmpty(c.Currency, "EUR") != firstNonEmpty(d.Currency, "EUR") || s.correctable(c) != nil {
			continue
		}
		found = append(found, c)
	}
	if len(found) != 1 {
		return model.InvoiceDraft{}, false
	}
	return found[0], true
}

// correctionAdvice points a correction of an invoice in the app to "Stornieren
// oder korrigieren": a Rechnungskorrektur only adds the difference it states
// and is not set off against that invoice. Like every advice it never blocks.
func (s *InvoiceService) correctionAdvice(d model.InvoiceDraft) []model.ValidationIssue {
	if d.Kind != "corrected-invoice" {
		return nil
	}
	original, ok := s.referencedInvoice(d)
	if !ok {
		return nil
	}
	return []model.ValidationIssue{{
		Stage: "advice", RuleID: "APP-CORRECTION-IN-APP", Severity: "information", Field: "precedingInvoiceNumber",
		Message: fmt.Sprintf("Rechnung %s steht in papierleicht. Eine Rechnungskorrektur wird nicht mit ihr verrechnet, die Rechnung bliebe in voller Höhe offen. Willst du sie mindern oder zurücknehmen, öffne sie und wähle „Stornieren oder korrigieren“.", original.Number),
	}}
}

// fileName is the name of an exported or mailed document without extension:
// its name, then its number, e.g. "Stornorechnung-RE-2026-0008". Documents
// before these names were exported as "Rechnung-" or "Gutschrift-".
func fileName(name, number string) string {
	return strings.ReplaceAll(name, " ", "-") + "-" + exportFilename(number)
}
