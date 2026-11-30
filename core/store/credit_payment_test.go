package store

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func creditNoteStore(t *testing.T) (*Store, string) {
	t.Helper()
	s, _ := paymentStore(t)
	d := model.NewDraft()
	d.Currency, d.Kind, d.Number = "EUR", "credit-note", "GS-1"
	d, err := s.SaveInvoice(d, "50.00")
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.Issue(d.ID, d, "50.00", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return s, d.ID
}

func bookingPayment(id, amount string, cents int64) Payment {
	return Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: "2026-10-15", Source: "csv", BookingID: "b1", Reason: "Erstattung",
		Booking: json.RawMessage(fmt.Sprintf(`{"data":{"amount":%d}}`, cents))}
}

func TestACreditNoteTakesMoneyGoingOut(t *testing.T) {
	s, id := creditNoteStore(t)
	if _, err := s.AddPayment(bookingPayment(id, "50.00", 5000)); err == nil {
		t.Fatal("money coming in does not pay out a credit note")
	}
	if _, err := s.AddPayment(bookingPayment(id, "60.00", -5000)); err == nil {
		t.Fatal("more than the booking")
	}
	if _, err := s.AddPayment(bookingPayment(id, "50.00", -5000)); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Invoice(id); err != nil || d.Status != "paid" {
		t.Fatal(d.Status, err)
	}
}

// Up to 1.3 the payment of a credit note took the sign of its booking. Those
// entries stay untouched in the ledger and count the right way round.
func TestOldBankPaymentsOfCreditNotesCountTheRightWayRound(t *testing.T) {
	s, id := creditNoteStore(t)
	if _, err := s.AddPayment(bookingPayment(id, "50.00", -5000)); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", paymentKey).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	old := strings.Replace(raw, `"amount":"50.00"`, `"amount":"-50.00"`, 1)
	if old == raw {
		t.Fatal(raw)
	}
	if _, err := s.db.Exec("UPDATE settings SET value=? WHERE key=?", []byte(old), paymentKey); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE invoices SET status='issued',data=CAST(json_set(data,'$.status','issued','$.paidAt','') AS BLOB) WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err := s.migratePayments(); err != nil {
		t.Fatal(err)
	}
	o, err := s.PaymentOverview()
	if err != nil || o.Payments[0].Amount != "50.00" {
		t.Fatal(o.Payments, err)
	}
	for _, b := range o.Invoices {
		if b.ID == id && (b.State != "bezahlt" || b.Paid != "50.00" || b.Remaining != "0.00") {
			t.Fatalf("%+v", b)
		}
	}
	if d, err := s.Invoice(id); err != nil || d.Status != "paid" {
		t.Fatal(d.Status, err)
	}
	if err := s.db.QueryRow("SELECT value FROM settings WHERE key=?", paymentKey).Scan(&raw); err != nil || raw != old {
		t.Fatal("the ledger itself must not change", raw)
	}
	// The booking is fully used, whatever sign the entry has.
	invoice := o.Invoices[0].ID
	if _, err := s.AddPayment(Payment{InvoiceID: invoice, Direction: "outgoing", Amount: "-10.00", Currency: "EUR", Date: "2026-10-15", Source: "csv", BookingID: "b1", Reason: "x", Booking: json.RawMessage(`{"data":{"amount":-5000}}`)}); err == nil {
		t.Fatal("booking used twice")
	}
}

// Money coming in, booked on a credit note up to 1.3, did not settle it.
func TestACreditNoteWronglyMarkedAsPaidIsOpenAgain(t *testing.T) {
	s, id := creditNoteStore(t)
	raw := `[{"id":"p1","invoiceId":"` + id + `","direction":"outgoing","amount":"50.00","currency":"EUR","date":"2026-10-15","source":"csv","bookingId":"b1","booking":{"data":{"amount":5000}},"createdAt":"2026-10-15T10:00:00Z"}]`
	if _, err := s.db.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", paymentKey, []byte(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE invoices SET status='paid',data=CAST(json_set(data,'$.status','paid','$.paidAt','2026-10-15T10:00:00Z') AS BLOB) WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err := s.migratePayments(); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Invoice(id); err != nil || d.Status != "issued" || d.PaidAt != "" {
		t.Fatal(d.Status, d.PaidAt, err)
	}
}
