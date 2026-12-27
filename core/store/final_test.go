package store

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"papierleicht.de/core/model"
)

func issueFinal(t *testing.T, s *Store, number string, f *model.FinalBilling) (model.InvoiceDraft, error) {
	t.Helper()
	d := model.NewDraft()
	d.Number, d.IssueDate, d.DeliveryDate = number, "2026-06-30", "2026-06-20"
	d.Customer.Name, d.FinalBilling = "Kundin", f
	saved, err := s.SaveInvoice(d, "1190.00")
	if err != nil {
		t.Fatal(err)
	}
	// The service completes the amounts after saving, right before it issues.
	saved.FinalBilling = f
	return s.Issue(saved.ID, saved, "1190.00", func(model.InvoiceDraft) ([]byte, []byte, error) {
		return []byte("<xml/>"), []byte("%PDF-1.7"), nil
	})
}

func TestAnAdvanceGoesIntoOneIssuedInvoice(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	chosen := func() *model.FinalBilling {
		return &model.FinalBilling{Mode: model.FinalModeFinal, Advances: []model.FinalAdvance{{InvoiceID: advance.ID, Number: "AN-1", Amount: "119.00"}}}
	}
	first, err := issueFinal(t, s, "SR-1", chosen())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = issueFinal(t, s, "SR-2", chosen()); err == nil || !strings.Contains(err.Error(), "schon in Rechnung SR-1") {
		t.Fatalf("the same advance in a second invoice: %v", err)
	}
	// The final invoice owes its gross amount less what it deducts, the advance
	// stands at what it had received.
	b, err := paymentTarget(s.db, "outgoing", first.ID)
	if err != nil || b.Gross != "1071.00" {
		t.Errorf("final invoice target: %+v %v", b, err)
	}
	b, err = paymentTarget(s.db, "outgoing", advance.ID)
	if err != nil || b.AbsorbedBy != "SR-1" || b.Gross != "119.00" {
		t.Errorf("advance target: %+v %v", b, err)
	}
	// The invoice names 119.00 as received on the advance. That much can be
	// entered on it, for a payment that was taken back; nothing beyond it.
	pay := func(amount string) error {
		_, err := s.AddPayment(Payment{InvoiceID: advance.ID, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: "2026-07-01", Source: "manual", Reason: "Test"})
		return err
	}
	if err = pay("120.00"); err == nil || !strings.Contains(err.Error(), "noch 119,00 EUR") {
		t.Errorf("more than the invoice names as received: %v", err)
	}
	if err = pay("119.00"); err != nil {
		t.Errorf("what the invoice names as received: %v", err)
	}
	if err = pay("10.00"); err == nil || !strings.Contains(err.Error(), "Erfasse die Zahlung bei dieser Rechnung") {
		t.Errorf("a payment on the advance once nothing is missing: %v", err)
	}
	links, _, err := s.InvoiceLinks(advance.ID)
	if err != nil || len(links.TakenOverBy) != 1 || links.TakenOverBy[0] != "SR-1" {
		t.Errorf("links of the advance: %+v %v", links, err)
	}
}

func TestFinalBillingNeedsAdvancesOfTheSameCustomer(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	d := model.NewDraft()
	d.Number, d.IssueDate, d.Customer.Name = "SR-1", "2026-06-30", "Anderer Kunde"
	d.FinalBilling = &model.FinalBilling{Mode: model.FinalModeFinal, Advances: []model.FinalAdvance{{InvoiceID: advance.ID}}}
	saved, err := s.SaveInvoice(d, "1190.00")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Issue(saved.ID, saved, "1190.00", func(model.InvoiceDraft) ([]byte, []byte, error) {
		return []byte("<xml/>"), []byte("%PDF-1.7"), nil
	})
	if err == nil || !strings.Contains(err.Error(), "anderen Kunden") {
		t.Fatalf("advance of another customer: %v", err)
	}
}

func TestFinalBillingRaisesTheBackupVersion(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	backup, err := s.ExportBackup()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(backup, `"version": 18`) {
		t.Fatal("an advance alone needs no new version")
	}
	// The supply day of an advance needs 16 and a Skonto 17; take a fresh store.
	s = openTest(t)
	advance = issueAdvance(t, s, "AN-1")
	if _, err = s.db.Exec(`UPDATE invoices SET data=CAST(json_remove(data,'$.suppliedOn') AS BLOB)`); err != nil {
		t.Fatal(err)
	}
	if _, err = issueFinal(t, s, "SR-1", &model.FinalBilling{Mode: model.FinalModeRemainder, Advances: []model.FinalAdvance{{InvoiceID: advance.ID}}}); err != nil {
		t.Fatal(err)
	}
	if backup, err = s.ExportBackup(); err != nil || !strings.Contains(backup, `"version": 18`) {
		t.Fatalf("older programs, up to 1.5.x, must refuse this backup: %v", err)
	}
}

