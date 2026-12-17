package service

import (
	"strings"
	"testing"

	"papierleicht.de/core/model"
	"papierleicht.de/core/store"
)

func purposeBalance(t *testing.T, s *InvoiceService, id string) store.PaymentBalance {
	t.Helper()
	overview, err := s.store.PaymentOverview()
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

func payAll(t *testing.T, s *InvoiceService, view model.InvoiceView) {
	t.Helper()
	if _, err := s.store.AddPayment(store.Payment{InvoiceID: view.Draft.ID, Direction: "outgoing", Amount: view.Totals.Gross, Currency: "EUR", Date: view.Draft.IssueDate, Source: "manual", Reason: "Überweisung"}); err != nil {
		t.Fatal(err)
	}
}

func summaryOf(t *testing.T, s *InvoiceService, id string) model.InvoiceSummary {
	t.Helper()
	list, err := s.store.Invoices()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if v.ID == id {
			return v
		}
	}
	t.Fatalf("no summary for %s", id)
	return model.InvoiceSummary{}
}

// "Ganz stornieren" on an open invoice: a Stornorechnung set off against it,
// counted in the period of the correction.
func TestCorrectInvoiceCancelOpenInvoice(t *testing.T) {
	s := newTestService(t)
	original := issueNumbered(t, s, "RE-2026-12-0001")
	draft, err := s.CorrectInvoice(original.Draft.ID, model.PurposeCancel, "")
	if err != nil {
		t.Fatal(err)
	}
	d := draft.Draft
	if d.Kind != "credit-note" || d.CorrectionPurpose != model.PurposeCancel || d.CorrectionReason != model.CorrectionChange || d.CorrectsInvoiceID != original.Draft.ID {
		t.Fatalf("draft = %s %s %s %s", d.Kind, d.CorrectionPurpose, d.CorrectionReason, d.CorrectsInvoiceID)
	}
	if !strings.HasPrefix(d.Notes, "Storno der Rechnung RE-2026-12-0001 vom ") || d.PaymentTerms != "Wird mit Rechnung RE-2026-12-0001 verrechnet." {
		t.Fatalf("texts = %q / %q", d.Notes, d.PaymentTerms)
	}
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v %+v", err, issued.Validation)
	}
	if got := summaryOf(t, s, issued.Draft.ID).Name; got != "Stornorechnung" {
		t.Fatalf("name = %q", got)
	}
	if b := purposeBalance(t, s, original.Draft.ID); b.Remaining != "0.00" {
		t.Fatalf("original still open: %+v", b)
	}
}

// "Betrag mindern" keeps its ground and names the document Rechnungskorrektur;
// on a paid invoice the difference is refunded.
func TestCorrectInvoiceReducePaidInvoice(t *testing.T) {
	s := newTestService(t)
	original := issueNumbered(t, s, "RE-2026-12-0001")
	payAll(t, s, original)
	draft, err := s.CorrectInvoice(original.Draft.ID, model.PurposeReduce, model.GroundReturn)
	if err != nil {
		t.Fatal(err)
	}
	d := draft.Draft
	if d.CorrectionGround != model.GroundReturn || !strings.HasSuffix(d.Notes, ": Rückgabe.") || d.PaymentTerms != "Der Betrag wird erstattet." {
		t.Fatalf("draft = %q %q %q", d.CorrectionGround, d.Notes, d.PaymentTerms)
	}
	if model.DocumentName(d) != "Rechnungskorrektur" {
		t.Fatal(model.DocumentName(d))
	}
	saved, err := s.SaveInvoice(d)
	if err != nil || saved.Draft.CorrectionGround != model.GroundReturn {
		t.Fatalf("ground lost on save: %v %q", err, saved.Draft.CorrectionGround)
	}
}

// "Mehr berechnen" is a new invoice naming the original as preceding invoice.
func TestCorrectInvoiceCharge(t *testing.T) {
	s := newTestService(t)
	original := issueNumbered(t, s, "RE-2026-12-0001")
	draft, err := s.CorrectInvoice(original.Draft.ID, model.PurposeCharge, "")
	if err != nil {
		t.Fatal(err)
	}
	d := draft.Draft
	if d.Kind != "invoice" || d.PrecedingInvoiceNumber != "RE-2026-12-0001" || d.CorrectsInvoiceID != "" || len(d.Lines) != 1 || d.Lines[0].Name != "" {
		t.Fatalf("draft = %+v", d)
	}
	if model.DocumentName(d) != "Nachberechnung" {
		t.Fatal(model.DocumentName(d))
	}
	d.Lines[0].Name, d.Lines[0].UnitPrice = "Mehraufwand", "100.00"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v %+v", err, issued.Validation)
	}
	if b := purposeBalance(t, s, original.Draft.ID); b.Remaining == "0.00" {
		t.Fatal("a Nachberechnung must not settle its invoice")
	}
	if got := summaryOf(t, s, issued.Draft.ID).Name; got != "Nachberechnung" {
		t.Fatalf("name = %q", got)
	}
}

