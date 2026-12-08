package service

import (
	"strings"
	"testing"
	"time"

	"papierleicht.de/core/invoicexml"
	"papierleicht.de/core/model"
	"papierleicht.de/core/profile"
	"papierleicht.de/core/store"
)

func TestRemainderDraftStatesWhatIsLeftAfterTheAdvances(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")

	options, err := s.RemainderAdvances(a2.Draft.ID)
	if err != nil || len(options) != 2 || options[0].Number != "AR-2" {
		t.Fatalf("options: %+v %v", options, err)
	}
	if got := options[1]; got.Number != "AR-1" || got.Received != "3570.00" || got.Open != "0.00" || got.Gross != "3570.00" {
		t.Errorf("paid advance: %+v", got)
	}
	if got := options[0]; got.Received != "0.00" || got.Open != "2380.00" {
		t.Errorf("unpaid advance: %+v", got)
	}

	view, err := s.RemainderDraft([]string{a1.Draft.ID, a2.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	// The unpaid advance is part of what is left: 10,000 less the 3,000 that came in.
	if len(d.Lines) != 1 || d.Lines[0].UnitPrice != "7000.00" || d.Lines[0].TaxRate != "19" || d.AdvancePayment || d.FinalBilling == nil || len(d.FinalBilling.Advances) != 2 {
		t.Fatalf("draft: %+v %+v", d.Lines, d.FinalBilling)
	}
	if d.Customer.Name == "" || d.Status != "draft" {
		t.Errorf("customer or status: %q %q", d.Customer.Name, d.Status)
	}

	// Issued, it names the advances, carries the note and owes what is left.
	d.DeliveryDate = "2026-06-20"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatalf("%v: %+v", err, view.Validation)
	}
	inv, err := invoicexml.Parse([]byte(issued.XML))
	if err != nil {
		t.Fatal(err)
	}
	if inv.InvoiceTypeCode != 380 || len(inv.InvoiceReferencedDocument) != 2 || inv.InvoiceReferencedDocument[0].ID != "AR-1" {
		t.Errorf("type %d, references %+v", inv.InvoiceTypeCode, inv.InvoiceReferencedDocument)
	}
	note := ""
	for _, n := range inv.Notes {
		note += n.Text
	}
	for _, want := range []string{"Restrechnung.", "Gesamtentgelt ohne Umsatzsteuer 10.000,00 EUR", "Teilentgelte ohne Umsatzsteuer 3.000,00 EUR (Anzahlungsrechnung AR-1).",
		"Was von der Anzahlungsrechnung AR-2 noch offen war, ist in dieser Rechnung enthalten und nicht mehr gesondert zu zahlen."} {
		if !strings.Contains(note, want) {
			t.Errorf("note lacks %q: %s", want, note)
		}
	}
	if !strings.Contains(issued.PreviewHTML, "Restrechnung") {
		t.Error("the preview does not call it a Restrechnung")
	}
	if owed := finalBalanceOf(t, s, issued.Draft.ID); owed.Gross != "8330.00" {
		t.Errorf("owes %s, want 8330.00", owed.Gross)
	}
	if taken := finalBalanceOf(t, s, a2.Draft.ID); taken.AbsorbedBy != issued.Draft.Number {
		t.Errorf("the unpaid advance: %+v", taken)
	}
}

func TestRemainderDraftRefusesWhatDoesNotAdd(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	for name, c := range map[string]struct {
		ids    []string
		totals []RemainderTotal
		want   string
	}{
		"no advance":      {nil, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}, "mindestens eine"},
		"more advance":    {[]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "2000"}}, "höher als die Leistung"},
		"nothing left":    {[]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "3000"}}, "schon ganz"},
		"bad amount":      {[]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "viel"}}, "ohne Umsatzsteuer"},
		"unknown advance": {[]string{"inv-unknown"}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}, ""},
	} {
		if _, err := s.RemainderDraft(c.ids, c.totals); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// The advance goes into one invoice only.
	view, err := s.RemainderDraft([]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueInvoice(view.Draft); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RemainderDraft([]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}); err == nil || !strings.Contains(err.Error(), "schon abgerechnet") {
		t.Errorf("the same advance twice: %v", err)
	}
}

