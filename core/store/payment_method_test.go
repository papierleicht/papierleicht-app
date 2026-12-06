package store

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

// issuedWithMeans issues an invoice over 1000.00 EUR that names a payment means.
func issuedWithMeans(t *testing.T, s *Store, means string, snapshot *model.Company) string {
	t.Helper()
	d := model.NewDraft()
	d.Currency, d.DueDate, d.PaymentMeansCode, d.IssuerSnapshot = "EUR", "2099-01-01", means, snapshot
	d, err := s.SaveInvoice(d, "1000.00")
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.Issue(d.ID, d, "1000.00", func(model.InvoiceDraft) ([]byte, []byte, error) { return []byte("xml"), []byte("pdf"), nil })
	if err != nil {
		t.Fatal(err)
	}
	return d.ID
}

func verifyClean(t *testing.T, s *Store) {
	t.Helper()
	report, err := s.VerifyAudit(nil)
	if err != nil || !report.OK {
		t.Fatalf("audit %+v %v", report, err)
	}
}

func TestPaymentCashDecidesFromMethodThenFromTheInvoice(t *testing.T) {
	for _, c := range []struct {
		name                 string
		p                    Payment
		means                string
		wantCash, wantDerive bool
	}{
		{"explicit cash wins over means", Payment{Source: "manual", Method: model.PaymentCash}, "58", true, false},
		{"explicit non-cash wins over cash means", Payment{Source: "manual", Method: model.PaymentNonCash}, "10", false, false},
		{"older manual payment on a cash invoice", Payment{Source: "manual"}, "10", true, true},
		{"older manual payment on a transfer invoice", Payment{Source: "manual"}, "58", false, true},
		{"older manual payment, means unknown", Payment{Source: "manual"}, "", false, true},
		{"older bank payment on a cash invoice", Payment{Source: "bank"}, "10", false, true},
		{"older shop payment on a cash invoice", Payment{Source: "shop"}, "10", false, true},
	} {
		cash, derived := PaymentCash(c.p, c.means)
		if cash != c.wantCash || derived != c.wantDerive {
			t.Errorf("%s: cash %v derived %v", c.name, cash, derived)
		}
	}
}

