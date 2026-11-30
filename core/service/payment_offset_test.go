package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// A payment settled by offset counts like any other payment on its date: in
// the Voranmeldung under Ist-Versteuerung, in the EÜR and in the finance
// overview. Only the way differs, and the overview says so.
func TestOffsetPaymentCountsLikeAPayment(t *testing.T) {
	results := map[string][3]string{}
	for _, method := range []string{model.PaymentNonCash, model.PaymentOffset} {
		s := selfFilingService(t, "quarterly")
		if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "ist", VATPeriod: "quarterly"}); err != nil {
			t.Fatal(err)
		}
		d := testDraft() // 200 € net at 19 %, delivered 2026-09-09
		d.Customer.Address.Country = "DE"
		d.Number = "RE-VER-1"
		issued, err := s.IssueInvoice(d)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.RecordPayment(store.Payment{InvoiceID: issued.Draft.ID, Direction: "outgoing", Amount: "238.00", Currency: "EUR", Date: "2026-09-30", Source: "manual", Method: method, Reason: "Mit Gegenrechnung ausgeglichen"})
		if err != nil || p.Method != method {
			t.Fatalf("%s: %+v %v", method, p, err)
		}
		vat, err := s.VATReturn("2026-Q3")
		if err != nil {
			t.Fatal(err)
		}
		eur, err := s.EUR(2026)
		if err != nil {
			t.Fatal(err)
		}
		report, err := s.FinanceReport("2026-09-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Inflows.Entries) != 1 {
			t.Fatalf("%s: inflows %+v", method, report.Inflows)
		}
		note := report.Inflows.Entries[0].Note
		if strings.Contains(note, "verrechnet") != (method == model.PaymentOffset) || strings.Contains(note, "bar") {
			t.Fatalf("%s: note %q", method, note)
		}
		results[method] = [3]string{kz(vat.Return.Fields, "81"), kz(eur.EUR.Income, "112"), report.Inflows.Amount}
	}
	if results[model.PaymentOffset] != results[model.PaymentNonCash] || results[model.PaymentOffset] != [3]string{"200", "200.00", "238.00"} {
		t.Fatalf("offset %v, transfer %v", results[model.PaymentOffset], results[model.PaymentNonCash])
	}
}

// An offset is never cash, so it does not count towards the cash limits.
func TestOffsetPaymentIsNoCash(t *testing.T) {
	s := receivedService(t)
	id := issueTestDoc(t, s, "RE-200", "invoice", "", "15000.00")
	if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: "15000.00", Currency: "EUR", Date: "2026-10-01", Source: "manual", Method: model.PaymentOffset, Reason: "Verrechnet"}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CashLimit("outgoing", id); err != nil || n != nil {
		t.Fatalf("notice %+v %v", n, err)
	}
	if n, err := s.CashLimitPreview(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: "15000", Currency: "EUR", Date: "2026-10-02", Source: "manual", Method: model.PaymentOffset}); err != nil || n != nil {
		t.Fatalf("preview %+v %v", n, err)
	}
}
