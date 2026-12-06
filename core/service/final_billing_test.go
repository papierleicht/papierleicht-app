package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/profile"
	"papierleicht.de/core/store"
	"papierleicht.de/core/taxforms"
)

// advanceFor issues an advance invoice over a net amount.
func advanceFor(t *testing.T, s *InvoiceService, number, date, net string) model.InvoiceView {
	t.Helper()
	d := testDraft()
	d.Number, d.IssueDate, d.DeliveryDate, d.AdvancePayment = number, date, "2026-06-20", true
	d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice = "1", "C62", net
	view, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%s: %v", number, err)
	}
	return view
}

func finalDraft(number, mode string, advances ...string) model.InvoiceDraft {
	d := testDraft()
	d.Number, d.IssueDate, d.DeliveryDate = number, "2026-06-30", "2026-06-20"
	d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice = "1", "C62", "10000"
	d.FinalBilling = &model.FinalBilling{Mode: mode}
	for _, id := range advances {
		d.FinalBilling.Advances = append(d.FinalBilling.Advances, model.FinalAdvance{InvoiceID: id})
	}
	return d
}

func paidOn(t *testing.T, s *InvoiceService, id, date, amount string) {
	t.Helper()
	if _, err := s.RecordPayment(store.Payment{InvoiceID: id, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: date, Source: "manual", Reason: "Test"}); err != nil {
		t.Fatalf("payment on %s: %v", id, err)
	}
}

func finalBalanceOf(t *testing.T, s *InvoiceService, id string) store.PaymentBalance {
	t.Helper()
	overview, err := s.Payments()
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range overview.Invoices {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("no balance for %s", id)
	return store.PaymentBalance{}
}

func TestFinalInvoiceTakesOverTheAdvances(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")

	final, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID, a2.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	f := final.Draft.FinalBilling
	if f == nil || len(f.Advances) != 2 {
		t.Fatalf("final billing not kept: %+v", f)
	}
	first, second := f.Advances[0], f.Advances[1]
	if first.Number != "AR-1" || first.Amount != "3570.00" || first.Absorbed != "0.00" || len(first.Payments) != 1 || len(first.Groups) != 1 {
		t.Errorf("first advance: %+v", first)
	}
	if first.Groups[0].Basis != "3000.00" || first.Groups[0].Tax != "570.00" {
		t.Errorf("first advance groups: %+v", first.Groups)
	}
	if second.Amount != "0.00" || second.Absorbed != "2380.00" || len(second.Payments) != 0 {
		t.Errorf("unpaid advance: %+v", second)
	}

	// The invoice owes what is left after the money that came in: 11,900 − 3,570.
	owed := finalBalanceOf(t, s, final.Draft.ID)
	if owed.Gross != "8330.00" || owed.Remaining != "8330.00" {
		t.Errorf("final invoice owes %s (remaining %s), want 8330.00", owed.Gross, owed.Remaining)
	}
	// The unpaid advance is part of it and no longer open on its own.
	taken := finalBalanceOf(t, s, a2.Draft.ID)
	if taken.AbsorbedBy != "SR-1" || taken.State != "bezahlt" || taken.Remaining != "0.00" {
		t.Errorf("taken over advance: %+v", taken)
	}
	paidOn(t, s, final.Draft.ID, "2026-07-14", "8330.00")
	if got := finalBalanceOf(t, s, final.Draft.ID); got.State != "bezahlt" {
		t.Errorf("final invoice after payment: %+v", got)
	}
}

func TestAdvanceTakenOverTakesNoMorePayments(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	if _, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID)); err != nil {
		t.Fatal(err)
	}
	_, err := s.RecordPayment(store.Payment{InvoiceID: a1.Draft.ID, Direction: "outgoing", Amount: "100.00", Currency: "EUR", Date: "2026-07-01", Source: "manual", Reason: "Test"})
	if err == nil || !strings.Contains(err.Error(), "SR-1") {
		t.Fatalf("payment on a taken over advance: %v", err)
	}
	// Neither delete it nor correct it while the invoice stands.
	check, err := s.InvoiceDeletionCheck(a1.Draft.ID)
	if err != nil || check.Allowed || !strings.Contains(strings.Join(check.Blockers, " "), "SR-1") {
		t.Errorf("deletion check: %+v %v", check, err)
	}
	if _, err = s.CreateCorrectionDraft(a1.Draft.ID); err == nil || !strings.Contains(err.Error(), "SR-1") {
		t.Errorf("correction of a taken over advance: %v", err)
	}
}

