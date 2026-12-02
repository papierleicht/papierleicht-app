package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/shops"
)

type uploadCall struct {
	orderID string
	doc     shops.Document
}

// fakeDocumentShop is a shop of the papierleicht shop interface.
type fakeDocumentShop struct {
	*fakeShopFetcher
	capabilities []string
	uploads      []uploadCall
	uploadErr    error
	receipt      shops.DocumentReceipt
}

func (f *fakeDocumentShop) CustomManifest(context.Context, shops.Connection, shops.Credentials) (shops.Manifest, error) {
	return shops.Manifest{API: "papierleicht-shop", Versions: []string{"1"}, Capabilities: f.capabilities}, nil
}

func (f *fakeDocumentShop) UploadDocument(_ context.Context, _ shops.Connection, _ shops.Credentials, orderID string, doc shops.Document) (shops.DocumentReceipt, error) {
	f.uploads = append(f.uploads, uploadCall{orderID, doc})
	return f.receipt, f.uploadErr
}

func customShopFixture(t *testing.T) (*ShopService, *fakeDocumentShop) {
	t.Helper()
	s, f, _, _ := shopServiceFixture(t)
	shop := &fakeDocumentShop{fakeShopFetcher: f, capabilities: []string{shops.CapabilityDocuments, shops.CapabilityReadOrders}}
	s.fetcher = shop
	return s, shop
}

func customConnection() shops.Connection {
	return shops.Connection{Provider: shops.CustomProvider, Label: "Eigener Shop", URL: "https://shop.example/api/papierleicht", ImportFrom: "2026-01-01", AutoCreateDrafts: true}
}

func customCredentials() shops.Credentials { return shops.Credentials{APIKey: "key_secret"} }

func TestCustomShopWaitsForReleaseAndGetsTheIssuedInvoice(t *testing.T) {
	s, shop := customShopFixture(t)
	o := shopOrderFixture()
	o.ExternalID = "d660f1eb-6d52-4142-ae4e-935c10cf195d"
	o.Status, o.AwaitingRelease = "pending", true
	shop.orders = []shops.Order{o}
	c, err := s.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Capabilities) != 2 {
		t.Fatalf("capabilities: %+v", c.Capabilities)
	}
	overview, _ := s.Overview()
	if len(overview.Orders) != 1 || overview.Orders[0].InvoiceID != "" {
		t.Fatalf("draft before release: %+v", overview.Orders)
	}
	if _, err := s.CreateInvoice(overview.Orders[0].ID); err == nil || !strings.Contains(err.Error(), "noch nicht zur Rechnung frei") {
		t.Fatalf("manual draft before release: %v", err)
	}

	// Paid in the shop: now it is released and becomes a prepaid draft.
	o.Status, o.AwaitingRelease, o.Paid, o.UpdatedAt = "paid", false, true, "2026-09-10T10:00:00Z"
	shop.orders = []shops.Order{o}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	overview, _ = s.Overview()
	order := overview.Orders[0]
	if order.InvoiceID == "" || order.ReviewReason != "" || len(shop.uploads) != 0 {
		t.Fatalf("after release: %+v uploads=%d", order, len(shop.uploads))
	}
	draft, err := s.invoices.store.Invoice(order.InvoiceID)
	if err != nil || draft.PrepaidAmount != "238.00" {
		t.Fatalf("draft: %+v %v", draft, err)
	}
	draft.DeliveryDate = "2026-09-10"
	issued, err := s.invoices.IssueInvoice(draft)
	if err != nil {
		t.Fatal(err)
	}

	shop.receipt = shops.DocumentReceipt{Delivery: shops.DeliveryShop}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	if len(shop.uploads) != 1 {
		t.Fatalf("uploads: %d", len(shop.uploads))
	}
	up := shop.uploads[0]
	if up.orderID != o.ExternalID || up.doc.Type != "invoice" || up.doc.Number != issued.Draft.Number || up.doc.GrossTotal != "238.00" ||
		up.doc.Currency != "EUR" || up.doc.IssuedOn != issued.Draft.IssueDate || !bytes.HasPrefix(up.doc.PDF, []byte("%PDF-")) || len(up.doc.XML) == 0 {
		t.Fatalf("document: %+v (pdf %d bytes)", up.doc, len(up.doc.PDF))
	}
	stored, _ := s.invoices.store.ShopOrder(order.ID)
	if stored.Upload == nil || stored.Upload.SentAt == "" || stored.Upload.Number != issued.Draft.Number {
		t.Fatalf("upload state: %+v", stored.Upload)
	}
	// The shop holds the invoice and will send it; the customer has nothing yet.
	if sent, _ := s.invoices.store.Invoice(order.InvoiceID); stored.Upload.Delivery != shops.DeliveryShop || stored.Upload.DeliveredAt != "" || sent.MarkedSentAt != "" {
		t.Fatalf("before the shop sent it: %+v marked=%q", stored.Upload, sent.MarkedSentAt)
	}

	// The shop now lists the document; that is no change of the order.
	o.ShopDocuments = []string{issued.Draft.Number}
	o.UpdatedAt = "2026-09-11T10:00:00Z"
	shop.orders = []shops.Order{o}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	stored, _ = s.invoices.store.ShopOrder(order.ID)
	if len(shop.uploads) != 1 || stored.ReviewReason != "" || stored.Upload == nil || stored.Upload.SentAt == "" || stored.Upload.DeliveredAt != "" {
		t.Fatalf("after shop listed it: uploads=%d %+v", len(shop.uploads), stored)
	}

	// The shop reports that the customer got it: the invoice counts as sent,
	// with the shop's time, and the order still needs no review.
	o.ShopDeliveries = map[string]string{issued.Draft.Number: "2026-09-11T10:05:00Z"}
	o.UpdatedAt = "2026-09-11T10:05:00Z"
	shop.orders = []shops.Order{o}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	stored, _ = s.invoices.store.ShopOrder(order.ID)
	sent, _ := s.invoices.store.Invoice(order.InvoiceID)
	if len(shop.uploads) != 1 || stored.ReviewReason != "" || stored.Upload.DeliveredAt != "2026-09-11T10:05:00Z" || sent.MarkedSentAt != "2026-09-11T10:05:00Z" {
		t.Fatalf("after shop sent it: uploads=%d %+v marked=%q", len(shop.uploads), stored, sent.MarkedSentAt)
	}

	// It is noted once: withdrawing the note in the app is not undone by the next poll.
	if err := s.invoices.MarkInvoiceSent(order.InvoiceID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	if sent, _ = s.invoices.store.Invoice(order.InvoiceID); sent.MarkedSentAt != "" {
		t.Fatalf("note came back: %q", sent.MarkedSentAt)
	}
}

