package service

import (
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

// enterByHand records a payment the way "Zahlung erfassen" does.
func enterByHand(t *testing.T, s *InvoiceService, invoiceID, amount, date, method string) store.Payment {
	t.Helper()
	p, err := s.RecordPayment(store.Payment{InvoiceID: invoiceID, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: date, Source: "manual", Method: method, Reason: "Zahlung manuell erfasst"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func importStatement(t *testing.T, s *InvoiceService, lines string) {
	t.Helper()
	if _, err := s.ImportPaymentCSV("DE123", "Datum;Betrag;Währung;Partner;IBAN;Verwendungszweck;Referenz\n"+lines); err != nil {
		t.Fatal(err)
	}
}

func onlyPending(t *testing.T, s *InvoiceService) BookingReview {
	t.Helper()
	r, err := s.ReconcilePayments()
	if err != nil || r.Automatic != 0 || len(r.Pending) != 1 {
		t.Fatalf("reconciliation %+v %v", r, err)
	}
	return r.Pending[0]
}

func TestPaymentByHandGetsItsBooking(t *testing.T) {
	s, id := reconciliationService(t)
	o, _ := s.Payments()
	number := o.Invoices[0].Number
	p := enterByHand(t, s, id, "1000.00", "2026-10-14", "")
	importStatement(t, s, "2026-10-15;1000;EUR;Musterkunde;;"+number+";bank1\n")

	review := onlyPending(t, s)
	if len(review.Recorded) != 1 || review.Recorded[0].PaymentID != p.ID || len(review.Recorded[0].Reasons) != 3 {
		t.Fatalf("recorded %+v", review.Recorded)
	}
	linked, err := s.LinkBookingToPayment(review.Booking.ID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if linked.BookingID != review.Booking.ID || linked.Amount != "1000.00" || linked.Date != "2026-10-14" || linked.Source != "manual" || linked.Method != model.PaymentNonCash {
		t.Fatalf("linked %+v", linked)
	}
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 0 || r.Automatic != 0 {
		t.Fatalf("booking still waits %+v %v", r.Pending, err)
	}
	inv := r.Overview.Invoices[0]
	if inv.State != "bezahlt" || inv.Paid != "1000.00" || len(r.Overview.Payments) != 1 {
		t.Fatalf("invoice %+v, %d payments", inv, len(r.Overview.Payments))
	}
	// The log notes the link and still fits the data.
	if report, err := s.store.VerifyAudit(nil); err != nil || !report.OK {
		t.Fatalf("audit %+v %v", report, err)
	}
	entries, err := s.store.AuditEntries(store.AuditFilter{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		found = found || (e.Action == store.AuditChanged && e.ObjectID == p.ID && e.Reason == store.LinkReason)
	}
	if !found {
		t.Fatal("the link is not in the log")
	}
	// Linking again or another booking to it fails.
	importStatement(t, s, "2026-10-16;1000;EUR;Musterkunde;;"+number+";bank2\n")
	r, _ = s.ReconcilePayments()
	if len(r.Pending) != 1 || len(r.Pending[0].Recorded) != 0 {
		t.Fatalf("a linked payment is offered again %+v", r.Pending)
	}
	if _, err = s.LinkBookingToPayment(r.Pending[0].Booking.ID, p.ID); err == nil {
		t.Fatal("linked twice")
	}
	// Taking the payment back frees its booking again. It waits for a fresh
	// look; the second booking pays the invoice that is open again.
	first := review.Booking.ID
	if err = s.RevokePayment(p.ID, "Falsch erfasst"); err != nil {
		t.Fatal(err)
	}
	r, _ = s.ReconcilePayments()
	if len(r.Pending) != 1 || r.Pending[0].Booking.ID != first || r.Automatic != 1 {
		t.Fatalf("after taking it back: %d pending, %d automatic", len(r.Pending), r.Automatic)
	}
}

// A part entered by hand is never paid a second time by the automatic match.
func TestPartEnteredByHandStopsTheAutomaticMatch(t *testing.T) {
	s, id := reconciliationService(t)
	o, _ := s.Payments()
	number := o.Invoices[0].Number
	p := enterByHand(t, s, id, "400.00", "2026-10-14", "")
	importStatement(t, s, "2026-10-15;400;EUR;Musterkunde;;"+number+";bank1\n")
	review := onlyPending(t, s)
	if len(review.Recorded) != 1 || review.Recorded[0].PaymentID != p.ID {
		t.Fatalf("recorded %+v", review.Recorded)
	}
	if _, err := s.LinkBookingToPayment(review.Booking.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	o, _ = s.Payments()
	if o.Invoices[0].Paid != "400.00" || o.Invoices[0].Remaining != "600.00" {
		t.Fatalf("invoice %+v", o.Invoices[0])
	}
	// The rest still arrives by itself.
	importStatement(t, s, "2026-10-20;600;EUR;Musterkunde;;"+number+";bank2\n")
	r, err := s.ReconcilePayments()
	if err != nil || r.Automatic != 1 || r.Overview.Invoices[0].State != "bezahlt" {
		t.Fatalf("rest %+v %v", r, err)
	}
}

func TestOnlyFittingPaymentsByHandAreLinked(t *testing.T) {
	s, id := reconciliationService(t)
	cash := enterByHand(t, s, id, "100.00", "2026-10-14", model.PaymentCash)
	big := enterByHand(t, s, id, "300.00", "2026-10-14", "")
	old := enterByHand(t, s, id, "50.00", "2026-07-01", "")
	importStatement(t, s, "2026-10-15;100;EUR;Jemand;;Ohne Bezug;bank1\n2026-10-15;-300;EUR;Jemand;;Ohne Bezug;bank2\n")
	r, err := s.ReconcilePayments()
	if err != nil || len(r.Pending) != 2 {
		t.Fatalf("%+v %v", r.Pending, err)
	}
	for _, review := range r.Pending {
		for _, x := range review.Recorded {
			if x.PaymentID == cash.ID || x.PaymentID == old.ID {
				t.Fatalf("offered %+v", x)
			}
		}
		if review.Booking.Data.Amount == 10000 {
			// 300 € do not fit into a booking over 100 €.
			for _, x := range review.Recorded {
				if x.PaymentID == big.ID {
					t.Fatal("a payment over the booking is offered")
				}
			}
			if _, err = s.LinkBookingToPayment(review.Booking.ID, cash.ID); err == nil {
				t.Fatal("cash linked to a bank booking")
			}
			if _, err = s.LinkBookingToPayment(review.Booking.ID, big.ID); err == nil {
				t.Fatal("payment over the booking linked")
			}
		} else if _, err = s.LinkBookingToPayment(review.Booking.ID, big.ID); err == nil {
			// Money that left the account did not pay the customer's invoice.
			t.Fatal("linked against the direction")
		}
	}
}

// One transfer for two invoices entered by hand carries both.
func TestOneBookingForTwoPaymentsByHand(t *testing.T) {
	s, first := reconciliationService(t)
	d := model.NewDraft()
	d.Customer.Name = "Musterkunde"
	d, err := s.store.SaveInvoice(d, "500.00")
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.store.Issue(d.ID, d, "500.00", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
	if err != nil {
		t.Fatal(err)
	}
	a := enterByHand(t, s, first, "1000.00", "2026-10-14", "")
	b := enterByHand(t, s, d.ID, "500.00", "2026-10-14", "")
	importStatement(t, s, "2026-10-15;1500;EUR;Musterkunde;;Sammelzahlung;bank1\n")
	review := onlyPending(t, s)
	if len(review.Recorded) != 2 {
		t.Fatalf("recorded %+v", review.Recorded)
	}
	if _, err = s.LinkBookingToPayment(review.Booking.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	review = onlyPending(t, s)
	if review.Remaining != "500.00" || len(review.Recorded) != 1 || review.Recorded[0].PaymentID != b.ID {
		t.Fatalf("after the first %+v", review)
	}
	if _, err = s.LinkBookingToPayment(review.Booking.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.ReconcilePayments(); len(r.Pending) != 0 {
		t.Fatalf("booking still waits %+v", r.Pending)
	}
}

// A credit note paid out by hand gets the booking of the money going out and
// stays settled.
func TestCreditNotePaidOutByHandGetsItsBooking(t *testing.T) {
	s, _ := reconciliationService(t)
	credit := issueTestDoc(t, s, "GS-1", "credit-note", "", "50.00")
	p := enterByHand(t, s, credit, "50.00", "2026-10-14", "")
	if b := balanceOf(t, s, credit); b.State != "bezahlt" {
		t.Fatalf("paid out by hand %+v", b)
	}
	b := importBooking(t, s, "2026-10-15;-50,00;EUR;Kunde;;Erstattung GS-1;r1")
	review := onlyPending(t, s)
	if len(review.Recorded) != 1 || review.Recorded[0].PaymentID != p.ID {
		t.Fatalf("recorded %+v", review.Recorded)
	}
	if _, err := s.LinkBookingToPayment(b.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if b := balanceOf(t, s, credit); b.State != "bezahlt" || b.Paid != "50.00" || b.Remaining != "0.00" {
		t.Fatalf("after the link %+v", b)
	}
	if r, _ := s.ReconcilePayments(); len(r.Pending) != 0 {
		t.Fatalf("booking still waits %+v", r.Pending)
	}
}

// A supplier invoice paid by transfer and entered by hand gets the booking of
// the money going out.
func TestSupplierInvoicePaidByHandGetsItsBooking(t *testing.T) {
	s := receivedService(t)
	if _, err := s.store.SaveReceived(model.ReceivedInvoice{ID: "er", Inspection: model.ImportInspection{Currency: "EUR", SellerName: "Planbüro Winter", InvoiceNumber: "PB-42", Totals: model.Totals{Gross: "1190.00"}}}, []byte("original")); err != nil {
		t.Fatal(err)
	}
	p, err := s.RecordPayment(store.Payment{InvoiceID: "er", Direction: "incoming", Amount: "1190.00", Currency: "EUR", Date: "2026-12-04", Source: "manual", Reason: "Überwiesen"})
	if err != nil {
		t.Fatal(err)
	}
	importStatement(t, s, "2026-12-05;-1190;EUR;Planbüro Winter GmbH;;Rechnung PB-42;bank1\n")
	review := onlyPending(t, s)
	if len(review.Recorded) != 1 || len(review.Recorded[0].Reasons) != 3 {
		t.Fatalf("recorded %+v", review.Recorded)
	}
	if _, err = s.LinkBookingToPayment(review.Booking.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	r, _ := s.ReconcilePayments()
	if len(r.Pending) != 0 || len(r.Overview.Payments) != 1 || r.Overview.Payments[0].Date != "2026-12-04" {
		t.Fatalf("%+v %+v", r.Pending, r.Overview.Payments)
	}
}
