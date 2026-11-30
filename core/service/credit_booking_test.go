package service

import (
	"encoding/base64"
	"strings"
	"testing"

	"papierleicht.de/core/store"
)

const creditBookingHead = "Datum;Betrag;Währung;Partner;IBAN;Verwendungszweck;Referenz\n"

func importBooking(t *testing.T, s *InvoiceService, line string) PaymentBooking {
	t.Helper()
	if _, err := s.ImportPaymentCSV("DE1", creditBookingHead+line+"\n"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.PaymentBookings()
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	return rows[0]
}

// A credit note paid out by bank is settled, and the booking with it.
func TestBankBookingPaysOutACreditNote(t *testing.T) {
	s, _ := reconciliationService(t)
	credit := issueTestDoc(t, s, "GS-1", "credit-note", "", "50.00")
	b := importBooking(t, s, "2026-10-15;-50,00;EUR;Anderer Name;;Erstattung;r1")
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 1 || len(r.Pending[0].Suggestions) != 1 || r.Pending[0].Suggestions[0].Invoice.ID != credit {
		t.Fatalf("only the credit note fits money going out: %+v %v", r.Pending, err)
	}
	p, err := s.RecordPayment(store.Payment{InvoiceID: credit, Direction: "outgoing", BookingID: b.ID, Source: "csv", Amount: "50.00", Reason: "Erstattung"})
	if err != nil || p.Amount != "50.00" {
		t.Fatalf("%+v %v", p, err)
	}
	if b := balanceOf(t, s, credit); b.State != "bezahlt" || b.Remaining != "0.00" || b.Paid != "50.00" {
		t.Fatalf("%+v", b)
	}
	if r, err = s.ReconcilePayments(); err != nil || len(r.Pending) != 0 {
		t.Fatalf("the booking is used up: %+v %v", r.Pending, err)
	}
}

func TestBankBookingPaysOutACreditNoteInParts(t *testing.T) {
	s, _ := reconciliationService(t)
	credit := issueTestDoc(t, s, "GS-1", "credit-note", "", "50.00")
	b := importBooking(t, s, "2026-10-15;-80,00;EUR;Kunde;;Erstattung;r1")
	if _, err := s.RecordPayment(store.Payment{InvoiceID: credit, Direction: "outgoing", BookingID: b.ID, Source: "csv", Amount: "30.00", Reason: "Erstattung"}); err != nil {
		t.Fatal(err)
	}
	if b := balanceOf(t, s, credit); b.State != "teilbezahlt" || b.Remaining != "20.00" {
		t.Fatalf("%+v", b)
	}
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 1 || r.Pending[0].Remaining != "-50.00" {
		t.Fatalf("%+v %v", r.Pending, err)
	}
}

// Money a customer sends back after a payout opens the credit note again.
func TestIncomingBookingOnACreditNoteReopensIt(t *testing.T) {
	s, _ := reconciliationService(t)
	credit := issueTestDoc(t, s, "GS-1", "credit-note", "", "50.00")
	if _, err := s.RecordPayment(store.Payment{InvoiceID: credit, Direction: "outgoing", Amount: "50.00", Currency: "EUR", Date: "2026-10-01", Source: "manual", Reason: "Auszahlung"}); err != nil {
		t.Fatal(err)
	}
	b := importBooking(t, s, "2026-10-15;50,00;EUR;Kunde;;zurück;r1")
	if p, err := s.RecordPayment(store.Payment{InvoiceID: credit, Direction: "outgoing", BookingID: b.ID, Source: "csv", Reason: "Rückläufer"}); err != nil || p.Amount != "-50.00" {
		t.Fatalf("%+v %v", p, err)
	}
	if b := balanceOf(t, s, credit); b.State != "offen" || b.Remaining != "50.00" {
		t.Fatalf("%+v", b)
	}
}

func TestBankBookingRefundsASuppliersCreditNote(t *testing.T) {
	s := receivedService(t)
	xml := replaceOnce(t, issuedXML(t, s, "xrechnung-cii", "cii"), "<ram:TypeCode>380</ram:TypeCode>", "<ram:TypeCode>381</ram:TypeCode>")
	received, err := s.ImportReceivedInvoice("gutschrift.xml", base64.StdEncoding.EncodeToString([]byte(xml)))
	if err != nil {
		t.Fatal(err)
	}
	credit := received.Invoice.ID
	open := balanceOf(t, s, credit)
	if !open.Credit {
		t.Fatalf("%+v", open)
	}
	b := importBooking(t, s, "2026-10-15;"+strings.Replace(open.Gross, ".", ",", 1)+";EUR;Lieferant;;Erstattung;r1")
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 1 {
		t.Fatal(r, err)
	}
	found := false
	for _, x := range r.Pending[0].Suggestions {
		found = found || x.Invoice.ID == credit
	}
	if !found {
		t.Fatalf("money coming in fits the supplier's credit note: %+v", r.Pending[0].Suggestions)
	}
	if p, err := s.RecordPayment(store.Payment{InvoiceID: credit, Direction: "incoming", BookingID: b.ID, Source: "csv", Reason: "Erstattung"}); err != nil || p.Amount != open.Gross {
		t.Fatalf("%+v %v", p, err)
	}
	if b := balanceOf(t, s, credit); b.State != "bezahlt" || b.Remaining != "0.00" {
		t.Fatalf("%+v", b)
	}
	if r, err = s.ReconcilePayments(); err != nil || len(r.Pending) != 0 {
		t.Fatalf("%+v %v", r.Pending, err)
	}
	report, err := s.FinanceReport("2026-10-01", "2026-10-31")
	if err != nil || report.Expenses.Amount != "-"+open.Gross {
		t.Fatalf("%+v %v", report.Expenses, err)
	}
}

func TestDashboardDoesNotAskToPayASuppliersCreditNote(t *testing.T) {
	in := baseInput()
	in.Overview.Invoices = []store.PaymentBalance{{ID: "c", Direction: "incoming", Credit: true, Currency: "EUR", Remaining: "50.00"}}
	if r := buildDashboard(in, buildFinanceReport(in)); r.Payable.Count != 0 || r.Receivable.Count != 0 {
		t.Fatalf("%+v %+v", r.Payable, r.Receivable)
	}
}
