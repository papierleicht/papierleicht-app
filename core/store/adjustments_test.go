package store

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
)

func TestSkontoSettlesAReceivedInvoiceButNothingElseDoes(t *testing.T) {
	s, _ := paymentStore(t)
	if _, err := s.SaveReceived(model.ReceivedInvoice{ID: "received", Inspection: model.ImportInspection{Currency: "EUR", Totals: model.Totals{Gross: "1000.00"}}}, []byte("original")); err != nil {
		t.Fatal(err)
	}
	entry := func(method, amount, source string) Payment {
		return Payment{InvoiceID: "received", Direction: "incoming", Currency: "EUR", Amount: amount, Date: "2026-10-15", Source: source, Method: method, Reason: "2 % Skonto"}
	}
	if _, err := s.AddPayment(entry("", "980.00", "manual")); err != nil {
		t.Fatal(err)
	}
	// A payable cannot be written off, and a bank line cannot be a Skonto.
	if _, err := s.AddPayment(entry(model.PaymentWriteOff, "20.00", "manual")); err == nil {
		t.Fatal("a payable was written off")
	}
	if _, err := s.AddPayment(entry(model.PaymentDiscount, "20.00", "bank")); err == nil {
		t.Fatal("a bank entry was a Skonto")
	}
	if _, err := s.AddPayment(entry(model.PaymentDiscount, "20.01", "manual")); err == nil {
		t.Fatal("more than the open amount was taken as Skonto")
	}
	skonto, err := s.AddPayment(entry(model.PaymentDiscount, "20.00", "manual"))
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.PaymentOverview()
	if err != nil {
		t.Fatal(err)
	}
	var b PaymentBalance
	for _, v := range o.Invoices {
		if v.ID == "received" {
			b = v
		}
	}
	if b.State != "bezahlt" || b.Remaining != "0.00" || b.Paid != "980.00" || b.Adjusted != "20.00" || b.WrittenOff != "" {
		t.Fatalf("balance %+v", b)
	}
	// The Skonto is no outgoing payment: expenses count what was paid.
	if len(o.Payments) != 1 || o.Payments[0].Amount != "980.00" || len(o.Adjustments) != 1 {
		t.Fatalf("payments %+v adjustments %+v", o.Payments, o.Adjustments)
	}
	if err = s.RevokePayment(skonto.ID, "falsch erfasst"); err != nil {
		t.Fatal(err)
	}
	if o, err = s.PaymentOverview(); err != nil || len(o.Adjustments) != 1 || o.Adjustments[0].RevokedAt == "" {
		t.Fatalf("after revoking %+v %v", o.Adjustments, err)
	}
	if backup, err := s.ExportBackup(); err != nil || !strings.Contains(backup, `"version": 17`) {
		t.Fatalf("a Skonto must raise the backup version: %v", err)
	}
}
