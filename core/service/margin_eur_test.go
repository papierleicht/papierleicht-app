package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// marginService sells used cars under § 25a.
func marginService(t *testing.T, basis string) *InvoiceService {
	t.Helper()
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	t.Setenv("E_RECHNUNG_STUDIO_EXPORT_DIR", t.TempDir())
	if _, err = s.SaveCompany(testCompany()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: basis, VATPeriod: "monthly"}); err != nil {
		t.Fatal(err)
	}
	return s
}

func sellCar(t *testing.T, s *InvoiceService, number, price, purchase string) string {
	t.Helper()
	dr := testDraft()
	dr.Number, dr.TaxTreatment = number, "margin-goods"
	dr.Lines = []model.InvoiceLine{{ID: "car", Name: "Gebrauchtwagen", Quantity: "1", Unit: "C62", UnitPrice: price, PurchasePrice: purchase, TaxCategory: "E"}}
	issued, err := s.IssueInvoice(dr)
	if err != nil {
		t.Fatalf("%v: %+v", err, issued.Validation)
	}
	return issued.Draft.ID
}

func payCar(t *testing.T, s *InvoiceService, id, amount, day string) {
	t.Helper()
	if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: day, Source: "manual", Reason: "Zahlung"}); err != nil {
		t.Fatal(err)
	}
}

// eurLines returns the sums of Zeile 15 (Kz 112) and Zeile 17 (Kz 140).
func eurLines(t *testing.T, s *InvoiceService) (net, tax string) {
	t.Helper()
	view, err := s.EUR(2026)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range view.EUR.Income {
		switch f.Kz {
		case "112":
			net = d(f.Amount).StringFixed(2)
		case "140":
			tax = d(f.Amount).StringFixed(2)
		}
	}
	return net, tax
}

// The payments of a margin-scheme sale hold the tax on the margin in
// proportion to the price. After a Skonto the margin is smaller than that
// share; the Anlage EÜR moves the difference from Zeile 17 to Zeile 15.
func TestEURTaxesOnlyTheMarginLeftAfterASkonto(t *testing.T) {
	for _, basis := range []string{"soll", "ist"} {
		s := marginService(t, basis)
		car := sellCar(t, s, "RE-25A-1", "12000", "8000")
		payCar(t, s, car, "11760.00", "2026-10-01")
		if _, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, car, "240.00", "2026-10-02", "Skonto"); err != nil {
			t.Fatal(err)
		}
		// Margin 11,760 − 8,000 = 3,760: 3,159.66 + 600.34. Before, the
		// payment kept 625.89 of tax, the share of a margin of 4,000.
		if net, tax := eurLines(t, s); net != "11159.66" || tax != "600.34" {
			t.Errorf("%s: Zeile 15 %s, Zeile 17 %s; want 11159.66, 600.34", basis, net, tax)
		}
	}
}
