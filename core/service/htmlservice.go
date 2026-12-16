package service

import (
	"papierleicht.de/core/model"
	"papierleicht.de/core/pdfinvoice"
)

// InvoiceDocumentHTML never writes a draft or creates an issued artifact.
// Issued invoices always use the immutable XML and saved party snapshots.
func (s *InvoiceService) InvoiceDocumentHTML(d model.InvoiceDraft) (string, error) {
	if d.ID != "" {
		stored, err := s.store.Invoice(d.ID)
		if err != nil {
			return "", err
		}
		if stored.Status != "draft" {
			xml, err := s.store.Artifact(d.ID, "cii-xml")
			if err != nil {
				return "", err
			}
			return pdfinvoice.HTML(xml, stored.IssuerSnapshot, &stored.Customer, pdfinvoice.Options{Enabled: !stored.DisablePaymentQR, HideDetails: stored.HidePaymentQRDetails, Title: sheetTitle(stored)})
		}
	}
	xml, draft, company, err := s.previewInvoiceXML(d)
	if err != nil {
		return "", err
	}
	return pdfinvoice.HTML(xml, &company, &draft.Customer, pdfinvoice.Options{Enabled: !draft.DisablePaymentQR, HideDetails: draft.HidePaymentQRDetails, Title: sheetTitle(draft)})
}

func (s *InvoiceService) InvoicePreviewFonts() string { return pdfinvoice.PreviewFonts() }
