package service

import (
	"testing"

	"papierleicht.de/core/store"
)

// A Rechnungskorrektur with a negative total is settled by paying the money
// back: the refund is entered as a negative payment. Under Ist-Versteuerung
// that refund lowers the output tax in its period, and the EÜR counts it as
// less income.
func TestRefundOfANegativeCorrectionLowersTaxAndIncome(t *testing.T) {
	s := selfFilingService(t, "quarterly")
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "ist", VATPeriod: "quarterly"}); err != nil {
		t.Fatal(err)
	}
	d := testDraft() // 200 € net at 19 %, delivered 2026-09-09
	d.Customer.Address.Country = "DE"
	d.Number, d.Kind = "RK-1", "corrected-invoice"
	d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "ALT-7", "2026-08-01"
	d.Lines[0].Quantity = "-2"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v %+v", err, issued.Validation.Issues)
	}
	b := balanceOf(t, s, issued.Draft.ID)
	if b.Gross != "-238.00" || b.Overpaid != "238.00" || b.Credit {
		t.Fatalf("before the refund %+v", b)
	}
	if _, err = s.RecordPayment(store.Payment{InvoiceID: issued.Draft.ID, Direction: "outgoing", Amount: "-238.00", Currency: "EUR", Date: "2026-09-30", Source: "manual", Reason: "Erstattung manuell erfasst"}); err != nil {
		t.Fatal(err)
	}
	if b = balanceOf(t, s, issued.Draft.ID); b.Overpaid != "0.00" || b.Remaining != "0.00" || b.State != "bezahlt" {
		t.Fatalf("after the refund %+v", b)
	}
	vat, err := s.VATReturn("2026-Q3")
	if err != nil {
		t.Fatal(err)
	}
	eur, err := s.EUR(2026)
	if err != nil {
		t.Fatal(err)
	}
	if got := [2]string{kz(vat.Return.Fields, "81"), kz(eur.EUR.Income, "112")}; got != [2]string{"-200", "-200.00"} {
		t.Fatalf("Kz 81 and EÜR 112 = %v", got)
	}
}