func TestCustomShopUploadRetriesAndStopsForReadOnlyKeys(t *testing.T) {
	s, shop := customShopFixture(t)
	o := shopOrderFixture()
	o.Paid = true
	shop.orders = []shops.Order{o}
	shop.uploadErr = &shops.UploadError{Status: 503}
	c, err := s.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	overview, _ := s.Overview()
	draft, _ := s.invoices.store.Invoice(overview.Orders[0].InvoiceID)
	draft.DeliveryDate = "2026-09-10"
	if _, err := s.invoices.IssueInvoice(draft); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Sync(c.ID); err != nil {
		t.Fatalf("a failed upload must not fail the sync: %v", err)
	}
	stored, _ := s.invoices.store.ShopOrder(overview.Orders[0].ID)
	if len(shop.uploads) != 1 || stored.Upload == nil || stored.Upload.SentAt != "" || stored.Upload.Attempts != 1 || stored.Upload.RetryAfter == "" {
		t.Fatalf("failed upload: %+v", stored.Upload)
	}
	// The background round waits for RetryAfter; a sync of the user retries.
	if _, err := s.sync(c.ID, false); err != nil || len(shop.uploads) != 1 {
		t.Fatalf("background retried too early: %d %v", len(shop.uploads), err)
	}
	shop.uploadErr = nil
	if _, err := s.Sync(c.ID); err != nil || len(shop.uploads) != 2 {
		t.Fatalf("manual retry: %d %v", len(shop.uploads), err)
	}
	stored, _ = s.invoices.store.ShopOrder(overview.Orders[0].ID)
	if stored.Upload.SentAt == "" || stored.Upload.Error != "" || stored.Upload.Attempts != 2 {
		t.Fatalf("after retry: %+v", stored.Upload)
	}

	// A key without the right to upload never sends anything.
	s2, shop2 := customShopFixture(t)
	shop2.capabilities = []string{shops.CapabilityReadOrders}
	shop2.orders = []shops.Order{o}
	c2, err := s2.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	overview, _ = s2.Overview()
	draft, _ = s2.invoices.store.Invoice(overview.Orders[0].InvoiceID)
	draft.DeliveryDate = "2026-09-10"
	if _, err := s2.invoices.IssueInvoice(draft); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Sync(c2.ID); err != nil || len(shop2.uploads) != 0 {
		t.Fatalf("read-only key uploaded: %d %v", len(shop2.uploads), err)
	}
}

