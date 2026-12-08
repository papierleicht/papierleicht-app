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
	if original.Status == "draft" || original.Kind != "invoice" {
		return model.InvoiceView{}, errors.New("Eine Korrekturgutschrift kannst du nur für eine ausgestellte Rechnung erstellen.")
	}
	// A remainder invoice states only what is left, so its credit note is an
	// ordinary one. Taken back in full, it frees the advances it took over. A final
	// invoice deducts the advances in the document; its credit note would have to
	// repeat them.
	if original.FinalBilling != nil && original.FinalBilling.Mode != model.FinalModeRemainder {
		return model.InvoiceView{}, errors.New("Eine Schlussrechnung lässt sich noch nicht mit einer Korrekturgutschrift zurücknehmen.")
	}
	if original.AdvancePayment {
		links, _, err := s.store.InvoiceLinks(id)
		if err != nil {
			return model.InvoiceView{}, err
		}
		if len(links.TakenOverBy) > 0 {
			return model.InvoiceView{}, fmt.Errorf("Die Anzahlungsrechnung ist in Rechnung %s enthalten. Eine Korrekturgutschrift ist nicht möglich, solange diese Rechnung gilt.", strings.Join(links.TakenOverBy, ", "))
		}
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
	draft.IssueDate = time.Now().Format("2006-01-02")
	draft.DueDate, draft.PaymentTerms, draft.PaymentReference = "", "", ""
	draft.PaymentTerms = "Erstattung oder Verrechnung nach Vereinbarung."
	draft.Notes = fmt.Sprintf("Rechnungskorrektur zu Rechnung %s vom %s.", original.Number, original.IssueDate)
	draft.Lines = append([]model.InvoiceLine(nil), original.Lines...)
	draft.Adjustments = append([]model.InvoiceAdjustment(nil), original.Adjustments...)
	return s.SaveInvoice(draft)
}