func TestOnlyTheRemainderInvoiceIsOfferedForNow(t *testing.T) {
	finalModeOpen = false
	defer func() { finalModeOpen = true }()
	s := newTestService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	view, err := s.ValidateInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID))
	if err != nil {
		t.Fatal(err)
	}
	said := ""
	for _, issue := range view.Validation.Issues {
		said += issue.Message + " "
	}
	if view.Validation.State == "valid" || !strings.Contains(said, "Restrechnung aus") {
		t.Errorf("a final invoice is offered: %s %q", view.Validation.State, said)
	}
	if _, err := s.IssueInvoice(finalDraft("SR-1", model.FinalModeFinal, a1.Draft.ID)); err == nil {
		t.Error("a final invoice was issued")
	}
}

func TestRemainderInvoiceIsValidInEveryFormat(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	for _, format := range []string{"facturx-en16931", "facturx-basic", "facturx-extended", "xrechnung-cii", "xrechnung-ubl"} {
		view, err := s.RemainderDraft([]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
		if err != nil {
			t.Fatal(err)
		}
		d := view.Draft
		p, _ := profile.Get(format)
		d.Profile, d.Syntax = format, p.Syntax
		d.BuyerReference, d.Customer.Endpoint, d.Customer.EndpointScheme = "04011000-12345-34", "kunde@example.org", "EM"
		checked, err := s.ValidateInvoice(d)
		if err != nil || checked.Validation.State != "valid" {
			t.Errorf("%s: %v %+v", format, err, checked.Validation)
		}
		if _, err = s.SaveInvoice(d); err != nil {
			t.Fatal(err)
		}
		if err = s.DeleteDraft(view.Draft.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAWrittenOffAdvanceIsShownButTakenOverOnlyOnceRevoked(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	writeOff, err := s.RecordAdjustment("outgoing", model.PaymentWriteOff, a1.Draft.ID, "", "2026-07-01", "Kunde zahlt nicht")
	if err != nil {
		t.Fatal(err)
	}
	options, err := s.RemainderAdvances(a2.Draft.ID)
	if err != nil || len(options) != 2 {
		t.Fatalf("options: %+v %v", options, err)
	}
	if got := options[1]; got.Number != "AR-1" || got.WrittenOff != "3570.00" || got.WriteOffDate != "2026-07-01" ||
		len(got.WriteOffIDs) != 1 || got.WriteOffIDs[0] != writeOff.ID || got.Open != "0.00" {
		t.Errorf("written-off advance: %+v", got)
	}
	totals := []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}
	if _, err = s.RemainderDraft([]string{a2.Draft.ID, a1.Draft.ID}, totals); err == nil || !strings.Contains(err.Error(), "AR-1 ist ausgebucht") {
		t.Fatalf("a written-off advance was taken over: %v", err)
	}
	if err = s.RevokePayment(writeOff.ID, "Mit der Restrechnung abgerechnet"); err != nil {
		t.Fatal(err)
	}
	view, err := s.RemainderDraft([]string{a2.Draft.ID, a1.Draft.ID}, totals)
	if err != nil {
		t.Fatal(err)
	}
	if view.Draft.Lines[0].UnitPrice != "10000.00" {
		t.Errorf("nothing was paid, so all of it is left: %+v", view.Draft.Lines)
	}
}

func TestTheDraftPreviewShowsARemainderInvoiceAsSuch(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	view, err := s.RemainderDraft([]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	html, err := s.InvoiceDocumentHTML(view.Draft)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{">Restrechnung RE-", "Gesamtentgelt ohne Umsatzsteuer 10.000,00 EUR"} {
		if !strings.Contains(html, want) {
			t.Errorf("preview lacks %q", want)
		}
	}
}

func TestARemainderDraftNamesTheAdvancesItTakesOver(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	view, err := s.RemainderDraft([]string{a1.Draft.ID, a2.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	opened, err := s.OpenInvoice(view.Draft.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []model.InvoiceDraft{view.Draft, opened.Draft} {
		if f := d.FinalBilling; f == nil || len(f.Advances) != 2 || f.Advances[0].Number != "AR-1" || f.Advances[1].Number != "AR-2" {
			t.Errorf("advances: %+v", f)
		}
	}
}

func TestASkontoOnAnAdvanceCountsAsSettledInTheRemainder(t *testing.T) {
	s := receivedService(t)
	if _, err := s.SaveFinanceSettings(store.FinanceSettings{TaxBasis: "soll"}); err != nil {
		t.Fatal(err)
	}
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	a2 := advanceFor(t, s, "AR-2", "2026-05-04", "2000")
	// 2 % Skonto: 3,498.60 came in, 71.40 the customer deducted.
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3498.60")
	if _, err := s.RecordAdjustment("outgoing", model.PaymentDiscount, a1.Draft.ID, "", "2026-03-09", "2 % Skonto"); err != nil {
		t.Fatal(err)
	}

	options, err := s.RemainderAdvances(a2.Draft.ID)
	if err != nil || len(options) != 2 {
		t.Fatalf("the advance with a Skonto is not offered: %+v %v", options, err)
	}
	if got := options[1]; got.Number != "AR-1" || got.Received != "3498.60" || got.Skonto != "71.40" || got.Open != "0.00" {
		t.Errorf("advance with Skonto: %+v", got)
	}

	// The customer keeps the Skonto: what is left is still 10,000 − 3,000.
	view, err := s.RemainderDraft([]string{a1.Draft.ID, a2.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	if len(d.Lines) != 1 || d.Lines[0].UnitPrice != "7000.00" {
		t.Fatalf("lines: %+v", d.Lines)
	}
	d.DeliveryDate = "2026-06-20"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	inv, err := invoicexml.Parse([]byte(issued.XML))
	if err != nil {
		t.Fatal(err)
	}
	note := ""
	for _, n := range inv.Notes {
		note += n.Text
	}
	want := "Restrechnung. Gesamtentgelt ohne Umsatzsteuer 9.940,00 EUR nach 60,00 EUR Skonto, abzüglich im Voraus vereinnahmter Teilentgelte ohne Umsatzsteuer 2.940,00 EUR (Anzahlungsrechnung AR-1)." +
		" Was von der Anzahlungsrechnung AR-2 noch offen war, ist in dieser Rechnung enthalten und nicht mehr gesondert zu zahlen."
	if note != want {
		t.Errorf("note:\n%s\nwant:\n%s", note, want)
	}

	// The tax over the year is that of 9,940: 558.60 with the payment, 1,330 with the rest.
	report, err := s.FinanceReport("2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	if got := report.OutputTax.Amount; got != "1888.60" {
		t.Errorf("output tax over the year = %s, want 1888.60", got)
	}
}

func TestANewInvoiceForACustomerWithOpenAdvancesPointsToTheRemainder(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")

	draft := model.InvoiceDraft{Kind: "invoice", Status: "draft", Customer: a1.Draft.Customer, Currency: a1.Draft.Currency}
	open, err := s.OpenAdvances(draft)
	if err != nil || len(open) != 1 || open[0].Number != "AR-1" || open[0].Received != "3570.00" {
		t.Fatalf("open advances: %+v %v", open, err)
	}

	// An advance or a correction is no remainder; neither is a draft for someone else.
	for _, d := range []model.InvoiceDraft{
		func() model.InvoiceDraft { d := draft; d.AdvancePayment = true; return d }(),
		func() model.InvoiceDraft { d := draft; d.CorrectsInvoiceID = a1.Draft.ID; return d }(),
		func() model.InvoiceDraft { d := draft; d.Customer = model.Customer{Name: "Jemand anderes"}; return d }(),
		func() model.InvoiceDraft { d := draft; d.Customer = model.Customer{}; return d }(),
	} {
		if got, err := s.OpenAdvances(d); err != nil || len(got) != 0 {
			t.Errorf("%+v: %+v %v", d.Customer, got, err)
		}
	}

	// Once the remainder took the advance over, nothing is left to point to.
	view, err := s.RemainderDraft([]string{a1.Draft.ID}, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	view.Draft.DeliveryDate = "2026-06-20"
	if _, err = s.IssueInvoice(view.Draft); err != nil {
		t.Fatal(err)
	}
	if got, err := s.OpenAdvances(draft); err != nil || len(got) != 0 {
		t.Errorf("after the remainder: %+v %v", got, err)
	}
}

// The draft was left without a due date, so it could not be issued until the
// user found and filled the field.
func TestRemainderDraftKeepsThePaymentTermOfTheAdvance(t *testing.T) {
	s := receivedService(t)
	advance := func(number, due string) model.InvoiceView {
		d := testDraft()
		d.Number, d.IssueDate, d.DueDate, d.DeliveryDate, d.AdvancePayment = number, "2026-03-02", due, "2026-06-20", true
		d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice = "1", "C62", "3000"
		view, err := s.IssueInvoice(d)
		if err != nil {
			t.Fatalf("%s: %v", number, err)
		}
		return view
	}
	totals := []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}}

	dated := advance("AR-1", "2026-03-12")
	view, err := s.RemainderDraft([]string{dated.Draft.ID}, totals)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Now().AddDate(0, 0, 10).Format(time.DateOnly); view.Draft.DueDate != want {
		t.Errorf("due date = %q, want %s: ten days like the advance", view.Draft.DueDate, want)
	}

	// An advance that names its term in words only has no date to carry over.
	worded := advance("AR-2", "")
	if view, err = s.RemainderDraft([]string{worded.Draft.ID}, totals); err != nil {
		t.Fatal(err)
	}
	if view.Draft.DueDate != "" || view.Draft.PaymentTerms == "" {
		t.Errorf("due date %q, terms %q", view.Draft.DueDate, view.Draft.PaymentTerms)
	}
}

// A Kleinunternehmer charges no Umsatzsteuer; the remainder is still what is
// left after the money that came in.
func TestRemainderInvoiceOfASmallBusiness(t *testing.T) {
	s := receivedService(t)
	company := testCompany()
	company.SmallBusiness = true
	company.ExemptionReason = "Umsatzsteuerbefreit nach § 19 UStG"
	if _, err := s.SaveCompany(company); err != nil {
		t.Fatal(err)
	}
	d := testDraft()
	d.Customer = model.Customer{Name: "Kunde", Address: model.Address{Street: "Weg 1", Postcode: "10115", City: "Berlin", Country: "DE"}}
	d.Number, d.IssueDate, d.DeliveryDate, d.AdvancePayment, d.TaxTreatment = "AR-1", "2026-03-02", "2026-06-20", true, "small-business"
	d.Lines[0].Quantity, d.Lines[0].Unit, d.Lines[0].UnitPrice, d.Lines[0].TaxRate, d.Lines[0].TaxCategory = "1", "C62", "3000", "0", "E"
	advance, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	paidOn(t, s, advance.Draft.ID, "2026-03-09", "1000.00")

	options, err := s.RemainderAdvances(advance.Draft.ID)
	if err != nil || len(options) != 1 || options[0].Received != "1000.00" || options[0].Open != "2000.00" ||
		len(options[0].Groups) != 1 || options[0].Groups[0].Category != "E" {
		t.Fatalf("options: %+v %v", options, err)
	}
	view, err := s.RemainderDraft([]string{advance.Draft.ID}, []RemainderTotal{{Category: "E", Rate: "0", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	rest := view.Draft
	if len(rest.Lines) != 1 || rest.Lines[0].UnitPrice != "9000.00" || rest.Lines[0].TaxCategory != "E" || rest.TaxTreatment != "small-business" {
		t.Fatalf("draft: %+v, %s", rest.Lines, rest.TaxTreatment)
	}
	rest.IssueDate, rest.DueDate = "2026-06-30", "2026-07-14"
	issued, err := s.IssueInvoice(rest)
	if err != nil {
		t.Fatalf("%v: %+v", err, view.Validation)
	}
	if owed := finalBalanceOf(t, s, issued.Draft.ID); owed.Gross != "9000.00" || owed.Remaining != "9000.00" {
		t.Errorf("remainder invoice owes %s (remaining %s), want 9000.00", owed.Gross, owed.Remaining)
	}
	if taken := finalBalanceOf(t, s, advance.Draft.ID); taken.AbsorbedBy != issued.Draft.Number || taken.Remaining != "0.00" {
		t.Errorf("taken over advance: %+v", taken)
	}
	// The EÜR counts the money once: 1,000 on the advance and 9,000 on the rest.
	paidOn(t, s, issued.Draft.ID, "2026-07-14", "9000.00")
	eur, err := s.EUR(2026)
	if err != nil {
		t.Fatal(err)
	}
	if got := kz(eur.EUR.Income, "111"); got != "10000.00" {
		t.Errorf("Kz 111 = %q, want 10000.00: %+v", got, eur.EUR.Income)
	}
}

// remainderOver issues a Restrechnung over the given advances and a supply of
// 10,000 € plus Umsatzsteuer.
func remainderOver(t *testing.T, s *InvoiceService, ids ...string) model.InvoiceView {
	t.Helper()
	view, err := s.RemainderDraft(ids, []RemainderTotal{{Category: "S", Rate: "19", Net: "10000"}})
	if err != nil {
		t.Fatal(err)
	}
	d := view.Draft
	d.DeliveryDate = "2026-06-20"
	issued, err := s.IssueInvoice(d)
	if err != nil {
		t.Fatal(err)
	}
	return issued
}

func TestPaymentTakenBackOnAnAdvanceTakenOverCanBeEnteredAgain(t *testing.T) {
	s := receivedService(t)
	a1 := advanceFor(t, s, "AR-1", "2026-03-02", "3000")
	paidOn(t, s, a1.Draft.ID, "2026-03-09", "3570.00")
	rest := remainderOver(t, s, a1.Draft.ID)
	record := func(amount string) error {
		_, err := s.RecordPayment(store.Payment{InvoiceID: a1.Draft.ID, Direction: "outgoing", Amount: amount, Currency: "EUR", Date: "2026-03-10", Source: "manual", Reason: "Test"})
		return err
	}
	// Nothing is missing: money for the advance belongs to the remainder invoice.
	if err := record("100.00"); err == nil || !strings.Contains(err.Error(), "Erfasse die Zahlung bei dieser Rechnung") {
		t.Fatalf("payment on a taken over advance: %v", err)
	}
	overview, err := s.Payments()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range overview.Payments {
		if p.InvoiceID == a1.Draft.ID {
			if err = s.RevokePayment(p.ID, "Falscher Betrag"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.Remaining != "3570.00" || got.AbsorbedBy != rest.Draft.Number {
		t.Fatalf("after taking the payment back: %+v", got)
	}
	// No more than the remainder invoice names as received, and no refund.
	if err = record("3600.00"); err == nil || !strings.Contains(err.Error(), "noch 3.570,00 EUR") || !strings.Contains(err.Error(), rest.Draft.Number) {
		t.Errorf("more than was received: %v", err)
	}
	if err = record("-100.00"); err == nil {
		t.Error("a refund on a taken over advance was accepted")
	}
	if _, err = s.RecordAdjustment("outgoing", "discount", a1.Draft.ID, "70.00", "2026-03-10", "Skonto"); err == nil {
		t.Error("a Skonto on a taken over advance was accepted")
	}
	if err = record("3000.00"); err != nil {
		t.Fatalf("entering the payment again: %v", err)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.Remaining != "570.00" || got.Paid != "3000.00" {
		t.Errorf("after the first part: %+v", got)
	}
	if err = record("570.00"); err != nil {
		t.Fatalf("entering the rest: %v", err)
	}
	if got := finalBalanceOf(t, s, a1.Draft.ID); got.Remaining != "0.00" || got.State != "bezahlt" {
		t.Errorf("after entering all of it again: %+v", got)
	}
	if err = record("1.00"); err == nil {
		t.Error("a payment past what was received was accepted")
	}
	if owed := finalBalanceOf(t, s, rest.Draft.ID); owed.Gross != "8330.00" || owed.Paid != "0.00" {
		t.Errorf("the remainder invoice changed: %+v", owed)
	}
}