func TestIssuingAnInvoiceNotifiesListeners(t *testing.T) {
	s, shop := customShopFixture(t)
	o := shopOrderFixture()
	o.Paid = true
	shop.orders = []shops.Order{o}
	if _, err := s.Connect(customConnection(), customCredentials()); err != nil {
		t.Fatal(err)
	}
	var got []string
	s.invoices.OnIssued(func(id string) { got = append(got, id) })
	overview, _ := s.Overview()
	draft, _ := s.invoices.store.Invoice(overview.Orders[0].InvoiceID)
	draft.DeliveryDate = "2026-09-10"
	issued, err := s.invoices.IssueInvoice(draft)
	if err != nil || len(got) != 1 || got[0] != issued.Draft.ID {
		t.Fatalf("listeners: %v %v", got, err)
	}
}

func TestShopDeliveryDayBecomesTheDeliveryDate(t *testing.T) {
	s, shop := customShopFixture(t)
	// Delivered before the first poll, e.g. a download: the draft is complete.
	digital := shopOrderFixture()
	digital.ExternalID, digital.Number, digital.CustomerExternalID = "digital-1", "BEST-D1", "d1"
	digital.Paid, digital.FulfilledOn = true, "2026-09-10"
	// Paid, to be shipped later: nobody knows the delivery date yet.
	parcel := shopOrderFixture()
	parcel.ExternalID, parcel.Number, parcel.CustomerExternalID = "parcel-1", "BEST-P1", "p1"
	parcel.Paid = true
	shop.orders = []shops.Order{digital, parcel}
	c, err := s.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	drafts := func() map[string]model.InvoiceDraft {
		t.Helper()
		overview, _ := s.Overview()
		out := map[string]model.InvoiceDraft{}
		for _, o := range overview.Orders {
			if o.InvoiceID == "" || o.ReviewReason != "" {
				t.Fatalf("order %s: %+v", o.Number, o)
			}
			d, err := s.invoices.store.Invoice(o.InvoiceID)
			if err != nil {
				t.Fatal(err)
			}
			out[o.Number] = d
		}
		return out
	}
	got := drafts()
	if got["BEST-D1"].DeliveryDate != "2026-09-10" || got["BEST-P1"].DeliveryDate != "" {
		t.Fatalf("first drafts: %q %q", got["BEST-D1"].DeliveryDate, got["BEST-P1"].DeliveryDate)
	}
	// The digital invoice needs nothing but issuing.
	issued, err := s.invoices.IssueInvoice(got["BEST-D1"])
	if err != nil {
		t.Fatal(err)
	}

	// The parcel left: its draft gets the day, and that is no change to review.
	// A later day for the issued invoice changes nothing.
	parcel.FulfilledOn, parcel.UpdatedAt = "2026-09-12", "2026-09-12T08:00:00Z"
	digital.FulfilledOn, digital.UpdatedAt = "2026-09-13", "2026-09-13T08:00:00Z"
	shop.orders = []shops.Order{digital, parcel}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	got = drafts()
	if got["BEST-P1"].DeliveryDate != "2026-09-12" || got["BEST-D1"].DeliveryDate != "2026-09-10" || got["BEST-D1"].Number != issued.Draft.Number {
		t.Fatalf("after delivery: parcel %q digital %q", got["BEST-P1"].DeliveryDate, got["BEST-D1"].DeliveryDate)
	}

	// A draft that has a day keeps it, whoever put it there.
	parcel.FulfilledOn, parcel.UpdatedAt = "2026-09-14", "2026-09-14T08:00:00Z"
	shop.orders = []shops.Order{parcel}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	if got = drafts(); got["BEST-P1"].DeliveryDate != "2026-09-12" {
		t.Fatalf("day replaced: %q", got["BEST-P1"].DeliveryDate)
	}
}