func TestNewPaymentsRecordTheirMethod(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cashInvoice := issuedWithMeans(t, s, "10", nil)
	transfer := issuedWithMeans(t, s, "58", nil)
	// The company default of the day counts when the invoice names none.
	byDefault := issuedWithMeans(t, s, "", &model.Company{PaymentMeansCode: "10"})

	add := func(p Payment) Payment {
		t.Helper()
		p.Direction, p.Currency, p.Date, p.Reason = "outgoing", "EUR", "2026-10-15", "Test"
		if p.Source == "" {
			p.Source = "manual"
		}
		got, err := s.AddPayment(p)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := add(Payment{InvoiceID: cashInvoice, Amount: "100"}); got.Method != model.PaymentCash {
		t.Fatalf("manual payment on a cash invoice: %q", got.Method)
	}
	if got := add(Payment{InvoiceID: cashInvoice, Amount: "100", Method: model.PaymentNonCash}); got.Method != model.PaymentNonCash {
		t.Fatalf("the user's choice was replaced: %q", got.Method)
	}
	if got := add(Payment{InvoiceID: transfer, Amount: "100"}); got.Method != model.PaymentNonCash {
		t.Fatalf("manual payment on a transfer invoice: %q", got.Method)
	}
	if got := add(Payment{InvoiceID: transfer, Amount: "100", Method: model.PaymentCash}); got.Method != model.PaymentCash {
		t.Fatalf("cash on a transfer invoice: %q", got.Method)
	}
	for _, bad := range []Payment{
		{InvoiceID: transfer, Amount: "1", Source: "manual", Method: "card"},
		{InvoiceID: transfer, Amount: "1", Source: "bank", Method: model.PaymentCash},
	} {
		bad.Direction, bad.Currency, bad.Date, bad.Reason = "outgoing", "EUR", "2026-10-15", "Test"
		if _, err := s.AddPayment(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}

	// The quick way follows the invoice, the company default included.
	if err := s.SetPaid(byDefault, true); err != nil {
		t.Fatal(err)
	}
	o, err := s.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range o.Payments {
		if p.InvoiceID == byDefault && (p.Method != model.PaymentCash || o.Methods[p.ID] != (PaymentMethod{Cash: true})) {
			t.Fatalf("marked as paid: %+v %+v", p, o.Methods[p.ID])
		}
	}
	for _, b := range o.Invoices {
		want := map[string]string{cashInvoice: "10", transfer: "58", byDefault: "10"}[b.ID]
		if b.MeansCode != want {
			t.Fatalf("means of %s: %q, want %q", b.ID, b.MeansCode, want)
		}
	}
	verifyClean(t, s)
}

// Entries written before payments had a method must keep their hashes: the
// field is left out of the JSON when empty, so their sums are what an older
// program computed.
func TestOlderPaymentsKeepTheirAuditHashes(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := issuedWithMeans(t, s, "10", nil)
	// What an older program wrote: a manual payment without a method.
	older := Payment{ID: "pay-older", InvoiceID: id, Direction: "outgoing", Amount: "300.00", Currency: "EUR", Date: "2026-09-01", Source: "manual", Reason: "Bar erhalten", CreatedAt: "2026-09-01T10:00:00Z"}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.writePayments(tx, []Payment{older}); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	// The sum the older program logged had no method field at all.
	type olderPayment struct {
		ID               string          `json:"id"`
		InvoiceID        string          `json:"invoiceId"`
		Direction        string          `json:"direction"`
		Amount           string          `json:"amount"`
		Currency         string          `json:"currency"`
		Date             string          `json:"date"`
		Source           string          `json:"source"`
		BookingID        string          `json:"bookingId"`
		Booking          json.RawMessage `json:"booking,omitempty"`
		Reason           string          `json:"reason"`
		Reduction        bool            `json:"reduction,omitempty"`
		CreatedAt        string          `json:"createdAt"`
		RevokedAt        string          `json:"revokedAt"`
		RevocationReason string          `json:"revocationReason"`
	}
	legacy := olderPayment{ID: older.ID, InvoiceID: id, Direction: "outgoing", Amount: "300.00", Currency: "EUR", Date: "2026-09-01", Source: "manual", Reason: "Bar erhalten", CreatedAt: older.CreatedAt}
	raw, _ := json.Marshal(legacy)
	if paymentSum(older) != sumOf(raw) {
		t.Fatal("an empty method changes the hash of older payments")
	}
	entries, err := s.AuditEntries(AuditFilter{Object: AuditPayment})
	if err != nil || len(entries) != 1 || strings.Contains(entries[0].After, "method") {
		t.Fatalf("entries %+v %v", entries, err)
	}
	verifyClean(t, s)

	// It is derived as cash, and stays as it was: nothing rewrites it.
	if _, err = s.AddPayment(Payment{InvoiceID: id, Direction: "outgoing", Amount: "100", Currency: "EUR", Date: "2026-10-01", Source: "manual", Method: model.PaymentNonCash, Reason: "Überweisung"}); err != nil {
		t.Fatal(err)
	}
	o, err := s.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range o.Payments {
		if p.ID == older.ID && (p.Method != "" || o.Methods[p.ID] != (PaymentMethod{Cash: true, Derived: true})) {
			t.Fatalf("older payment %+v %+v", p, o.Methods[p.ID])
		}
	}
	verifyClean(t, s)
	backup, err := s.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 12`) {
		t.Fatal("a backup with payment methods must say version 12", err)
	}
}

func TestPaymentMethodSurvivesBackupAndRestore(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := issuedWithMeans(t, s, "58", nil)
	p, err := s.AddPayment(Payment{InvoiceID: id, Direction: "outgoing", Amount: "250", Currency: "EUR", Date: "2026-10-01", Source: "manual", Method: model.PaymentCash, Reason: "Bar"})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(filepath.Join(t.TempDir(), "b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if err = b.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	o, err := b.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Payments) != 1 || o.Payments[0].Method != model.PaymentCash || o.Methods[p.ID] != (PaymentMethod{Cash: true}) {
		t.Fatalf("restored %+v %+v", o.Payments, o.Methods)
	}
	verifyClean(t, b)

	// A backup without methods keeps the version older programs read.
	c, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	issuedWithMeans(t, c, "58", nil)
	plain, err := c.ExportBackup()
	if err != nil || !strings.Contains(plain, `"version": 10`) {
		t.Fatal("version raised without payment methods", err)
	}
	if err = c.RestoreBackup(strings.Replace(backup, `"version": 12`, `"version": 19`, 1)); err == nil {
		t.Fatal("restored a backup of a newer format")
	}
}
