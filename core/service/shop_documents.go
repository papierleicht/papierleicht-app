package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"papierleicht.de/core/engine"
	"papierleicht.de/core/model"
	"papierleicht.de/core/shops"
)

// Waiting times before the next automatic attempt to send an invoice back.
// A sync the user starts tries again right away.
const (
	shopUploadFirstRetry = 5 * time.Minute
	shopUploadMaxRetry   = 6 * time.Hour
)

// uploadDocuments sends issued invoices of imported orders back to a shop of
// the papierleicht shop interface whose key may upload documents. It runs
// inside begin/end of a sync. Failures stay on the order and never fail the
// sync: the invoice is issued either way.
//
// Holding the document and sending it to the customer are two things for the
// shop: SentAt says it holds the invoice, DeliveredAt that the customer got it.
func (s *ShopService) uploadDocuments(c shops.Connection, credentials shops.Credentials, manual bool) {
	client, ok := s.fetcher.(shops.DocumentClient)
	if !ok || c.Provider != shops.CustomProvider || !slices.Contains(c.Capabilities, shops.CapabilityDocuments) {
		return
	}
	orders, err := s.invoices.store.ShopOrders(c.ID)
	if err != nil {
		return
	}
	for _, o := range orders {
		if s.ctx.Err() != nil {
			return
		}
		if o.InvoiceID == "" {
			continue
		}
		invoice, err := s.invoices.store.Invoice(o.InvoiceID)
		if err != nil || invoice.Status == "draft" || invoice.Number == "" {
			continue
		}
		now := time.Now().UTC()
		upload := shops.DocumentUpload{Number: invoice.Number}
		if o.Upload != nil && o.Upload.Number == invoice.Number {
			upload = *o.Upload
			if upload.SentAt != "" {
				if s.noteShopDelivery(invoice, &upload, o.ShopDeliveries[invoice.Number]) {
					_ = s.invoices.store.RecordShopDocumentUpload(o.ID, o.InvoiceID, upload)
				}
				continue
			}
		}
		// The shop already has it, e.g. when its answer to an earlier upload was
		// lost. One with another content is sent, so that the shop reports it.
		if sum := o.ShopDocumentSums[invoice.Number]; slices.Contains(o.ShopDocuments, invoice.Number) && (sum == "" || sum == s.shopDocumentSum(invoice.ID)) {
			upload.SentAt, upload.Error, upload.RetryAfter = now.Format(time.RFC3339), "", ""
			s.noteShopDelivery(invoice, &upload, o.ShopDeliveries[invoice.Number])
			_ = s.invoices.store.RecordShopDocumentUpload(o.ID, o.InvoiceID, upload)
			continue
		}
		if !manual && upload.RetryAfter != "" {
			if next, err := time.Parse(time.RFC3339, upload.RetryAfter); err == nil && now.Before(next) {
				continue
			}
		}
		doc, err := s.shopDocument(invoice)
		var receipt shops.DocumentReceipt
		if err == nil {
			ctx, cancel := context.WithTimeout(s.ctx, 2*time.Minute)
			receipt, err = client.UploadDocument(ctx, c, credentials, o.ExternalID, doc)
			cancel()
		}
		upload.Attempts++
		if err == nil {
			upload.SentAt, upload.Error, upload.RetryAfter = now.Format(time.RFC3339), "", ""
			upload.Delivery = receipt.Delivery
			s.noteShopDelivery(invoice, &upload, receipt.SentAt)
		} else {
			upload.Error = shopUploadMessage(err)
			upload.RetryAfter = now.Add(shopUploadBackoff(err, upload.Attempts)).Format(time.RFC3339)
		}
		_ = s.invoices.store.RecordShopDocumentUpload(o.ID, o.InvoiceID, upload)
	}
}

// shopDocumentSum is the SHA-256 of the stored PDF, or "" without one.
func (s *ShopService) shopDocumentSum(invoiceID string) string {
	pdf, err := s.invoices.invoicePDF(invoiceID)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(pdf)
	return hex.EncodeToString(sum[:])
}

// noteShopDelivery keeps the first time a shop reports that it sent the
// invoice on to its customer, and notes the invoice as sent so that nobody
// sends it a second time from the app. It happens once: a note the user
// withdraws afterwards stays withdrawn. It reports whether upload changed.
func (s *ShopService) noteShopDelivery(invoice model.InvoiceDraft, upload *shops.DocumentUpload, deliveredAt string) bool {
	if deliveredAt == "" || upload.DeliveredAt != "" {
		return false
	}
	if invoice.MarkedSentAt == "" && s.invoices.store.MarkSentAt(invoice.ID, deliveredAt) != nil {
		return false // The next round tries again.
	}
	upload.DeliveredAt = deliveredAt
	return true
}

// shopDocument collects what the shop receives: the stored PDF and XML of the
// issued invoice, never a fresh rendering.
func (s *ShopService) shopDocument(invoice model.InvoiceDraft) (shops.Document, error) {
	doc := shops.Document{Type: "invoice", Number: invoice.Number, IssuedOn: invoice.IssueDate, Currency: invoice.Currency}
	if invoice.Kind == "credit-note" {
		doc.Type = "credit_note"
	}
	pdf, err := s.invoices.invoicePDF(invoice.ID)
	if err != nil {
		return doc, errors.New("Das PDF der Rechnung ließ sich nicht erstellen.")
	}
	doc.PDF = pdf
	if xml, err := s.invoices.store.Artifact(invoice.ID, "cii-xml"); err == nil {
		doc.XML = xml
	} else if !errors.Is(err, sql.ErrNoRows) {
		return doc, err
	}
	if invoice.IssuerSnapshot == nil {
		return doc, errors.New("Zur Rechnung fehlen die Unternehmensdaten.")
	}
	built, err := s.invoices.engine.Build(invoice, *invoice.IssuerSnapshot)
	if err != nil {
		return doc, errors.New("Der Rechnungsbetrag ließ sich nicht ermitteln.")
	}
	doc.GrossTotal = engine.Totals(built).Gross
	return doc, nil
}

func shopUploadMessage(err error) string {
	var upload *shops.UploadError
	if errors.As(err, &upload) {
		return upload.Error()
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "Der Shop hat nicht rechtzeitig geantwortet. Die Rechnung wird später erneut gesendet."
	}
	return err.Error()
}

// shopUploadBackoff doubles the wait after each failed attempt. Errors only a
// person can fix wait longest; a sync the user starts retries regardless.
func shopUploadBackoff(err error, attempts int) time.Duration {
	var upload *shops.UploadError
	if errors.As(err, &upload) && upload.Permanent {
		return shopUploadMaxRetry
	}
	wait := shopUploadFirstRetry
	for i := 1; i < attempts && wait < shopUploadMaxRetry; i++ {
		wait *= 2
	}
	// A shop that asks for a longer wait gets it, within the same limit.
	if upload != nil {
		wait = max(wait, upload.RetryAfter)
	}
	return min(wait, shopUploadMaxRetry)
}
