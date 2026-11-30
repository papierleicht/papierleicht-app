package app

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/service"
)

// Copies of the core's test helpers for the desktop's own tests.

type ExpenseUpload = service.ExpenseUpload

func testCompany() model.Company {
	return model.Company{Name: "Muster GmbH", ContactName: "Max Mustermann", Email: "rechnung@example.de", VATID: "DE123456789", IBAN: "DE89370400440532013000", BIC: "COBADEFFXXX", BankName: "Musterbank", Address: model.Address{Street: "Musterweg 1", Postcode: "10115", City: "Berlin", Country: "DE"}}
}

func testDraft() model.InvoiceDraft {
	d := model.NewDraft()
	d.Number = "TEST-2026-001"
	d.IssueDate = "2026-09-09"
	d.DeliveryDate = "2026-09-09"
	d.DueDate = "2026-09-23"
	d.PaymentTerms = "Zahlbar innerhalb von 14 Tagen."
	d.Customer = model.Customer{Name: "Beispielkunde AG", Email: "kunde@example.eu", VATID: "FR40303265045", Address: model.Address{Street: "Rue Exemple 2", Postcode: "75001", City: "Paris", Country: "FR"}}
	d.Lines = []model.InvoiceLine{{ID: "1", Name: "Beratung", Quantity: "2", Unit: "HUR", UnitPrice: "100.00", TaxRate: "19", TaxCategory: "S"}}
	return d
}

func issueNumbered(t *testing.T, s *InvoiceService, number string) model.InvoiceView {
	t.Helper()
	d := testDraft()
	d.Number = number
	view, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func newTestService(t *testing.T) *InvoiceService {
	t.Helper()
	s, err := service.NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	return s
}