// "Fehler beheben" on a paid invoice: issuing the new invoice also issues the
// Stornorechnung, and the payment counts for the new invoice. No money flows.
func TestCorrectInvoiceReplacePaidInvoice(t *testing.T) {
	s := newTestService(t)
	original := issueNumbered(t, s, "RE-2026-12-0001")
	payAll(t, s, original)
	draft, err := s.CorrectInvoice(original.Draft.ID, model.PurposeReplace, "")
	if err != nil {
		t.Fatal(err)
	}
	d := draft.Draft
	if d.Kind != "invoice" || d.ReplacesInvoiceID != original.Draft.ID || len(d.Lines) != len(original.Draft.Lines) || d.PaymentTerms != original.Draft.PaymentTerms {
		t.Fatalf("draft = %+v", d)
	}
	d.Customer.Address.Street = "Richtige Straße 1"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v %+v", err, issued.Validation)
	}
	storno, err := s.store.ReplacingCancellation(original.Draft.ID)
	if err != nil || storno == "" {
		t.Fatalf("no Stornorechnung: %v", err)
	}
	cancellation, err := s.store.Invoice(storno)
	if err != nil {
		t.Fatal(err)
	}
	if cancellation.CorrectionReason != model.CorrectionReplace || model.DocumentName(cancellation) != "Stornorechnung" {
		t.Fatalf("cancellation = %s %s", cancellation.CorrectionReason, model.DocumentName(cancellation))
	}
	for id, want := range map[string]string{original.Draft.ID: "0.00", storno: "0.00", issued.Draft.ID: "0.00"} {
		if b := purposeBalance(t, s, id); b.Remaining != want {
			t.Fatalf("%s remaining %s, want %s", b.Number, b.Remaining, want)
		}
	}
	if b := purposeBalance(t, s, issued.Draft.ID); b.ReplacesNumber != original.Draft.Number {
		t.Fatalf("replacement names %q", b.ReplacesNumber)
	}
	// Issuing again must not cancel twice.
	if _, err = s.CorrectInvoice(original.Draft.ID, model.PurposeReplace, ""); err == nil {
		t.Fatal("a cancelled invoice was offered again")
	}
}

// A credit note saved before purposes gets its name from its amount.
func TestLegacyCreditNoteNamedByAmount(t *testing.T) {
	s := newTestService(t)
	original := issueNumbered(t, s, "RE-2026-12-0001")
	full, err := s.CreateCorrectionDraft(original.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueInvoice(full.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if got := summaryOf(t, s, issued.Draft.ID); got.Name != "Stornorechnung" || got.Purpose != model.PurposeCancel {
		t.Fatalf("summary = %+v", got)
	}
	if model.LegacyPurpose("-50.00", "119.00") != model.PurposeReduce {
		t.Fatal("a part should be a Rechnungskorrektur")
	}
}

// A correction of an invoice from outside the app: unpaid, it is set off against
// that invoice and nothing is refunded; paid, the amount waits to be refunded.
func TestCorrectionOfOutsideInvoice(t *testing.T) {
	s := newTestService(t)
	issue := func(number string, setOff bool) model.InvoiceView {
		d := testDraft()
		d.Number = number
		d.Kind = "credit-note"
		d.CorrectionPurpose = model.PurposeReduce
		d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "ALT-2025-117", "2025-11-18"
		d.PaymentTerms = "Wird mit Rechnung ALT-2025-117 verrechnet."
		d.SetOffPreceding = setOff
		view, err := s.IssueInvoice(d)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	unpaid := issue("RK-2026-12-0001", true)
	if !unpaid.Draft.SetOffPreceding {
		t.Fatal("answer lost on issue")
	}
	if b := purposeBalance(t, s, unpaid.Draft.ID); b.State != "verrechnet" || b.Remaining != "0.00" {
		t.Fatalf("unpaid outside invoice: %+v", b)
	}
	paid := issue("RK-2026-12-0002", false)
	if b := purposeBalance(t, s, paid.Draft.ID); b.State == "verrechnet" || b.Remaining == "0.00" {
		t.Fatalf("paid outside invoice: %+v", b)
	}
	// The answer only belongs to a credit note without an invoice of the app.
	own := issueNumbered(t, s, "RE-2026-12-0003")
	d := testDraft()
	d.Kind, d.CorrectsInvoiceID, d.SetOffPreceding = "credit-note", own.Draft.ID, true
	d.PrecedingInvoiceNumber = own.Draft.Number
	if model.SetsOffPreceding(d) {
		t.Fatal("set-off kept on a correction of an invoice of the app")
	}
}
