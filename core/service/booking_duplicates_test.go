package service

import (
	"encoding/base64"
	"strings"
	"testing"

	"papierleicht.de/core/store"
)

const csvHead = "Datum;Betrag;Währung;Partner;IBAN;Verwendungszweck;Referenz\n"

// The same bank, a second export: other reference column, purpose wrapped
// and spaced differently, account typed with spaces.
func TestOverlappingCSVImportsAreRecognised(t *testing.T) {
	s, _ := reconciliationService(t)
	first := csvHead +
		"2026-10-01;-9,99;EUR;Kaffee Bar;;Kartenzahlung;\n" +
		"2026-10-01;-9,99;EUR;Kaffee Bar;;Kartenzahlung;\n" +
		"2026-10-02;-49,00;EUR;Hosting GmbH;DE02120300000000202051;Rechnung 4711 Oktober;\n"
	if n, err := s.ImportPaymentCSV("DE12 3456", first); err != nil || n != 3 {
		t.Fatalf("two equal lines of one file are two payments: %d %v", n, err)
	}
	second := csvHead +
		"2026-10-01;-9,99;EUR;Kaffee Bar;;Kartenzahlung ;E2E-1\n" +
		"2026-10-01;-9,99;EUR;Kaffee Bar;;Kartenzahlung;E2E-2\n" +
		"2026-10-02;-49,00;EUR;Hosting GmbH;DE02 1203 0000 0000 2020 51;Rechnung  4711\nOktober;E2E-3\n" +
		"2026-10-03;-12,00;EUR;Bäckerei;;Brot;E2E-4\n"
	rows, err := s.PreviewPaymentCSV("de12-3456", second)
	if err != nil {
		t.Fatal(err)
	}
	similar := 0
	for _, b := range rows {
		if b.Similar != "" {
			similar++
		}
		if b.Duplicate {
			t.Fatalf("not an exact repeat: %+v", b)
		}
	}
	if similar != 3 || rows[3].Similar != "" {
		t.Fatalf("similar lines %d: %+v", similar, rows)
	}
	if n, err := s.ImportPaymentCSV("de12-3456", second); err != nil || n != 1 {
		t.Fatalf("only the new line is imported: %d %v", n, err)
	}
	// What the user picks in the preview still goes in.
	third := csvHead + "2026-10-03;-12,00;EUR;Bäckerei;;Brot und Brötchen;\n"
	rows, _ = s.PreviewPaymentCSV("DE123456", third)
	if len(rows) != 1 || rows[0].Similar == "" {
		t.Fatalf("third file %+v", rows)
	}
	if n, err := s.ImportPaymentCSVWith("DE123456", third, []string{rows[0].ID}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	stored, _ := s.PaymentBookings()
	if len(stored) != 5 {
		t.Fatalf("stored %d", len(stored))
	}
	// The copy shows as such, the original does not.
	r, err := s.ReconcilePayments()
	if err != nil {
		t.Fatal(err)
	}
	twins := 0
	for _, v := range r.Pending {
		if v.Twin != nil {
			twins++
			if v.Booking.Data.Description != "Brot und Brötchen" || v.Twin.Data.Description != "Brot" {
				t.Fatalf("twin %+v", v)
			}
		}
	}
	if twins != 1 {
		t.Fatalf("twins %d", twins)
	}
}

// A copy of a booking paying an invoice is never assigned a second time.
func TestCSVCopyIsNotAssignedTwiceAndCanBeRemoved(t *testing.T) {
	s, id := reconciliationService(t)
	o, _ := s.Payments()
	number := o.Invoices[0].Number
	if _, err := s.ImportPaymentCSV("DE1", csvHead+"2026-10-15;400;EUR;Musterkunde;;"+number+";\n"); err != nil {
		t.Fatal(err)
	}
	copyText := csvHead + "2026-10-15;400;EUR;Musterkunde;;Zahlung " + number + ";\n"
	rows, _ := s.PreviewPaymentCSV("DE1", copyText)
	if _, err := s.ImportPaymentCSVWith("DE1", copyText, []string{rows[0].ID}); err != nil {
		t.Fatal(err)
	}
	r, err := s.ReconcilePayments()
	if err != nil {
		t.Fatal(err)
	}
	if r.Automatic != 1 || len(r.Pending) != 1 || r.Pending[0].Twin == nil {
		t.Fatalf("automatic %d pending %+v", r.Automatic, r.Pending)
	}
	o, _ = s.Payments()
	for _, inv := range o.Invoices {
		if inv.ID == id && inv.Remaining != "600.00" {
			t.Fatalf("invoice paid twice: %+v", inv)
		}
	}
	twin := r.Pending[0].Twin.ID
	if err = s.RemovePaymentBooking(twin, "doppelt importiert"); err == nil || !strings.Contains(err.Error(), "zugeordnet") {
		t.Fatalf("the assigned booking was removed: %v", err)
	}
	if err = s.RemovePaymentBooking(r.Pending[0].Booking.ID, " "); err == nil {
		t.Fatal("removed without a reason")
	}
	if err = s.RemovePaymentBooking(r.Pending[0].Booking.ID, "doppelt importiert"); err != nil {
		t.Fatal(err)
	}
	stored, _ := s.PaymentBookings()
	if len(stored) != 1 || stored[0].ID != twin {
		t.Fatalf("stored %+v", stored)
	}
	log, err := s.store.AuditEntries(store.AuditFilter{Object: store.AuditBooking})
	if err != nil || len(log) != 1 || log[0].Action != store.AuditDeleted || log[0].Reason != "doppelt importiert" || !strings.Contains(log[0].Before, number) {
		t.Fatalf("log %+v %v", log, err)
	}
	if err = s.RemovePaymentBooking("missing", "x"); err == nil {
		t.Fatal("removed a missing booking")
	}
}

// Recorded with the defaults, a receipt is paid by bank today; the bank
// statement still links to it, with the day of the booking.
func TestReceiptPaidByBankTakesItsBooking(t *testing.T) {
	s, _ := reconciliationService(t)
	x, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Supplier: "Hosting GmbH", Date: "2026-10-01", PaidDate: "2026-10-20", PaidWith: "bank", Category: "werbung", Gross: "49,00", TaxRate: "19"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportPaymentCSV("DE1", csvHead+"2026-10-02;-49,00;EUR;Hosting GmbH;;Rechnung Oktober;\n2026-10-02;-48,00;EUR;Hosting GmbH;;Andere;\n"); err != nil {
		t.Fatal(err)
	}
	candidates, err := s.BookingsForExpense(x.ID)
	if err != nil || len(candidates) != 1 || candidates[0].Data.Amount != -4900 {
		t.Fatalf("candidates %+v %v", candidates, err)
	}
	r, _ := s.ReconcilePayments()
	offered := false
	for _, v := range r.Pending {
		for _, e := range v.Expenses {
			offered = offered || e.ID == x.ID
		}
	}
	if !offered {
		t.Fatal("receipt not offered on the payments page")
	}
	paid, err := s.AssignBookingToExpense(candidates[0].ID, x.ID)
	if err != nil {
		t.Fatal(err)
	}
	if paid.PaidDate != "2026-10-02" || paid.BookingID != candidates[0].ID {
		t.Fatalf("paid %+v", paid)
	}
	if again, _ := s.BookingsForExpense(x.ID); len(again) != 0 {
		t.Fatalf("a linked receipt still takes bookings: %+v", again)
	}
	cash, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Supplier: "Kiosk", Date: "2026-10-02", PaidDate: "2026-10-02", PaidWith: "cash", Category: "werbung", Gross: "48,00", TaxRate: "19"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.AssignBookingToExpense(candidates[0].ID, cash.ID); err == nil {
		t.Fatal("a cash receipt took a bank booking")
	}
}

func TestReceivedTestFileDeletesInOneStep(t *testing.T) {
	s, err := NewInvoiceService(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	result, err := s.ImportReceivedInvoice("test.pdf", base64.StdEncoding.EncodeToString(receivedTestPDF(false)))
	if err != nil {
		t.Fatal(err)
	}
	id := result.Invoice.ID
	if err = s.DeleteReceived(id, "", "test.pdf", true); err == nil {
		t.Fatal("deleted without a reason")
	}
	if err = s.DeleteReceived(id, "Testdatei", "anders.pdf", true); err == nil {
		t.Fatal("deleted with the wrong filename")
	}
	if err = s.DeleteReceived(id, "Testdatei", "test.pdf", false); err == nil {
		t.Fatal("deleted without confirmation")
	}
	if err = s.DeleteReceived(id, "Testdatei", " test.pdf ", true); err != nil {
		t.Fatal(err)
	}
	items, _ := s.ListReceivedInvoices()
	if len(items) != 0 {
		t.Fatalf("still listed: %+v", items)
	}
	log, _ := s.store.AuditEntries(store.AuditFilter{Object: store.AuditReceived})
	if len(log) == 0 || log[0].Action != store.AuditDeleted || !strings.HasPrefix(log[0].Reason, "Testdatei") {
		t.Fatalf("log %+v", log)
	}
}

// A till receipt typed in twice is noticed before it is saved again.
func TestSimilarExpensesFindsAReceiptTypedTwice(t *testing.T) {
	s, _ := reconciliationService(t)
	first, err := s.SaveExpense(ExpenseUpload{Expense: store.Expense{Supplier: "Bäckerei Schulz GmbH", Date: "2026-11-20", PaidDate: "2026-11-20", PaidWith: "cash", Category: "werbung", Gross: "12,50", TaxRate: "7", DocumentNumber: "Bon 4711"}})
	if err != nil {
		t.Fatal(err)
	}
	same := store.Expense{Supplier: "baeckerei schulz", Date: "2026-11-20", Gross: "12.50"}
	if got, err := s.SimilarExpenses(same); err != nil || len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("same day: %+v %v", got, err)
	}
	// Typed with another date, but the receipt number gives it away.
	if got, _ := s.SimilarExpenses(store.Expense{Supplier: "Bäckerei Schulz", Date: "2026-11-21", Gross: "12,50", DocumentNumber: "BON-4711"}); len(got) != 1 {
		t.Fatalf("same number: %+v", got)
	}
	for name, other := range map[string]store.Expense{
		"other amount":   {Supplier: "Bäckerei Schulz", Date: "2026-11-20", Gross: "12,60"},
		"other supplier": {Supplier: "Kiosk", Date: "2026-11-20", Gross: "12,50"},
		"other day":      {Supplier: "Bäckerei Schulz", Date: "2026-11-21", Gross: "12,50"},
		"itself":         first,
	} {
		if got, _ := s.SimilarExpenses(other); len(got) != 0 {
			t.Fatalf("%s: %+v", name, got)
		}
	}
	if _, err = s.CancelExpense(first.ID, "Test"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SimilarExpenses(same); len(got) != 0 {
		t.Fatalf("a cancelled receipt still counts: %+v", got)
	}
}
