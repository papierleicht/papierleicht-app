package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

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
	// Unchanged, the credit note takes the remainder invoice back; the user may
	// mark it as a cut instead (see model.RemainderEffect).
	draft.RemainderEffect = ""
	if original.FinalBilling != nil && original.FinalBilling.Mode == model.FinalModeRemainder {
		draft.RemainderEffect = model.RemainderCancel
	}
	draft.IssueDate = time.Now().Format("2006-01-02")
	draft.DueDate, draft.PaymentTerms, draft.PaymentReference = "", "", ""
	draft.PaymentTerms = "Erstattung oder Verrechnung nach Vereinbarung."
	draft.Notes = fmt.Sprintf("Rechnungskorrektur zu Rechnung %s vom %s.", original.Number, original.IssueDate)
	draft.Lines = append([]model.InvoiceLine(nil), original.Lines...)
	draft.Adjustments = append([]model.InvoiceAdjustment(nil), original.Adjustments...)
	return s.SaveInvoice(draft)
}

// correctable says why a credit note cannot correct this invoice, or nil.
func (s *InvoiceService) correctable(original model.InvoiceDraft) error {
	if original.Status == "draft" || original.Kind != "invoice" {
		return errors.New("Eine Korrekturgutschrift kannst du nur für eine ausgestellte Rechnung erstellen.")
	}
	// A remainder invoice states only what is left, so its credit note is an
	// ordinary one. Taken back in full, it frees the advances it took over. A final
	// invoice deducts the advances in the document; its credit note would have to
	// repeat them.
	if original.FinalBilling != nil && original.FinalBilling.Mode != model.FinalModeRemainder {
		return errors.New("Eine Schlussrechnung lässt sich noch nicht mit einer Korrekturgutschrift zurücknehmen.")
	}
	if original.AdvancePayment {
		links, _, err := s.store.InvoiceLinks(original.ID)
		if err != nil {
			return err
		}
		if len(links.TakenOverBy) > 0 {
			return fmt.Errorf("Die Anzahlungsrechnung ist in Rechnung %s enthalten. Eine Korrekturgutschrift ist nicht möglich, solange diese Rechnung gilt.", strings.Join(links.TakenOverBy, ", "))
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
