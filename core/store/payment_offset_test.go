package store

import (
	"path/filepath"
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func TestOffsetPaymentsAreRecordedAndNeverCash(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Even on an invoice that asks for cash, the recorded offset wins.
	id := issuedWithMeans(t, s, "10", nil)
	p, err := s.AddPayment(Payment{InvoiceID: id, Direction: "outgoing", Amount: "400", Currency: "EUR", Date: "2026-10-15", Source: "manual", Method: model.PaymentOffset, Reason: "Gegenrechnung"})
	if err != nil || p.Method != model.PaymentOffset {
		t.Fatalf("%+v %v", p, err)
	}
	if cash, derived := PaymentCash(p, "10"); cash || derived {
		t.Fatalf("offset counted as cash %v / derived %v", cash, derived)
	}
	for _, source := range []string{"bank", "csv"} {
		bad := Payment{InvoiceID: id, Direction: "outgoing", Amount: "1", Currency: "EUR", Date: "2026-10-15", Source: source, Method: model.PaymentOffset, Reason: "Test"}
		if _, err = s.AddPayment(bad); err == nil {
			t.Fatalf("accepted an offset from %s", source)
		}
	}
	o, err := s.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	if o.Methods[p.ID] != (PaymentMethod{Offset: true}) {
		t.Fatalf("method %+v", o.Methods[p.ID])
	}
	for _, b := range o.Invoices {
		if b.ID == id && (b.Paid != "400.00" || b.State != "teilbezahlt") {
			t.Fatalf("an offset pays the invoice like any payment: %+v", b)
		}
	}
	sum, err := s.CashSum([]InvoiceRef{{Direction: "outgoing", ID: id}})
	if err != nil || len(sum.Payments) != 0 || sum.Received != "0.00" {
		t.Fatalf("cash %+v %v", sum, err)
	}
	verifyClean(t, s)
}

func TestOffsetPaymentSurvivesBackupAsVersion13(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id := issuedWithMeans(t, s, "58", nil)
	if _, err = s.AddPayment(Payment{InvoiceID: id, Direction: "outgoing", Amount: "100", Currency: "EUR", Date: "2026-10-01", Source: "manual", Method: model.PaymentCash, Reason: "Bar"}); err != nil {
		t.Fatal(err)
	}
	cashOnly, err := s.ExportBackup()
	if err != nil || !strings.Contains(cashOnly, `"version": 12`) {
		t.Fatal("cash and transfers alone keep version 12", err)
	}
	p, err := s.AddPayment(Payment{InvoiceID: id, Direction: "outgoing", Amount: "250", Currency: "EUR", Date: "2026-10-02", Source: "manual", Method: model.PaymentOffset, Reason: "Verrechnet"})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := s.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 13`) {
		t.Fatal("a backup with an offset must say version 13", err)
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
	if o.Methods[p.ID] != (PaymentMethod{Offset: true}) {
		t.Fatalf("restored %+v", o.Methods)
	}
	verifyClean(t, b)
	// A program that knows version 12 at most refuses it.
	if err = b.RestoreBackup(strings.Replace(backup, `"version": 13`, `"version": 16`, 1)); err == nil {
		t.Fatal("restored a backup of a newer format")
	}
}