// Another document under the number of the invoice is no transfer.
func TestCustomShopReportsAnotherDocumentOfTheSameNumber(t *testing.T) {
	s, shop := customShopFixture(t)
	o := shopOrderFixture()
	o.Paid = true
	shop.orders = []shops.Order{o}
	c, err := s.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	overview, _ := s.Overview()
	draft, _ := s.invoices.store.Invoice(overview.Orders[0].InvoiceID)
	draft.DeliveryDate = "2026-09-10"
	issued, err := s.invoices.IssueInvoice(draft)
	if err != nil {
		t.Fatal(err)
	}
	o.ShopDocuments = []string{issued.Draft.Number}
	o.ShopDocumentSums = map[string]string{issued.Draft.Number: strings.Repeat("0", 64)}
	o.ShopDeliveries = map[string]string{issued.Draft.Number: "2026-09-11T09:00:00Z"}
	o.UpdatedAt = "2026-09-11T10:00:00Z"
	shop.orders = []shops.Order{o}
	shop.uploadErr = &shops.UploadError{Status: 409, Permanent: true}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.invoices.store.ShopOrder(overview.Orders[0].ID)
	if len(shop.uploads) != 1 || stored.Upload == nil || stored.Upload.SentAt != "" {
		t.Fatalf("hidden: uploads=%d %+v", len(shop.uploads), stored.Upload)
	}
	// What the shop sent under that number was another document.
	if sent, _ := s.invoices.store.Invoice(issued.Draft.ID); stored.Upload.DeliveredAt != "" || sent.MarkedSentAt != "" {
		t.Fatalf("another document counted as sent: %+v marked=%q", stored.Upload, sent.MarkedSentAt)
	}
	// With the same content it is there already.
	pdf, _ := s.invoices.invoicePDF(issued.Draft.ID)
	sum := sha256.Sum256(pdf)
	o.ShopDocumentSums = map[string]string{issued.Draft.Number: hex.EncodeToString(sum[:])}
	o.UpdatedAt = "2026-09-12T10:00:00Z"
	shop.orders = []shops.Order{o}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	if stored, _ = s.invoices.store.ShopOrder(overview.Orders[0].ID); len(shop.uploads) != 1 || stored.Upload.SentAt == "" {
		t.Fatalf("not recognised: uploads=%d %+v", len(shop.uploads), stored.Upload)
	}
}

func TestIssuingOnlyAsksShopsThatTakeInvoicesBack(t *testing.T) {
	s, shop := customShopFixture(t)
	if _, err := s.Connect(shopConnectionFixture(), shopCredentialsFixture()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Connect(customConnection(), customCredentials()); err != nil {
		t.Fatal(err)
	}
	shop.calls = 0
	s.round(true)
	if shop.calls != 1 {
		t.Fatalf("shops asked after issuing: %d", shop.calls)
	}
	shop.calls = 0
	s.round(false)
	if shop.calls != 2 {
		t.Fatalf("shops asked in a regular round: %d", shop.calls)
	}
}

func TestInvoiceTheShopHoldsCannotBeDeleted(t *testing.T) {
	s, shop := customShopFixture(t)
	shop.orders = []shops.Order{shopOrderFixture()}
	c, err := s.Connect(customConnection(), customCredentials())
	if err != nil {
		t.Fatal(err)
	}
	overview, _ := s.Overview()
	draft, err := s.invoices.store.Invoice(overview.Orders[0].InvoiceID)
	if err != nil {
		t.Fatal(err)
	}
	draft.DeliveryDate = "2026-09-10"
	issued, err := s.invoices.IssueInvoice(draft)
	if err != nil {
		t.Fatal(err)
	}
	// Nobody has it yet: a failed upload is no trace.
	shop.uploadErr = &shops.UploadError{Status: 503}
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	if check, err := s.invoices.InvoiceDeletionCheck(issued.Draft.ID); err != nil || !check.Allowed {
		t.Fatalf("before the upload: %+v %v", check, err)
	}
	shop.uploadErr = nil
	if _, err := s.Sync(c.ID); err != nil {
		t.Fatal(err)
	}
	check, err := s.invoices.InvoiceDeletionCheck(issued.Draft.ID)
	if err != nil || check.Allowed || len(check.Blockers) != 1 || !strings.Contains(check.Blockers[0], "in deinem Shop") {
		t.Fatalf("after the upload: %+v %v", check, err)
	}
	if _, err := s.invoices.DeleteIssuedInvoice(issued.Draft.ID, "Versehen"); err == nil || !strings.Contains(err.Error(), "in deinem Shop") {
		t.Fatalf("deleted: %v", err)
	}
}