func TestIssuingLogsWhereTheAdvanceWent(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	if _, err := issueFinal(t, s, "SR-1", &model.FinalBilling{Mode: model.FinalModeFinal, Advances: []model.FinalAdvance{{InvoiceID: advance.ID, Number: "AN-1", Amount: "119.00"}}}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE object_id=? AND label LIKE '%in Rechnung SR-1 enthalten%'`, advance.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("log entries for the advance: %d %v", n, err)
	}
}

func TestDeletingTheInvoiceLogsThatTheAdvanceIsOpenAgain(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	other := issueAdvance(t, s, "AN-2")
	final, err := issueFinal(t, s, "SR-1", &model.FinalBilling{Mode: model.FinalModeFinal, Advances: []model.FinalAdvance{{InvoiceID: advance.ID, Number: "AN-1", Amount: "119.00"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.DeleteIssuedInvoice(final.ID, "Versehen", func(model.InvoiceDraft, InvoiceLinks) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var label, reason string
	if err = s.db.QueryRow(`SELECT label,reason FROM audit_log WHERE object_id=? ORDER BY seq DESC LIMIT 1`, advance.ID).Scan(&label, &reason); err != nil {
		t.Fatal(err)
	}
	if label != "Anzahlungsrechnung AN-1: nicht mehr in Rechnung SR-1 enthalten, Rechnung gelöscht" || reason != "Versehen" {
		t.Errorf("log entry of the advance: %q %q", label, reason)
	}
	var n int
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE object_id=? AND label LIKE '%nicht mehr in Rechnung%'`, other.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("an advance the invoice never took over: %d %v", n, err)
	}
	// Deleting an ordinary invoice says nothing about advances.
	plain, err := issueFinal(t, s, "RE-9", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.DeleteIssuedInvoice(plain.ID, "Versehen", func(model.InvoiceDraft, InvoiceLinks) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = s.db.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE label LIKE '%nicht mehr in Rechnung%'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("entries about advances: %d %v", n, err)
	}
	if report, err := s.VerifyAudit(nil); err != nil || len(report.Problems) > 0 {
		t.Errorf("the log no longer verifies: %+v %v", report.Problems, err)
	}
}

func TestASettledAdvanceAndAFinalInvoiceExcludeEachOther(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	writeOff, err := s.AddPayment(Payment{InvoiceID: advance.ID, Direction: "outgoing", Amount: "119.00", Currency: "EUR", Date: "2026-07-01",
		Source: "manual", Method: model.PaymentWriteOff, Reason: "Kunde zahlt nicht"})
	if err != nil {
		t.Fatal(err)
	}
	chosen := &model.FinalBilling{Mode: model.FinalModeRemainder, Advances: []model.FinalAdvance{{InvoiceID: advance.ID}}}
	if _, err = issueFinal(t, s, "RR-1", chosen); err == nil || !strings.Contains(err.Error(), "ist ausgebucht") {
		t.Fatalf("a written-off advance was taken over: %v", err)
	}
	if err = s.RevokePayment(writeOff.ID, "doch nicht ausgebucht"); err != nil {
		t.Fatal(err)
	}
	if _, err = issueFinal(t, s, "RR-2", chosen); err != nil {
		t.Fatalf("after the write-off was revoked: %v", err)
	}
	for _, kind := range []string{model.PaymentWriteOff, model.PaymentDiscount} {
		_, err = s.AddPayment(Payment{InvoiceID: advance.ID, Direction: "outgoing", Amount: "10.00", Currency: "EUR", Date: "2026-07-02",
			Source: "manual", Method: kind, Reason: "Rest"})
		if err == nil || !strings.Contains(err.Error(), "erfasst du bei dieser Rechnung") {
			t.Fatalf("%s on a taken-over advance: %v", kind, err)
		}
	}
}

func TestARemainderInvoiceTakesOverAnAdvanceWithASkonto(t *testing.T) {
	s := openTest(t)
	advance := issueAdvance(t, s, "AN-1")
	if _, err := s.AddPayment(Payment{InvoiceID: advance.ID, Direction: "outgoing", Amount: "2.38", Currency: "EUR", Date: "2026-07-01",
		Source: "manual", Method: model.PaymentDiscount, Reason: "2 % Skonto"}); err != nil {
		t.Fatal(err)
	}
	final := &model.FinalBilling{Mode: model.FinalModeFinal, Advances: []model.FinalAdvance{{InvoiceID: advance.ID}}}
	if _, err := issueFinal(t, s, "SR-1", final); err == nil || !strings.Contains(err.Error(), "hat ein Skonto") {
		t.Fatalf("a final invoice took over an advance with a Skonto: %v", err)
	}
	remainder := &model.FinalBilling{Mode: model.FinalModeRemainder, Advances: []model.FinalAdvance{{InvoiceID: advance.ID}}}
	if _, err := issueFinal(t, s, "RR-1", remainder); err != nil {
		t.Fatalf("a remainder invoice: %v", err)
	}
}

func TestGermanAmount(t *testing.T) {
	for amount, want := range map[string]string{"119": "119,00", "3570": "3.570,00", "1234567.5": "1.234.567,50", "0.4": "0,40"} {
		if got := model.FormatAmount(decimal.RequireFromString(amount), 2); got != want {
			t.Errorf("%s = %q, want %q", amount, got, want)
		}
	}
}
