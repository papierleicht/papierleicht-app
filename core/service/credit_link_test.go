package service

import (
	"testing"

	"papierleicht.de/core/model"
)

// issueFor issues a draft of the given kind for a customer.
func issueFor(t *testing.T, s *InvoiceService, c model.Customer, kind, number, preceding, price string) model.InvoiceView {
	t.Helper()
	d := testDraft()
	d.CustomerID, d.Customer, d.Kind, d.Number = c.ID, c, kind, number
	d.PrecedingInvoiceNumber = preceding
	d.Lines[0].Quantity, d.Lines[0].UnitPrice = "1", price
	view, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%s %s: %v %+v", kind, number, err, view.Validation.Issues)
	}
	return view
}

func stateOf(t *testing.T, s *InvoiceService, id string) string {
	t.Helper()
	b := balanceOf(t, s, id)
	return b.State + " " + b.Remaining
}

func saveTestCustomer(t *testing.T, s *InvoiceService, name string) model.Customer {
	t.Helper()
	c := testDraft().Customer
	c.Name = name
	saved, err := s.SaveCustomer(c)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

// A credit note written with the line "Art" for an invoice of the app is set
// off against it, like one made with "Stornieren oder korrigieren".
func TestCreditNoteNamingAnInvoiceIsSetOffAgainstIt(t *testing.T) {
	s := newTestService(t)
	c := saveTestCustomer(t, s, "Beispielkunde AG")
	invoice := issueFor(t, s, c, "invoice", "RE-1", "", "100.00")

	credit := issueFor(t, s, c, "credit-note", "GS-1", " RE-1 ", "20.00")
	if credit.Draft.CorrectsInvoiceID != invoice.Draft.ID {
		t.Fatalf("credit note corrects %q, want %q", credit.Draft.CorrectsInvoiceID, invoice.Draft.ID)
	}
	stored, err := s.store.Invoice(credit.Draft.ID)
	if err != nil || stored.CorrectsInvoiceID != invoice.Draft.ID {
		t.Fatalf("stored link %q, %v", stored.CorrectsInvoiceID, err)
	}
	if got := stateOf(t, s, credit.Draft.ID); got != "verrechnet 0.00" {
		t.Fatalf("credit note %s", got)
	}
	if b := balanceOf(t, s, invoice.Draft.ID); b.Remaining != "95.20" || b.Credited != "23.80" {
		t.Fatalf("invoice %+v", b)
	}
}

func TestCreditNoteStaysApartWithoutOneMatchingInvoice(t *testing.T) {
	s := newTestService(t)
	c := saveTestCustomer(t, s, "Beispielkunde AG")
	other := saveTestCustomer(t, s, "Andere GmbH")
	issueFor(t, s, other, "invoice", "RE-1", "", "100.00")
	for _, preceding := range []string{"RE-1", "ALT-7"} {
		credit := issueFor(t, s, c, "credit-note", "", preceding, "20.00")
		if credit.Draft.CorrectsInvoiceID != "" {
			t.Fatalf("credit note for %s linked to another customer's invoice", preceding)
		}
	}
}

// A Rechnungskorrektur only adds the difference it states. For an invoice of
// the app the advice points to "Stornieren oder korrigieren".
func TestCorrectionOfAnInvoiceInTheAppGetsAdvice(t *testing.T) {
	s := newTestService(t)
	c := saveTestCustomer(t, s, "Beispielkunde AG")
	issueFor(t, s, c, "invoice", "RE-1", "", "100.00")
	d := testDraft()
	d.CustomerID, d.Customer, d.Kind = c.ID, c, "corrected-invoice"
	d.PrecedingInvoiceNumber, d.PrecedingInvoiceDate = "RE-1", ""
	d.Lines[0].Quantity, d.Lines[0].UnitPrice = "-1", "20.00"
	view, err := s.SaveInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	advised := false
	for _, issue := range view.Validation.Issues {
		advised = advised || issue.RuleID == "APP-CORRECTION-IN-APP"
	}
	if !advised {
		t.Fatalf("no advice: %+v", view.Validation.Issues)
	}
	issued, err := s.IssueInvoice(view.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if issued.Draft.CorrectsInvoiceID != "" {
		t.Fatal("a correction was linked")
	}
	d.PrecedingInvoiceNumber = "ALT-7"
	view, err = s.SaveInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range view.Validation.Issues {
		if issue.RuleID == "APP-CORRECTION-IN-APP" {
			t.Fatal("advice for an invoice outside the app")
		}
	}
}