func TestAdvanceBelongsToOneInvoiceUntilItIsDeleted(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	first, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueInvoice(finalDraft("SR-2", model.FinalModeFinal, a1.Draft.ID)); err == nil || !strings.Contains(err.Error(), "schon in Rechnung SR-1") {
		t.Fatalf("second invoice over the same advance: %v", err)
	}
	if _, err = s.DeleteIssuedInvoice(first.Draft.ID, "Versehen"); err != nil {
		t.Fatal(err)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.AbsorbedBy != "" || got.State == "bezahlt" {
		t.Errorf("advance after the invoice is gone: %+v", got)
	}
	if _, err = s.IssueInvoice(finalDraft("SR-2", model.FinalModeFinal, a1.Draft.ID)); err != nil {
		t.Fatalf("advance free again: %v", err)
	}
}

func TestFinalInvoiceRefusesWhatDoesNotAdd(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")

	other := testDraft()
	other.Number, other.IssueDate = "RE-1", "2026-04-01"
	plain, err := s.IssueInvoice(other)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		draft model.InvoiceDraft
		want  string
	}{
		"no mode":        {finalDraft("SR-1", "", a1.Draft.ID), "Schlussrechnung oder eine Restrechnung"},
		"no advances":    {finalDraft("SR-1", model.FinalModeFinal), "mindestens eine Anzahlungsrechnung"},
		"not an advance": {finalDraft("SR-1", model.FinalModeFinal, plain.Draft.ID), "keine ausgestellte Anzahlungsrechnung"},
		"unknown":        {finalDraft("SR-1", model.FinalModeFinal, "inv-unknown"), "gibt es nicht mehr"},
	}
	for name, c := range cases {
		if _, err := s.IssueInvoice(c.draft); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// More paid than the supply costs: the advances are 3,570 and the invoice 1,190.
	small := finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID)
	small.Lines[0].UnitPrice = "1000"
	if _, err := s.IssueInvoice(small); err == nil || !strings.Contains(err.Error(), "mehr Anzahlung erhalten") {
		t.Errorf("more advance than supply: %v", err)
	}
	// A remainder invoice states what is left and is not refused for that.
	rest := finalDraft("RR-1", model.FinalModeRemainder, a1.Draft.ID)
	rest.Lines[0].UnitPrice = "7000"
	if _, err := s.IssueInvoice(rest); err != nil {
		t.Errorf("remainder invoice: %v", err)
	}
}

func TestFinalBillingFromTheOutsideDoesNotCount(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	d := finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID)
	d.FinalBilling.Advances[0].Amount = "9999.00"
	d.FinalBilling.Advances[0].Absorbed = "1.00"
	saved, err := s.SaveInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.store.Invoice(saved.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.FinalBilling.Advances[0]; got.Amount != "" || got.Absorbed != "" || got.InvoiceID != a1.Draft.ID {
		t.Errorf("saved draft kept values from outside: %+v", got)
	}
	// What comes back is worked out, not what was sent.
	if got := saved.Draft.FinalBilling.Advances[0]; got.Amount != "0.00" || got.Absorbed != "3570.00" || got.Number != "AR-1" {
		t.Errorf("saved draft shows: %+v", got)
	}
	issued, err := s.IssueInvoice(saved.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if got := issued.Draft.FinalBilling.Advances[0]; got.Amount != "0.00" || got.Absorbed != "3570.00" {
		t.Errorf("issued invoice took values from outside: %+v", got)
	}
}

func TestFinalInvoiceKeepsItsCorrectionsApart(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	final, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateCorrectionDraft(final.Draft.ID); err == nil || !strings.Contains(err.Error(), "noch nicht") {
		t.Errorf("credit note on a final invoice: %v", err)
	}
	// A template or a repeated invoice never takes the advances along.
	if tmpl := model.RecurringTemplate(final.Draft); tmpl.FinalBilling != nil {
		t.Error("the recurring template keeps the final billing")
	}
}

func TestFinalInvoiceIsValidInEveryFormat(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	for i, format := range []string{"facturx-en16931", "facturx-basic", "facturx-extended", "xrechnung-cii", "xrechnung-ubl"} {
		d := finalDraft("SR-"+string(rune('A'+i)), model.FinalModeRemainder, a1.Draft.ID)
		d.Lines[0].UnitPrice = "7000"
		p, _ := profile.Get(format)
		d.Profile, d.Syntax = format, p.Syntax
		d.BuyerReference, d.Customer.Endpoint, d.Customer.EndpointScheme = "04011000-12345-34", "kunde@example.org", "EM"
		view, err := s.ValidateInvoice(d)
		if err != nil || view.Validation.State != "valid" {
			t.Errorf("%s: %v %+v", format, err, view.Validation)
		}
	}
}

func TestFinalInvoiceCountsEachEuroOnceInTheEUR(t *testing.T) {
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	final, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID, a2.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	// The invoice owes 11,900 − 3,570 = 8,330; the unpaid advance is part of it.
	paidOn(t, s, final.Draft.ID, "2026-07-14", "4165.00")
	paidOn(t, s, final.Draft.ID, "2026-08-14", "4165.00")
	view, err := s.EUR(2026)
	if err != nil {
		t.Fatal(err)
	}
	all := append(append([]taxforms.Field{}, view.EUR.Income...), view.EUR.Expenses...)
	// 3,000 and 7,000 net, 570 and 1,330 tax: all of the supply, once.
	for kzID, want := range map[string]string{"112": "10000.00", "140": "1900.00"} {
		if got := kz(all, kzID); got != want {
			t.Errorf("Kz %s = %q, want %q", kzID, got, want)
		}
	}
}
