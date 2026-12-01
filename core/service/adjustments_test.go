package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func TestSkontoAndWriteOffSettleWithoutMoney(t *testing.T) {
	s, id := reconciliationService(t)
	if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: "780.00", Currency: "EUR", Date: "2026-10-01", Source: "manual", Reason: "Teilzahlung"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, id, "20.00", "2026-10-01", ""); err == nil {
		t.Fatal("an entry without a reason was accepted")
	}
	skonto, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, id, "20.00", "2026-10-01", "2 % Skonto laut Vereinbarung")
	if err != nil {
		t.Fatal(err)
	}
	if b := balanceOf(t, s, id); b.Remaining != "200.00" || b.Paid != "780.00" || b.Adjusted != "20.00" || b.WrittenOff != "" || b.State != "teilbezahlt" {
		t.Fatalf("after the Skonto %+v", b)
	}
	if _, err = s.RecordAdjustment("outgoing", model.PaymentWriteOff, id, "200.01", "2026-11-20", "Kunde insolvent"); err == nil {
		t.Fatal("more than the open amount was written off")
	}
	// Without an amount everything that is still open goes.
	off, err := s.RecordAdjustment("outgoing", model.PaymentWriteOff, id, "", "2026-11-20", "Kunde insolvent")
	if err != nil || off.Amount != "200.00" {
		t.Fatalf("write-off %+v %v", off, err)
	}
	b := balanceOf(t, s, id)
	if b.Remaining != "0.00" || b.State != store.StateWrittenOff || b.WrittenOff != "200.00" || b.Adjusted != "220.00" {
		t.Fatalf("after the write-off %+v", b)
	}
	if v, err := s.store.InvoiceReminderProposal(id, "2027-06-01"); err != nil || v.Eligible {
		t.Fatalf("reminder for a written-off invoice: %+v %v", v, err)
	}
	if err = s.store.SetPaid(id, true); err != nil {
		t.Fatal(err)
	}
	o, err := s.Payments()
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Payments) != 1 || o.Payments[0].Amount != "780.00" || len(o.Adjustments) != 2 {
		t.Fatalf("payments %+v adjustments %+v", o.Payments, o.Adjustments)
	}
	sum, err := s.store.CashSum([]store.InvoiceRef{{Direction: "outgoing", ID: id}})
	if err != nil || len(sum.Payments) != 0 {
		t.Fatalf("a Skonto or write-off counted as cash: %+v %v", sum, err)
	}
	// Taking the write-off back opens the claim again; the Skonto stays.
	if err = s.RevokePayment(off.ID, "Kunde zahlt doch"); err != nil {
		t.Fatal(err)
	}
	if b = balanceOf(t, s, id); b.Remaining != "200.00" || b.WrittenOff != "" || b.Adjusted != "20.00" {
		t.Fatalf("after revoking %+v", b)
	}
	if err = s.RevokePayment(skonto.ID, "Skonto war nicht vereinbart"); err != nil {
		t.Fatal(err)
	}
	if b = balanceOf(t, s, id); b.Remaining != "220.00" || b.Adjusted != "" {
		t.Fatalf("after revoking the Skonto %+v", b)
	}
}

func TestAdjustmentsOnlyForOpenIssuedInvoices(t *testing.T) {
	s, original := reconciliationService(t)
	credit := issueTestDoc(t, s, "RE-2026-002", "credit-note", original, "100.00")
	if _, err := s.RecordAdjustment("outgoing", model.PaymentWriteOff, credit, "10.00", "2026-11-01", "Gutschrift"); err == nil {
		t.Fatal("a credit note was written off")
	}
	if _, err := s.RecordAdjustment("outgoing", "other", original, "10.00", "2026-11-01", "x"); err == nil {
		t.Fatal("an unknown kind was accepted")
	}
	if _, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, "missing", "10.00", "2026-11-01", "x"); err == nil {
		t.Fatal("an unknown invoice was accepted")
	}
	// The bank way cannot carry one.
	if _, err := s.store.AddPayment(store.Payment{InvoiceID: original, Direction: "outgoing", Amount: "10.00", Currency: "EUR", Date: "2026-11-01", Source: "bank", Method: model.PaymentDiscount, Reason: "x"}); err == nil {
		t.Fatal("a bank entry was a Skonto")
	}
}

func TestAdjustmentsSurviveBackupAsVersion17(t *testing.T) {
	s, id := reconciliationService(t)
	plain, err := s.store.ExportBackup()
	if err != nil || !strings.Contains(plain, `"version": 10`) {
		t.Fatalf("version without an adjustment: %v", err)
	}
	if _, err = s.RecordAdjustment("outgoing", model.PaymentWriteOff, id, "", "2026-11-20", "Kunde insolvent"); err != nil {
		t.Fatal(err)
	}
	backup, err := s.store.ExportBackup()
	if err != nil || !strings.Contains(backup, `"version": 17`) {
		t.Fatalf("an adjustment must raise the version: %v", err)
	}
	if err = s.store.RestoreBackup(backup); err != nil {
		t.Fatal(err)
	}
	if b := balanceOf(t, s, id); b.State != store.StateWrittenOff {
		t.Fatalf("after the restore %+v", b)
	}
}

func TestAReceivedSkontoNeedsAnIncomingInvoiceAndNoWriteOff(t *testing.T) {
	s, _ := reconciliationService(t)
	if _, err := s.RecordAdjustment("incoming", model.PaymentWriteOff, "x", "1.00", "2026-11-01", "x"); err == nil {
		t.Fatal("a payable was written off")
	}
	if _, err := s.RecordAdjustment("sideways", model.PaymentDiscount, "x", "1.00", "2026-11-01", "x"); err == nil {
		t.Fatal("an unknown direction was accepted")
	}
}
